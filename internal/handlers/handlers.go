package handlers

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"thundercitizen/internal/budget"
	"thundercitizen/internal/businesses"
	"thundercitizen/internal/cache"
	"thundercitizen/internal/council"
	"thundercitizen/internal/data"
	"thundercitizen/internal/database"
	"thundercitizen/internal/httperr"
	"thundercitizen/internal/logger"
	"thundercitizen/internal/middleware"
	"thundercitizen/internal/muni"
	"thundercitizen/internal/munisign"
	"thundercitizen/internal/system"
	"thundercitizen/internal/transit"
	"thundercitizen/internal/views"
	"thundercitizen/templates/pages"
)

var log = logger.New("handlers")

// Version info set via ldflags at build time.
var (
	Commit    = "dev"
	BuildTime = "unknown"
)

type Handlers struct {
	db         *pgxpool.Pool
	ledger     *budget.Ledger
	recorder   *transit.Recorder
	trust      *munisign.Trust
	muniStatus *muni.Status
}

type councilStore interface {
	ListMeetingSummaries(ctx context.Context, f council.MeetingFilter) ([]council.MeetingSummary, int, error)
	MeetingKeyItems(ctx context.Context, meetingID string, limit int) ([]string, error)
	CouncillorVoteStatsAll(ctx context.Context, term string) (map[string]council.CouncillorVoteStats, error)
	VoteMatrix(ctx context.Context, term string) ([]council.VoteMatrixMotion, []council.VoteMatrixRecord, error)
	MotionStats(ctx context.Context, term string) (int, int, int, error)
	SearchMotions(ctx context.Context, f council.MotionFilter) ([]council.MotionRow, int, error)
	GetMeetingByID(ctx context.Context, id string) (*council.MeetingDetail, error)
	GetMeetingBySlug(ctx context.Context, slug string) (*council.MeetingDetail, error)
	LoadVoteRecords(ctx context.Context, motionID int64) (*council.VoteRecord, error)
	LoadVoteRecordsByMeeting(ctx context.Context, meetingID string) (map[int64]*council.VoteRecord, error)
	LastScrapedAt(ctx context.Context) (time.Time, error)
}

var newCouncilStore = func(db *pgxpool.Pool) councilStore {
	return council.NewStore(db)
}

func New(db *pgxpool.Pool, recorder *transit.Recorder) *Handlers {
	return &Handlers{db: db, ledger: budget.NewLedger(db), recorder: recorder}
}

// renderPage sends the HTMX partial if the request is an HX-Request, otherwise the full page.
//
// Default Cache-Control is cache.Page (5 minutes) — generous enough that
// browsers don't hammer us on back-navigation or refresh spam, short enough
// that content updates propagate within a coffee break. Handlers that render
// live or rapidly-changing content should override the header before calling
// this. See internal/cache for the full strategy list.
func renderPage(w http.ResponseWriter, r *http.Request, partial, full templ.Component) {
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", cache.Page)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Add("Vary", "HX-Request")
	w.Header().Add("Vary", "HX-History-Restore-Request")
	if r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-History-Restore-Request") != "true" {
		w.Header().Set("HX-Push-Url", r.URL.String())
		partial.Render(r.Context(), w)
		return
	}
	full.Render(r.Context(), w)
}

// pageOffset parses a "page" query param and returns the SQL offset for the given limit.
func pageOffset(r *http.Request, limit int) int {
	if limit <= 0 {
		return 0
	}
	if p, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && p > 1 {
		const maxPage = 100_000
		if p > maxPage {
			p = maxPage
		}
		return (p - 1) * limit
	}
	return 0
}

func (h *Handlers) Home(w http.ResponseWriter, r *http.Request) {
	store := newCouncilStore(h.db)
	recent, _, err := store.ListMeetingSummaries(r.Context(), council.MeetingFilter{
		Limit: 3,
	})
	if err != nil {
		log.Warn("failed to load recent meetings", "err", err)
	}
	for i := range recent {
		limit := 3
		if recent[i].MotionCount >= 15 { // bigger meetings get a few more bullets
			limit = 5
		}
		recent[i].KeyItems, _ = store.MeetingKeyItems(r.Context(), recent[i].ID, limit)
	}

	vm := views.NewHomeViewModel(recent)
	pages.Home(vm).Render(r.Context(), w)
}

// Election is the short seasonal alias. It remains temporary so a future
// election can move the destination without leaving a stale permanent redirect
// in browser and search-engine caches.
func (h *Handlers) Election(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/election/2026", http.StatusFound)
}

