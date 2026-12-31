package transit

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Reporter generates transit reports from event data.
// Each method assembles a complete report — the handler just picks the output format.
type Reporter struct {
	db      *pgxpool.Pool
	repo    *Repo
	client  *Client
	ttCache *TimetableCache
}

// NewReporter creates a reporter with its dependencies.
func NewReporter(db *pgxpool.Pool, client *Client) *Reporter {
	repo := NewRepo(db)
	return &Reporter{
		db:      db,
		repo:    repo,
		client:  client,
		ttCache: NewTimetableCache(repo),
	}
}

// --- Dashboard ---

// DashboardReport is the full transit overview page data.
type DashboardReport struct {
	Alerts         []ActiveAlert
	CancelledTrips map[string][]CancelledTrip
	FleetSize      int
}

// --- Stats ---

// StatsReport holds one of three stats views: day snapshots, percentiles, or week summary.
type StatsReport struct {
	Definition string                  `json:"definition"`
	Type       string                  `json:"type"`
	Snapshots  []TransitSnapshot       `json:"snapshots,omitempty"`
	Buckets    []DelayPercentileBucket `json:"buckets,omitempty"`
	Days       []DaySummary            `json:"days,omitempty"`
}

const statsDefinition = "Feed diagnostics over all reported stops, grouped by last-update time. Departure delay preferred; on-time means -60 through +300 seconds. These may be predictions, not actual departures or the Metrics page timepoint population."

// DayStats returns 24h of 5-minute system snapshots derived from events.
func (r *Reporter) DayStats(ctx context.Context) (*StatsReport, error) {
	snapshots, err := r.repo.DaySnapshots(ctx)
	if err != nil {
		return nil, err
	}
	if snapshots == nil {
		snapshots = []TransitSnapshot{}
	}
	return &StatsReport{Type: "day", Definition: statsDefinition, Snapshots: snapshots}, nil
}

// Percentiles returns 24h delay percentile buckets.
func (r *Reporter) Percentiles(ctx context.Context) (*StatsReport, error) {
	buckets, err := r.repo.DayPercentiles(ctx)
	if err != nil {
		return nil, err
	}
	if buckets == nil {
		buckets = []DelayPercentileBucket{}
	}
	return &StatsReport{Type: "percentiles", Definition: statsDefinition, Buckets: buckets}, nil
}

// WeekStats returns daily aggregates for the last 7 days.
func (r *Reporter) WeekStats(ctx context.Context) (*StatsReport, error) {
	days, err := r.repo.WeekSummary(ctx)
	if err != nil {
		return nil, err
	}
	if days == nil {
		days = []DaySummary{}
	}
	return &StatsReport{Type: "week", Definition: statsDefinition, Days: days}, nil
}

// --- Live Data ---

// StopPredictionsReport returns upcoming arrivals for a stop.
func (r *Reporter) StopPredictionsReport(ctx context.Context, stopID string) (StopPredictionsResponse, error) {
	resp, err := StopPredictions(ctx, r.db, r.client, stopID, Now())
	if err != nil {
		return StopPredictionsResponse{}, err
	}
	if resp.Predictions == nil {
		resp.Predictions = []StopPrediction{}
	}
	return resp, nil
}

// AllStopsReport returns every stop with valid coordinates.
func (r *Reporter) AllStopsReport(ctx context.Context) ([]Stop, error) {
	stops, err := r.repo.AllStops(ctx)
	if err != nil {
		return nil, err
	}
	if stops == nil {
		stops = []Stop{}
	}
	return stops, nil
}

// --- Trip Planner ---

