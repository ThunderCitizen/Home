package transit

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Renderer renders page templates. Injected to avoid import cycles
// between the transit package and templates/pages.
type Renderer struct {
	TransitLive               func(vm LiveViewModel) RenderFunc
	TransitMetrics            func(vm MetricsViewModel) RenderFunc
	TransitRoutes             func(vm RoutesViewModel) RenderFunc
	TransitRoutesDay          func(vm RoutesViewModel) RenderFunc
	TransitMethod             func(vm MethodViewModel) RenderFunc
	RoutePartial              func(vm RouteViewModel) RenderFunc
	RouteSchedulePartial      func(vm RouteViewModel) RenderFunc
	RouteScheduleTodayPartial func(vm RouteViewModel) RenderFunc
	RouteScheduleBodyPartial  func(vm RouteViewModel) RenderFunc
	AuditIndex                func(vm AuditIndexViewModel) RenderFunc
	AuditRoute                func(vm AuditRouteViewModel) RenderFunc
	Terminals                 func(vm TerminalsViewModel) RenderFunc
	PlanPartial               func(plan *PlanResult, summary bool, fromLat, fromLon, toLat, toLon float64) RenderFunc
}

// RenderFunc writes rendered HTML to the writer.
type RenderFunc func(ctx context.Context, w io.Writer) error

// Handler serves all transit page and API routes.
// It is a thin HTTP adapter — business logic lives in Service.
// The handler methods are split across three files: this one holds shared
// infrastructure (struct, constructor, route registration, parseDateRange,
// helpers); page handlers live in page_handler.go; API handlers live in
// api_handler.go.
type Handler struct {
	svc           *Service
	render        Renderer
	VehicleStream *VehicleStream
}

// NewHandler creates a transit handler backed by a Service. The recorder is
// threaded through so stop predictions can read the live trip feed from its
// in-memory snapshot.
func NewHandler(db *pgxpool.Pool, render Renderer, recorder *Recorder) *Handler {
	svc := NewService(db, recorder)
	return &Handler{
		svc:           svc,
		render:        render,
		VehicleStream: svc.stream,
	}
}

// PageRoutes returns a chi.Router with transit page routes.
// Mount at /transit.
func (h *Handler) PageRoutes() chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.transitLivePage)
	r.Get("/metrics", h.transitMetricsPage)
	r.Get("/routes", h.transitRoutesPage)
	r.Get("/method", h.transitMethodPage)
	r.Get("/report", h.transitReport)
	r.Get("/route/{id}", h.routePage)
	r.Get("/kiosk", h.transitTerminalsPage)
	r.Get("/terminals", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/transit/kiosk", http.StatusMovedPermanently)
	})
	r.Get("/audit/deltas", h.auditIndex)
	r.Get("/audit/deltas/{id}", h.auditRoute)
	return r
}

// APIRoutes returns a chi.Router with transit API routes.
// Mount at /api/transit.
func (h *Handler) APIRoutes() chi.Router {
	r := chi.NewRouter()
	r.Get("/vehicles", h.vehicles)
	r.Get("/vehicles.json", h.vehiclesJSON)
	r.Get("/vehicles/stream", h.vehiclesSSE)
	r.Get("/stats", h.stats)
	r.Get("/stops/nearby", h.nearbyStops)
	r.Get("/stops", h.stops)
	r.Get("/stop/{id}/predictions", h.stopPredictions)
	r.Get("/plan", h.plan)
	r.Get("/vehicle/{vehicleID}/distance/{stopID}", h.vehicleDistance)
	r.Get("/stops/analytics", h.stopAnalytics)
	r.Get("/timepoints", h.timepoints)
	r.Get("/routes", h.routesMeta)
	r.Get("/download", h.dataDownload)
	return r
}

// parseMetricsMonth selects one calendar month for the Metrics cards. The
// current month ends today; historical months end on their final day.
func parseMetricsMonth(r *http.Request, sinceDate string) (MonthChoice, DateRange) {
	today := Today()
	month := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, TZ).AddDate(0, -1, 0)
	if parsed, err := time.ParseInLocation("2006-01", r.URL.Query().Get("month"), TZ); err == nil {
		month = parsed
	}
	min := month
	if sinceDate != "" {
		if parsed, err := time.ParseInLocation("2006-01-02", sinceDate, TZ); err == nil {
			min = time.Date(parsed.Year(), parsed.Month(), 1, 0, 0, 0, 0, TZ)
			if month.Before(min) {
				month = min
			}
		}
	}
	max := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, TZ)
	if month.After(max) {
		month = max
	}
	from := month
	if sinceDate != "" {
		if parsed, err := time.ParseInLocation("2006-01-02", sinceDate, TZ); err == nil && parsed.After(from) {
			from = parsed
		}
	}
	to := month.AddDate(0, 1, -1)
	if to.After(today) {
		to = today
	}
	return MonthChoice{Value: month.Format("2006-01"), Label: month.Format("January 2006"), MinMonth: min.Format("2006-01"), MaxMonth: max.Format("2006-01")}, DateRange{
		From: from.Format("2006-01-02"), To: to.Format("2006-01-02"),
		MinDate: from.Format("2006-01-02"), MaxDate: today.Format("2006-01-02"),
	}
}

// --- helpers ---

func writeJSON(w http.ResponseWriter, cacheControl string, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", cacheControl)
	json.NewEncoder(w).Encode(v)
}
