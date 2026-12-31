package transit

import "net/http"

// dataDownload retires request-time raw exports. Published aggregate reports
// are available from the Method page without database work.
func (h *Handler) dataDownload(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/transit/method#downloads", http.StatusSeeOther)
}
