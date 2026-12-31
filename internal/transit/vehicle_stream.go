package transit

import (
	"context"
	"encoding/json"
	"math"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"thundercitizen/internal/logger"
)

var streamLog = logger.New("vehicle-stream")

// StreamStatus is the single source of truth the server publishes about its
// own ability to serve fresh vehicle data. Every SSE frame carries it.
type StreamStatus string

const (
	StatusLive  StreamStatus = "live"  // fresh data flowing
	StatusStale StreamStatus = "stale" // upstream fetch failing repeatedly
	StatusSleep StreamStatus = "sleep" // overnight quiet hours, no service running
)

// staleFailThreshold is the number of consecutive upstream fetch failures
// before we flip to "stale". Gives a small grace window for transient
// hiccups (single 502, brief DNS blip) before we cry wolf.
const staleFailThreshold = 3

// sleepPayload is the canonical sleep frame.
var sleepPayload = json.RawMessage(`{"status":"sleep"}`)

// stalePayload is the canonical stale frame.
var stalePayload = json.RawMessage(`{"status":"stale"}`)

// VehicleStream polls the upstream feeds and broadcasts vehicle state to
// connected SSE clients. One upstream fetch serves all clients.
type VehicleStream struct {
	client   *Client
	db       *pgxpool.Pool
	interval time.Duration

	mu         sync.RWMutex
	current    []byte       // latest broadcast frame (always reflects status)
	currentRaw []byte       // latest raw protobuf from upstream
	ts         int64        // feed timestamp
	fails      int          // consecutive upstream fetch failures
	status     StreamStatus // single source of truth for what we're publishing
	busCount   int          // vehicles with a route assignment in latest frame

	// Subscribers: each is a channel that receives new payloads
	subMu sync.Mutex
	subs  map[chan []byte]struct{}

	// In-memory stop cache for nearest-stop lookups (guarded by stopsMu)
	stopsMu    sync.RWMutex
	stops      []cachedStop
	stopByID   map[string]cachedStop
	routeStops map[string][]string // routeID → stop IDs on that route

	// Stop-visit detection: previous positions and last-served times
	prevPos       map[string]prevPosition // vehicleID → last position
	lastServed    map[string]int64        // stopID → unix timestamp
	lastServedDay string                  // service date YYYY-MM-DD for rollover pruning
	lastServedM   sync.RWMutex
}

type cachedStop struct {
	id   string
	name string
	lat  float64
	lon  float64
}

type prevPosition struct {
	lat, lon float64
	routeID  string
}

// NewVehicleStream creates a broadcaster that polls at the given interval.
func NewVehicleStream(client *Client, db *pgxpool.Pool, interval time.Duration) *VehicleStream {
	return &VehicleStream{
		client:     client,
		db:         db,
		interval:   interval,
		subs:       make(map[chan []byte]struct{}),
		prevPos:    make(map[string]prevPosition),
		lastServed: make(map[string]int64),
	}
}

// Start begins polling in the background. Cancel the context to stop.
// During overnight quiet hours (3–5 AM) polling pauses entirely since
// no buses are running and there's no point hitting the upstream feed.
func (vs *VehicleStream) Start(ctx context.Context) {
	streamLog.Info("starting", "interval", vs.interval)

	// Load stops into memory for nearest-stop lookups
	vs.loadStops(ctx)

	// Reload stop/route caches on GTFS static reloads.
	go func() {
		ch := SubscribeGTFSReloaded()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ch:
				vs.loadStops(ctx)
			}
		}
	}()

	// Initial fetch (unless quiet hours)
	if !serviceQuiet() {
		vs.poll(ctx)
	} else {
		vs.setSleep()
	}

	go func() {
		ticker := time.NewTicker(vs.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if serviceQuiet() {
					if vs.Status() != StatusSleep {
						streamLog.Info("entering sleep — no service running")
						vs.setSleep()
					}
					continue
				}
				if vs.Status() == StatusSleep {
					streamLog.Info("waking up — service window starting")
				}
				vs.poll(ctx)
			case <-ctx.Done():
				streamLog.Info("stopped")
				return
			}
		}
	}()
}