// TripPlan runs the RAPTOR algorithm to find transit itineraries.
// It runs twice: once excluding cancelled trips (available routes), and once
// with all trips (ideal routes). Cancelled itineraries that would be faster
// are included with a flag and the time delta.
func (r *Reporter) TripPlan(ctx context.Context, origin, dest LatLng, fromStop, toStop string, departSec int, date time.Time) (*PlanResult, error) {
	tt, err := r.ttCache.Get(ctx, date)
	if err != nil {
		return nil, err
	}

	// Fetch currently cancelled trips only when planning for today's service date.
	var cancelled map[string]bool
	if DateOnly(date).Equal(ServiceDate()) {
		if c, err := r.repo.CurrentCancelledTripIDs(ctx, ServiceDate()); err == nil {
			cancelled = c
		}
	}

	// Run with cancelled trips excluded → available routes
	available, err := Plan(tt, origin, dest, fromStop, toStop, departSec, cancelled)
	if err != nil {
		return nil, err
	}

	// If no cancellations, just return available
	if len(cancelled) == 0 {
		return available, nil
	}

	// Run with all trips → ideal routes
	ideal, err := Plan(tt, origin, dest, fromStop, toStop, departSec, nil)
	if err != nil {
		return available, nil // degrade gracefully
	}

	// Surface cancelled ideal option if no non-cancelled route exists, or if
	// it would have been meaningfully faster (>= 3 min saved).
	if len(available.Itineraries) == 0 && len(ideal.Itineraries) > 0 {
		cancelledIt := ideal.Itineraries[0]
		cancelledIt.Cancelled = true
		available.Itineraries = append(available.Itineraries, cancelledIt)
	} else {
		// Find best available duration for comparison
		bestAvailableMin := available.Itineraries[0].DurationMin
		for _, it := range available.Itineraries {
			if it.DurationMin < bestAvailableMin {
				bestAvailableMin = it.DurationMin
			}
		}

		// Check if any ideal itinerary is meaningfully faster (>= 3 min saved)
		for _, idealIt := range ideal.Itineraries {
			saved := bestAvailableMin - idealIt.DurationMin
			if saved >= 3 {
				cancelledIt := idealIt
				cancelledIt.Cancelled = true
				cancelledIt.CancelledSavedMin = saved
				available.Itineraries = append(available.Itineraries, cancelledIt)
				break // only show the single best cancelled option
			}
		}
	}

	// Find next departure option: run RAPTOR again starting after the first bus
	if len(available.Itineraries) > 0 {
		firstDep := firstTransitDeparture(available.Itineraries[0])
		if firstDep > 0 {
			nextResult, err := Plan(tt, origin, dest, fromStop, toStop, firstDep+60, cancelled)
			if err == nil && len(nextResult.Itineraries) > 0 {
				next := nextResult.Itineraries[0]
				// Only show if it's a meaningfully different departure
				if next.Departure != available.Itineraries[0].Departure {
					next.Label = "Next departure"
					available.Itineraries = append(available.Itineraries, next)
				}
			}
		}
	}

	return available, nil
}

// TripPlanArriveBy finds the latest departure that arrives before arriveSec.
// Uses binary search over forward RAPTOR runs.
func (r *Reporter) TripPlanArriveBy(ctx context.Context, origin, dest LatLng, fromStop, toStop string, arriveSec int, date time.Time) (*PlanResult, error) {
	tt, err := r.ttCache.Get(ctx, date)
	if err != nil {
		return nil, err
	}

	var cancelled map[string]bool
	if DateOnly(date).Equal(ServiceDate()) {
		if c, err := r.repo.CurrentCancelledTripIDs(ctx, ServiceDate()); err == nil {
			cancelled = c
		}
	}

	// Binary search: find latest departure where best arrival <= arriveSec
	lo := arriveSec - 7200 // 2 hours before
	if lo < 0 {
		lo = 0
	}
	hi := arriveSec
	var bestResult *PlanResult

	for lo <= hi {
		mid := (lo + hi) / 2
		result, err := Plan(tt, origin, dest, fromStop, toStop, mid, cancelled)
		if err != nil || len(result.Itineraries) == 0 {
			// No route at this departure — try earlier
			hi = mid - 60
			continue
		}

		// Check if any itinerary arrives on time (Itineraries is sorted by
		// fewest transfers first, not earliest arrival).
		onTime := false
		for _, it := range result.Itineraries {
			arrSec := it.arrSec
			if arrSec <= 0 {
				arrSec = parseHMS(it.Arrival + ":00")
			}
			if arrSec <= arriveSec {
				onTime = true
				break
			}
		}
		if onTime {
			bestResult = result
			lo = mid + 60 // try later departure
		} else {
			hi = mid - 60 // arrives too late, try earlier
		}
	}

	if bestResult == nil {
		return &PlanResult{Itineraries: []Itinerary{}}, nil
	}

	return bestResult, nil
}

// firstTransitDeparture returns the departure time (seconds since midnight)
// of the first transit leg in an itinerary, or 0 if none.
func firstTransitDeparture(it Itinerary) int {
	for _, leg := range it.Legs {
		if leg.Type == "transit" && leg.Departure != "" {
			if leg.depSec > 0 {
				return leg.depSec
			}
			return parseHMS(leg.Departure + ":00")
		}
	}
	return 0
}

// --- Spatial ---

// NearestStopsReport returns the closest stops to a location.
func (r *Reporter) NearestStopsReport(ctx context.Context, lat, lon float64, limit int) ([]StopWithDistance, error) {
	stops, err := r.repo.NearestStops(ctx, lat, lon, limit)
	if err != nil {
		return nil, err
	}
	if stops == nil {
		stops = []StopWithDistance{}
	}
	return stops, nil
}

// VehicleDistanceReport returns a vehicle's distance to a specific stop.
func (r *Reporter) VehicleDistanceReport(ctx context.Context, vehicleID, stopID string) (*VehicleDistance, error) {
	return r.repo.VehicleDistanceToStop(ctx, vehicleID, stopID)
}
