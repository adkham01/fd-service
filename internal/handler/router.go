package handler

import (
	"net/http"
	"slices"
	"strings"
)

// router wraps http.ServeMux so that a known path used with the wrong method answers 405 with
// an Allow header, and an unknown path answers with the site's 404 page.
type router struct {
	s       *server
	mux     *http.ServeMux
	methods map[string][]string // path pattern -> methods it supports
}

func newRouter(s *server) *router {
	return &router{s: s, mux: http.NewServeMux(), methods: map[string][]string{}}
}

func (rt *router) handle(method, pattern string, h http.Handler) {
	rt.mux.Handle(method+" "+pattern, h)
	rt.methods[pattern] = append(rt.methods[pattern], method)
}

func (rt *router) handleFunc(method, pattern string, h http.HandlerFunc) {
	rt.handle(method, pattern, h)
}

// build registers the 405 and 404 fallbacks and returns the finished mux.
func (rt *router) build() http.Handler {
	for pattern, methods := range rt.methods {
		allow := slices.Clone(methods)
		if slices.Contains(allow, http.MethodGet) {
			allow = append(allow, http.MethodHead)
		}
		slices.Sort(allow)
		rt.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Allow", strings.Join(allow, ", "))
			rt.s.fail(w, r, http.StatusMethodNotAllowed, "That page doesn't support this action.")
		})
	}
	rt.mux.HandleFunc("/", rt.s.notFound)
	return rt.mux
}