func (vs *VehicleStream) loadStops(ctx context.Context) {
	repo := NewRepo(vs.db)
	stops, err := repo.AllStops(ctx)
	if err != nil {
		streamLog.Error("failed to load stops", "err", err)
		return
	}
	stopsList := make([]cachedStop, len(stops))
	stopByID := make(map[string]cachedStop, len(stops))
	for i, s := range stops {
		cs := cachedStop{id: s.StopID, name: s.StopName, lat: s.Latitude, lon: s.Longitude}
		stopsList[i] = cs
		stopByID[cs.id] = cs
	}

	// Load route → stop mapping from the stable pattern tables. Never joins
	// through gtfs.* staging — the route patterns are Tier 2 entities that
	// survive feed churn.
	rows, err := vs.db.Query(ctx, `
		SELECT DISTINCT rp.route_id, rps.stop_id
		FROM transit.route_pattern rp
		JOIN transit.route_pattern_stop rps USING (pattern_id)
		ORDER BY rp.route_id, rps.stop_id`)
	if err != nil {
		streamLog.Error("failed to load route stops", "err", err)
		return
	}
	defer rows.Close()

	routeStops := make(map[string][]string, 20)
	for rows.Next() {
		var routeID, stopID string
		if err := rows.Scan(&routeID, &stopID); err != nil {
			streamLog.Error("scanning route stop", "err", err)
			return
		}
		routeStops[routeID] = append(routeStops[routeID], stopID)
	}
	if err := rows.Err(); err != nil {
		streamLog.Error("iterating route stops", "err", err)
		return
	}

	vs.stopsMu.Lock()
	vs.stops = stopsList
	vs.stopByID = stopByID
	vs.routeStops = routeStops
	vs.stopsMu.Unlock()
	streamLog.Info("loaded stops", "count", len(stopsList))

	// Seed lastServed from today's stop_visits
	served, err := repo.StopLastServed(ctx)
	if err != nil {
		streamLog.Warn("seed last-served", "err", err)
	} else {
		vs.lastServedM.Lock()
		vs.lastServedDay = ServiceDate().Format("2006-01-02")
		vs.lastServed = make(map[string]int64, len(served))
		for sid, t := range served {
			vs.lastServed[sid] = t.Unix()
		}
		vs.lastServedM.Unlock()
	}
}

func (vs *VehicleStream) enrichNearStop(vehicles []VehicleWithDelay) {
	vs.stopsMu.RLock()
	stops := vs.stops
	stopByID := vs.stopByID
	vs.stopsMu.RUnlock()

	for i := range vehicles {
		v := &vehicles[i]
		if v.StopID != "" {
			if s, ok := stopByID[v.StopID]; ok {
				v.NearStop = s.name
				continue
			}
		}
		// IN_TRANSIT_TO or no stop ID: find nearest stop by distance
		if len(stops) == 0 {
			continue
		}
		bestDist := math.MaxFloat64
		bestName := ""
		for _, s := range stops {
			dlat := v.Lat - s.lat
			dlon := v.Lon - s.lon
			d := dlat*dlat + dlon*dlon // no need for sqrt, just comparing
			if d < bestDist {
				bestDist = d
				bestName = s.name
			}
		}
		v.NearStop = bestName
	}
}

// serviceQuiet returns true during overnight hours when no buses run.
// Thunder Bay service runs 06:00–24:48 (GTFS time). The 1 AM–6 AM
// window has zero service, so we skip polling the upstream feed entirely.
func serviceQuiet() bool {
	h := Now().Hour()
	return h >= 1 && h < 6
}

// setSleep flips status to sleep and broadcasts.
func (vs *VehicleStream) setSleep() {
	vs.mu.Lock()
	vs.status = StatusSleep
	vs.current = sleepPayload
	vs.currentRaw = nil
	vs.busCount = 0
	vs.mu.Unlock()
	vs.broadcast(sleepPayload)
}

// staleFrame builds a stale marker frame, carrying the last-live unix
// timestamp when available so clients can show when data was last received.
func staleFrame(lastLive int64) []byte {
	if lastLive <= 0 {
		return stalePayload
	}
	b, err := json.Marshal(struct {
		Status   StreamStatus `json:"status"`
		LastLive int64        `json:"last_live"`
	}{
		Status:   StatusStale,
		LastLive: lastLive,
	})
	if err != nil {
		return stalePayload
	}
	return b
}

// recordFailure increments the consecutive-failure counter and flips status
// to stale once the threshold is crossed. Returns the stale frame and true
// if status changed.
func (vs *VehicleStream) recordFailure() ([]byte, bool) {
	vs.mu.Lock()
	vs.fails++
	if vs.status != StatusStale && vs.fails >= staleFailThreshold {
		vs.status = StatusStale
		payload := staleFrame(vs.ts)
		vs.current = payload
		vs.busCount = 0
		vs.mu.Unlock()
		return payload, true
	}
	vs.mu.Unlock()
	return nil, false
}

func (vs *VehicleStream) poll(ctx context.Context) {
	vehicles, raw, feedTS, err := vs.client.FetchVehiclesWithDelayAndRaw(ctx)
	if err != nil {
		streamLog.Error("fetch failed", "err", err)
		if payload, flipped := vs.recordFailure(); flipped {
			streamLog.Warn("upstream feed stale — notifying clients", "consecutive_fails", staleFailThreshold)
			vs.broadcast(payload)
		}
		return
	}

	vs.mu.Lock()
	vs.fails = 0
	wasStale := vs.status == StatusStale
	vs.status = StatusLive
	vs.currentRaw = raw
	vs.mu.Unlock()
	if wasStale {
		streamLog.Info("upstream feed recovered")
	}

	tsUnix := feedTS.Unix()

	vs.mu.RLock()
	same := vs.ts == tsUnix
	vs.mu.RUnlock()
	if same && !wasStale {
		return // no new data
	}

	// Enrich with nearest stop name
	vs.enrichNearStop(vehicles)

	// Detect stop visits via segment interpolation
	vs.detectStopVisits(vehicles, feedTS)

	// Build stop_last_served snapshot
	vs.lastServedM.RLock()
	servedCopy := make(map[string]int64, len(vs.lastServed))
	for k, v := range vs.lastServed {
		servedCopy[k] = v
	}
	vs.lastServedM.RUnlock()

	payload, err := json.Marshal(map[string]interface{}{
		"status":      StatusLive,
		"timestamp":   tsUnix,
		"vehicles":    vehicles,
		"stop_served": servedCopy,
	})
	if err != nil {
		return
	}

	busCount := 0
	for i := range vehicles {
		if vehicles[i].RouteID != "" {
			busCount++
		}
	}

	vs.mu.Lock()
	vs.current = payload
	vs.ts = tsUnix
	vs.busCount = busCount
	vs.mu.Unlock()

	vs.broadcast(payload)
}