// Election2026 renders the compiled, server-side candidate guide. The roster
// and research links are static on purpose: this page has no database or
// campaign-controlled feed in its request path.
func (h *Handlers) Election2026(w http.ResponseWriter, r *http.Request) {
	vm := views.NewElection2026ViewModel()
	renderPage(w, r, pages.Election2026Partial(vm), pages.Election2026(vm))
}

// Election2026CandidatesCSV exports the same compiled candidate information
// shown in the election guide. It deliberately shares the view model with the
// page so an editor cannot update one representation without the other.
func (h *Handlers) Election2026CandidatesCSV(w http.ResponseWriter, r *http.Request) {
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", cache.Page)
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="thunder-bay-2026-candidates.csv"`)

	csvw := csv.NewWriter(w)
	if err := csvw.Write([]string{
		"contest", "seats", "acclaimed",
		"candidate", "office_status", "summary",
		"candidate_page_url", "candidate_page_kind", "candidate_page_label",
		"social_profiles", "media_sources",
	}); err != nil {
		return
	}

	vm := views.NewElection2026ViewModel()
	for _, contest := range election2026Contests(vm) {
		for _, candidate := range contest.Candidates {
			row := []string{
				contest.Name, strconv.Itoa(contest.Seats),
				strconv.FormatBool(contest.Acclaimed),
				candidate.Name, candidate.OfficeStatus, candidate.Summary,
				candidatePageURL(candidate), candidatePageKind(candidate), candidatePageLabel(candidate),
				electionSocialProfiles(candidate), electionSources(candidate),
			}
			if err := csvw.Write(row); err != nil {
				return
			}
		}
	}
	csvw.Flush()
}

func election2026Contests(vm views.Election2026ViewModel) []views.ElectionContestView {
	contests := []views.ElectionContestView{vm.Mayor, vm.AtLarge}
	contests = append(contests, vm.Wards...)
	return append(contests, vm.Trustees...)
}

func candidatePageURL(c views.ElectionCandidateView) string {
	if c.Page != nil {
		return c.Page.URL
	}
	return ""
}
func candidatePageKind(c views.ElectionCandidateView) string {
	if c.Page != nil {
		return string(c.Page.Kind)
	}
	return ""
}
func candidatePageLabel(c views.ElectionCandidateView) string {
	if c.Page != nil {
		return c.Page.DisplayLabel()
	}
	return ""
}
func electionSocialProfiles(c views.ElectionCandidateView) string {
	profiles := make([]string, len(c.Socials))
	for i, social := range c.Socials {
		profiles[i] = social.Platform + ": " + social.URL
	}
	return strings.Join(profiles, "; ")
}

func electionSources(c views.ElectionCandidateView) string {
	sources := make([]string, len(c.Sources))
	for i, source := range c.Sources {
		sources[i] = source.Label + ": " + source.URL
	}
	return strings.Join(sources, "; ")
}

func (h *Handlers) Budget(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	vm, err := views.NewBudgetViewModel(views.DefaultBudgetYear, ctx, h.ledger)
	if err != nil {
		middleware.HandleUnavailable(ctx, w, "budget data unavailable", err)
		return
	}
	renderPage(w, r, pages.BudgetPartial(vm), pages.Budget(vm))
}

func (h *Handlers) Capital(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	vm, err := views.NewCapitalBudgetView(ctx, h.ledger)
	if err != nil {
		middleware.HandleUnavailable(ctx, w, "capital budget data unavailable", err)
		return
	}
	renderPage(w, r, pages.CapitalPartial(vm), pages.Capital(vm))
}

func (h *Handlers) Councillors(w http.ResponseWriter, r *http.Request) {
	store := newCouncilStore(h.db)
	ctx := r.Context()

	// Parse term from query param, default to current term
	termYear := data.DefaultTerm
	if q := r.URL.Query().Get("term"); q != "" {
		if y, err := strconv.Atoi(q); err == nil {
			if _, ok := data.CouncilByTerm[y]; ok {
				termYear = y
			}
		}
	}

	// Fetch vote data for verified terms (2022-2026 onward)
	var vd views.TermVoteData
	if termYear >= 2022 {
		term := data.TermRange(termYear)
		vs, err := store.CouncillorVoteStatsAll(ctx, term)
		if err != nil {
			middleware.HandleUnavailable(ctx, w, "councillor data unavailable", err)
			return
		}
		mm, mr, err := store.VoteMatrix(ctx, term)
		if err != nil {
			middleware.HandleUnavailable(ctx, w, "councillor data unavailable", err)
			return
		}
		vd = views.TermVoteData{
			VoteStats:     vs,
			MatrixMotions: mm,
			MatrixRecords: mr,
		}
	}

	vm := views.NewCouncillorsViewModel(termYear, vd)

	renderPage(w, r, pages.CouncillorsPartial(vm), pages.Councillors(vm))
}

func (h *Handlers) About(w http.ResponseWriter, r *http.Request) {
	store := newCouncilStore(h.db)
	lastMinutesCheck, _ := store.LastScrapedAt(r.Context())
	lastBundleCheck, _ := muni.LastCheckedAt(r.Context(), h.db)
	lastBusinessCheck := businesses.LastUpdatedAt("static/businesses/businesses.json")
	vm := views.NewAboutViewModel(time.Now().UTC(), h.recorder.Snapshot(), lastMinutesCheck, lastBundleCheck, lastBusinessCheck)
	pages.About(vm).Render(r.Context(), w)
}

func (h *Handlers) Mascot(w http.ResponseWriter, r *http.Request) {
	pages.Mascot().Render(r.Context(), w)
}

// NotFound renders the themed 404 page with a 404 status. Used for HTML
// page routes where a plain httperr JSON response would break the theme.
// API routes should continue to use httperr.NotFound (JSON).
func (h *Handlers) NotFound(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", cache.Page)
	w.WriteHeader(http.StatusNotFound)
	vm := views.NewNotFoundViewModel(r.Method, r.URL.Path)
	pages.NotFound(vm).Render(r.Context(), w)
}

func (h *Handlers) Council(w http.ResponseWriter, r *http.Request) {
	store := newCouncilStore(h.db)

	term := "2026-2030"
	explicitTerm := false
	switch r.URL.Query().Get("term") {
	case "2026":
		term = "2026-2030"
		explicitTerm = true
	case "2022":
		term = "2022-2026"
		explicitTerm = true
	}

	// Before the first 2026-2030 minutes post, default /minutes to 2022-2026
	// unless the user explicitly selected 2026-2030.
	var cachedStats *[3]int
	if !explicitTerm {
		if n, m, rv, err := store.MotionStats(r.Context(), term); err == nil {
			if n == 0 {
				term = "2022-2026"
			} else {
				s := [3]int{n, m, rv}
				cachedStats = &s
			}
		}
	}

	q := r.URL.Query().Get("q")
	isHTMXPartial := r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-History-Restore-Request") != "true"

	if q != "" && isHTMXPartial {
		mFilter := council.MotionFilter{
			Query: q,
			Term:  term,
			Limit: 25,
		}
		mFilter.Offset = pageOffset(r, mFilter.Limit)
		motions, mTotal, mErr := store.SearchMotions(r.Context(), mFilter)
		if mErr != nil {
			middleware.HandleUnavailable(r.Context(), w, "meeting data unavailable", mErr)
			return
		}
		mvm := views.NewMotionSearchViewModel(motions, mTotal, mFilter)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Add("Vary", "HX-Request")
		w.Header().Add("Vary", "HX-History-Restore-Request")
		w.Header().Set("HX-Push-Url", r.URL.String())
		pages.MotionSearchResults(mvm).Render(r.Context(), w)
		return
	}

	filter := council.MeetingFilter{
		Term:          term,
		Query:         q,
		RecordedVotes: r.URL.Query().Get("votes") == "1",
		Limit:         25,
	}
	filter.Offset = pageOffset(r, filter.Limit)

	meetings, total, err := store.ListMeetingSummaries(r.Context(), filter)
	if err != nil {
		middleware.HandleUnavailable(r.Context(), w, "meeting data unavailable", err)
		return
	}

	var stats [3]int
	if cachedStats != nil {
		stats = *cachedStats
	} else {
		meetingCount, totalMotions, recordedVotes, err := store.MotionStats(r.Context(), filter.Term)
		if err != nil {
			middleware.HandleUnavailable(r.Context(), w, "meeting data unavailable", err)
			return
		}
		stats = [3]int{meetingCount, totalMotions, recordedVotes}
	}

	vm := views.NewCouncilViewModel(meetings, total, stats, filter)

	// If there's a search query on a full page load, attach motion search results
	if q != "" {
		mFilter := council.MotionFilter{
			Query: q,
			Term:  term,
			Limit: 25,
		}
		mFilter.Offset = pageOffset(r, mFilter.Limit)
		motions, mTotal, mErr := store.SearchMotions(r.Context(), mFilter)
		if mErr != nil {
			middleware.HandleUnavailable(r.Context(), w, "meeting data unavailable", mErr)
			return
		}
		mvm := views.NewMotionSearchViewModel(motions, mTotal, mFilter)
		vm.MotionSearch = &mvm
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Add("Vary", "HX-Request")
		w.Header().Add("Vary", "HX-History-Restore-Request")
		pages.Council(vm).Render(r.Context(), w)
		return
	}

	renderPage(w, r, pages.CouncilTablePartial(vm), pages.Council(vm))
}

func (h *Handlers) Motions(w http.ResponseWriter, r *http.Request) {
	dest := "/minutes"
	if q := r.URL.RawQuery; q != "" {
		dest += "?" + q
	}
	http.Redirect(w, r, dest, http.StatusFound)
}

func (h *Handlers) CouncilMeeting(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("id")
	if slug == "" {
		httperr.BadRequest(w, "missing meeting ID")
		return
	}

	store := newCouncilStore(h.db)

	// Try slug first (e.g. "city-council-2026-02-17")
	md, err := store.GetMeetingBySlug(r.Context(), slug)
	if errors.Is(err, pgx.ErrNoRows) {
		// Fall back to UUID for old links — redirect to slug URL
		md, err = store.GetMeetingByID(r.Context(), slug)
		if errors.Is(err, pgx.ErrNoRows) {
			h.NotFound(w, r)
			return
		}
		if err != nil {
			middleware.HandleUnavailable(r.Context(), w, "meeting data unavailable", err)
			return
		}
		newSlug := council.MeetingSlug(md.Title, md.Date)
		http.Redirect(w, r, "/minutes/"+newSlug, http.StatusMovedPermanently)
		return
	}
	if err != nil {
		middleware.HandleUnavailable(r.Context(), w, "meeting data unavailable", err)
		return
	}

	// Batch-load all vote records for this meeting in one query.
	votesByMotion, err := store.LoadVoteRecordsByMeeting(r.Context(), md.ID)
	if err != nil {
		middleware.HandleUnavailable(r.Context(), w, "meeting data unavailable", err)
		return
	}
	for i := range md.Motions {
		if vr, ok := votesByMotion[md.Motions[i].ID]; ok {
			md.Motions[i].Votes = vr
		}
	}

	vm := views.NewMeetingViewModel(md)
	pages.CouncilMeeting(vm).Render(r.Context(), w)
}

func (h *Handlers) Version(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"commit":     Commit,
		"build_time": BuildTime,
	})
}

func (h *Handlers) Health(w http.ResponseWriter, r *http.Request) {
	w.Header().Add("Vary", "Accept")
	w.Header().Set("Cache-Control", cache.NoStore)
	if err := database.HealthCheck(r.Context(), h.db); err != nil {
		// Plain text on failure — Docker's wget healthcheck greps for
		// "OK", which this deliberately does not match.
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte("NOT OK: database unhealthy\n"))
		log.Error("health db check failed")
		return
	}

	// Content-negotiate three shapes:
	//   application/json → {"status":"OK"} for machine clients that
	//                      want to parse rather than grep
	//   text/html        → themed dashboard for browsers
	//   anything else    → plain "OK" for Docker's wget probe (sends
	//                      Accept: */* by default) — keeps the
	//                      healthcheck grep-match intact
	accept := r.Header.Get("Accept")
	switch {
	case strings.Contains(accept, "application/json"):
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"OK"}`))
	case strings.Contains(accept, "text/html"):
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		vm := system.NewHealthViewModel(
			valueOr(os.Getenv("TC_IMAGE"), "ghcr.io/thundercitizen/home:latest"),
			Commit,
			BuildTime,
			h.recorder.Snapshot(),
		)
		pages.Health(vm).Render(r.Context(), w)
	default:
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	}
}

// Businesses renders the Thunder Bay business directory and interactive map.
func (h *Handlers) Businesses(w http.ResponseWriter, r *http.Request) {
	sum, err := businesses.LoadSummary("static/businesses/businesses.json")
	if err != nil {
		log.Warn("failed to load businesses summary", "err", err)
	}
	vm := views.BuildBusinessesViewModel(sum)
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", cache.Page)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	pages.Businesses(vm).Render(r.Context(), w)
}

// BusinessLMIA renders the verbatim ESDC Positive LMIA audit table for Thunder Bay employers.
func (h *Handlers) BusinessLMIA(w http.ResponseWriter, r *http.Request) {
	doc, err := businesses.LoadLMIA("static/businesses/lmia.json")
	if err != nil {
		log.Warn("failed to load lmia dataset", "err", err)
	}
	vm := views.BuildLMIAViewModel(doc)
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", cache.Page)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	pages.BusinessLMIA(vm).Render(r.Context(), w)
}

// BusinessesRedirect permanently redirects the legacy /businesses URL to /business.
func (h *Handlers) BusinessesRedirect(w http.ResponseWriter, r *http.Request) {
	target := "/business"
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	http.Redirect(w, r, target, http.StatusMovedPermanently)
}

func valueOr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
