// Package middleware provides HTTP middleware for the application.
package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"thundercitizen/internal/cache"
	"thundercitizen/internal/logger"
)

// IsNonPagePath reports whether path is a non-HTML-page endpoint (APIs,
// static assets, health/version probes, internal OG renderer). Shared by
// PageUnavailable, analytics tracking, and the 404 suggestion registry.
func IsNonPagePath(path string) bool {
	return path == "/health" ||
		path == "/version" ||
		path == "/og/render" ||
		strings.HasPrefix(path, "/api/") ||
		strings.HasPrefix(path, "/static/")
}

var baseLog = logger.New("http")

// RequestID generates a short random id, attaches a logger tagged with
// that id to the request context, and mirrors the id on the response via
// X-Request-ID. Downstream handlers and middleware should reach for
// logger.FromContext(r.Context()) so their logs carry the same id —
// this is what lets you grep `req_id=abc123` across the request log,
// any handler logs, and the panic log for a single request.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := newRequestID()
		l := baseLog.With("req_id", id)
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(logger.Into(r.Context(), l)))
	})
}

func newRequestID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// RequestLogger logs method, path, status, and duration for every request.
// Level is status-aware: 5xx at Error, 4xx at Warn, everything else at
// Info. Pulls the logger from the request context so the per-request id
// set by RequestID is included.
func RequestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := NewStatusWriter(w)
		next.ServeHTTP(sw, r)
		l := logger.FromContext(r.Context())
		attrs := []any{
			"method", r.Method,
			"path", r.URL.Path,
			"status", sw.Status(),
			"duration", time.Since(start),
		}
		switch {
		case sw.Status() >= 500:
			l.Error("request", attrs...)
		case sw.Status() >= 400:
			l.Warn("request", attrs...)
		default:
			l.Info("request", attrs...)
		}
	})
}

// Recoverer catches panics, logs the stack trace, and returns 500. Pulls
// the logger from the request context so the panic log carries the same
// req_id as the rest of the request's logs.
func Recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				if err == http.ErrAbortHandler {
					panic(err)
				}
				logger.FromContext(r.Context()).Error("panic recovered",
					"err", err,
					"method", r.Method,
					"path", r.URL.Path,
					"stack", string(debug.Stack()),
				)
				w.Header().Set("Cache-Control", cache.NoStore)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusInternalServerError)
				w.Write([]byte(`{"error":"internal server error","code":500}`))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// SecureHeaders sets basic security headers on every response.
func SecureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

// PageCache sets a default Cache-Control header for HTML page routes.
// Pass one of the strategies from internal/cache (typically cache.Page).
// Inner handlers can still override by setting their own Cache-Control
// before the first Write — e.g. a live page that needs no-cache.
func PageCache(value string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", value)
			next.ServeHTTP(w, r)
		})
	}
}

// NoCacheInDev overwrites Cache-Control to "no-store" on every response
// whenever the environment is anything other than "production". Use it as
// the outermost cache middleware so it neutralizes whatever any inner
// handler set — there are 20+ Cache-Control call sites scattered across
// the page handlers, transit API, and static-file shim, and rather than
// audit each one for staleness during development we punt that whole
// problem at the boundary.
//
// In production this is a no-op: NoCacheInDev returns the next handler
// untouched, so production keeps every Cache-Control / max-age value the
// inner handlers chose. Zero perf cost in prod, zero stale work in dev.
//
// Implementation note: we can't just set the header at the top of the
// chain because inner handlers explicitly call w.Header().Set("Cache-
// Control", ...) before WriteHeader, which clobbers our value. Instead we
// wrap ResponseWriter and overwrite the header at the moment headers are
// flushed (the first WriteHeader OR Write call). This catches every
// inner Set call regardless of when it ran.
func NoCacheInDev(env string) func(http.Handler) http.Handler {
	if env == "production" {
		return func(next http.Handler) http.Handler { return next }
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(&noCacheWriter{ResponseWriter: w}, r)
		})
	}
}

// noCacheWriter intercepts WriteHeader and Write to overwrite the
// Cache-Control header (and the legacy Pragma / Expires headers) right
// before the first byte is sent. Used by NoCacheInDev.
type noCacheWriter struct {
	http.ResponseWriter
	stamped bool
}

func (w *noCacheWriter) stampNoCache() {
	if w.stamped {
		return
	}
	h := w.Header()
	h.Set("Cache-Control", cache.NoStore+", max-age=0")
	h.Set("Pragma", "no-cache")
	h.Set("Expires", "0")
	w.stamped = true
}

func (w *noCacheWriter) WriteHeader(code int) {
	w.stampNoCache()
	w.ResponseWriter.WriteHeader(code)
}

func (w *noCacheWriter) Write(b []byte) (int, error) {
	w.stampNoCache()
	return w.ResponseWriter.Write(b)
}

// Flush implements http.Flusher for SSE compatibility — the transit
// vehicle stream needs Flush to push events to the browser.
func (w *noCacheWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap exposes the wrapped ResponseWriter so http.NewResponseController
// can reach the underlying connection (used by the SSE handler to clear
// the server's write deadline).
func (w *noCacheWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// StatusWriter wraps http.ResponseWriter to capture the first written status
// code while preserving http.Flusher and http.ResponseController access.
type StatusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

// NewStatusWriter returns a StatusWriter defaulting to 200 OK.
func NewStatusWriter(w http.ResponseWriter) *StatusWriter {
	return &StatusWriter{ResponseWriter: w, status: http.StatusOK}
}

// Status returns the captured HTTP status code.
func (w *StatusWriter) Status() int { return w.status }

func (w *StatusWriter) WriteHeader(code int) {
	if w.wroteHeader {
		return
	}
	w.status = code
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(code)
}

func (w *StatusWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.wroteHeader = true
	}
	return w.ResponseWriter.Write(b)
}

// Flush implements http.Flusher for SSE support.
func (w *StatusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap exposes the wrapped ResponseWriter so helpers like
// http.NewResponseController can reach the underlying connection
// (used by the SSE handler to clear the server's write deadline).
func (w *StatusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