// broadcast sends a payload to all connected SSE subscribers (non-blocking).
func (vs *VehicleStream) broadcast(payload []byte) {
	vs.subMu.Lock()
	for ch := range vs.subs {
		select {
		case ch <- payload:
		default:
			// Slow client — drop this update
		}
	}
	vs.subMu.Unlock()
}

// Subscribe returns a channel that receives JSON payloads on each update.
// Call Unsubscribe when done.
func (vs *VehicleStream) Subscribe() chan []byte {
	ch := make(chan []byte, 3)
	vs.subMu.Lock()
	vs.subs[ch] = struct{}{}
	vs.subMu.Unlock()
	return ch
}

// Unsubscribe removes a subscriber channel.
func (vs *VehicleStream) Unsubscribe(ch chan []byte) {
	vs.subMu.Lock()
	delete(vs.subs, ch)
	vs.subMu.Unlock()
	close(ch)
}

// detectStopVisits checks which stops each bus passed since its last known
// position using segment-to-point distance (same algorithm as the recorder's
// vehicleTracker). Updates lastServed timestamps in-memory.
func (vs *VehicleStream) detectStopVisits(vehicles []VehicleWithDelay, feedTS time.Time) {
	vs.stopsMu.RLock()
	routeStops := vs.routeStops
	stopLoc := vs.stopByID
	vs.stopsMu.RUnlock()
	if len(routeStops) == 0 {
		return
	}

	tsUnix := feedTS.Unix()
	day := serviceDateAt(feedTS).Format("2006-01-02")

	vs.lastServedM.Lock()
	defer vs.lastServedM.Unlock()
	if vs.lastServedDay != day {
		vs.lastServed = make(map[string]int64)
		vs.lastServedDay = day
	}

	for i := range vehicles {
		v := &vehicles[i]
		if v.RouteID == "" || v.Lat == 0 || v.Lon == 0 {
			continue
		}

		prev, hasPrev := vs.prevPos[v.ID]

		// Update previous position for next cycle
		vs.prevPos[v.ID] = prevPosition{lat: v.Lat, lon: v.Lon, routeID: v.RouteID}

		if !hasPrev || prev.routeID != v.RouteID || prev.lat == 0 {
			continue
		}

		for _, sid := range routeStops[v.RouteID] {
			s, ok := stopLoc[sid]
			if !ok {
				continue
			}

			// Point distance first (cheap)
			dist := haversineMeters(v.Lat, v.Lon, s.lat, s.lon)
			if dist > stopVisitThresholdM {
				// Segment interpolation between previous and current position
				segDist, _ := segmentDistToPoint(
					prev.lat, prev.lon, v.Lat, v.Lon,
					s.lat, s.lon,
				)
				dist = segDist
			}

			if dist <= stopVisitThresholdM {
				vs.lastServed[sid] = tsUnix
			}
		}
	}
}

// Current returns the latest JSON payload.
func (vs *VehicleStream) Current() []byte {
	vs.mu.RLock()
	defer vs.mu.RUnlock()
	return vs.current
}

// LiveBusCount returns the number of route-assigned vehicles in the latest
// frame — same set the client counts for the "Buses" tab badge. Lets the
// page render the real count instead of a "0" placeholder that snaps on the
// first SSE frame. 0 when sleeping/stale.
func (vs *VehicleStream) LiveBusCount() int {
	vs.mu.RLock()
	defer vs.mu.RUnlock()
	return vs.busCount
}

// Status returns what the server is currently publishing about itself.
func (vs *VehicleStream) Status() StreamStatus {
	vs.mu.RLock()
	defer vs.mu.RUnlock()
	if vs.status == "" {
		return StatusLive
	}
	return vs.status
}

// LastLiveAt returns the unix timestamp of the most recent live feed frame
// (0 if no live frame has been received yet).
func (vs *VehicleStream) LastLiveAt() int64 {
	vs.mu.RLock()
	defer vs.mu.RUnlock()
	return vs.ts
}

// RawFeed returns the latest raw protobuf from upstream.
func (vs *VehicleStream) RawFeed() []byte {
	vs.mu.RLock()
	defer vs.mu.RUnlock()
	return vs.currentRaw
}
