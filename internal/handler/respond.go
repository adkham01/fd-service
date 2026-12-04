package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
)

// render writes a page. Rendering is buffered, so if a template fails nothing has been sent yet
// and a plain 500 can still be returned.
func (s *server) render(w http.ResponseWriter, r *http.Request, status int, page string, data any) {
	if err := s.Views.Render(w, status, page, data); err != nil {
		s.logger(r).Error("render page", "page", page, "err", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
	}
}

// fail shows the error page with a message that is safe to show to anyone. It doesn't query
// the database: it shows the signed-in user only if an earlier step already loaded them.
func (s *server) fail(w http.ResponseWriter, r *http.Request, status int, message string) {
	base := Base{Title: http.StatusText(status)}
	if u, ok := userFrom(r); ok {
		base.Viewer = &u
	}
	s.render(w, r, status, "error", errorView{
		Base:      base,
		Status:    status,
		Heading:   http.StatusText(status),
		Message:   message,
		RequestID: requestID(r.Context()),
	})
}

// serverError logs err and shows a generic 500 page. The details stay in the log: they can
// contain SQL errors that visitors shouldn't see.
func (s *server) serverError(w http.ResponseWriter, r *http.Request, err error) {
	s.logger(r).Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	s.fail(w, r, http.StatusInternalServerError, "Something went wrong on our side. Please try again in a moment.")
}

func (s *server) notFound(w http.ResponseWriter, r *http.Request) {
	s.fail(w, r, http.StatusNotFound, "We couldn't find that page.")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// parseID reads a positive integer ID.
func parseID(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	return n, err == nil && n > 0
}
