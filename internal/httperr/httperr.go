// Package httperr provides consistent JSON error responses for HTTP APIs.
package httperr

import (
	"encoding/json"
	"net/http"

	"thundercitizen/internal/logger"
)

var log = logger.New("http")

// Response is the standard JSON error body.
type Response struct {
	Error string `json:"error"`
	Code  int    `json:"code"`
}

// Write sends a JSON error response with the given status code and message.
func Write(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(Response{Error: msg, Code: code})
}

// BadRequest sends a 400 error. No server-side log — 400s are almost
// always the client's fault and logging every parse error turns logs
// into noise.
func BadRequest(w http.ResponseWriter, msg string) {
	Write(w, http.StatusBadRequest, msg)
}

// NotFound sends a 404 error. No server-side log — a missing row for a
// valid URL is an expected failure mode (user typed a bogus ID, bot
// scanning for PHP files, etc.). For "lookup that might be either 'no
// rows' or 'query actually failed'", distinguish the two at the call
// site with errors.Is(err, pgx.ErrNoRows) and route real errors to
// Internal() so they get logged.
func NotFound(w http.ResponseWriter, msg string) {
	Write(w, http.StatusNotFound, msg)
}

// Internal logs the error and sends a generic 500 to the client.
func Internal(w http.ResponseWriter, err error) {
	log.Error("internal error", "err", err)
	Write(w, http.StatusInternalServerError, "internal server error")
}

// Unavailable sends a 503 error. Use when there's no underlying error to
// log (e.g., a cache is warming, an upstream feed is not yet populated).
func Unavailable(w http.ResponseWriter, msg string) {
	Write(w, http.StatusServiceUnavailable, msg)
}
