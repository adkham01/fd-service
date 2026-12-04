// Package view renders the HTML pages and serves the static files.
package view

import (
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"slices"
	"strings"
)

// Renderer renders the page templates found in templates/pages. Every page is parsed once at
// startup, so a broken template stops the server from starting instead of failing a request.
type Renderer struct {
	pages  map[string]*template.Template
	static fs.FS
}

// New parses every template in fsys, which holds the templates/ and static/ directories.
func New(fsys fs.FS) (*Renderer, error) {
	files, err := fs.Glob(fsys, "templates/pages/*.html")
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no page templates found in templates/pages")
	}

	pages := make(map[string]*template.Template, len(files))
	for _, file := range files {
		t, err := template.New(path.Base(file)).ParseFS(fsys, file)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", file, err)
		}
		pages[strings.TrimSuffix(path.Base(file), ".html")] = t
	}

	static, err := fs.Sub(fsys, "static")
	if err != nil {
		return nil, fmt.Errorf("find static files: %w", err)
	}
	return &Renderer{pages: pages, static: static}, nil
}

// Pages returns the names of the available pages, sorted.
func (r *Renderer) Pages() []string {
	names := make([]string, 0, len(r.pages))
	for name := range r.pages {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// Render executes a page and writes it with the given status code. The page is rendered into a
// buffer first, so a template error is returned before anything has been sent and the caller
// can still answer with an error page. Errors while writing to the client are ignored: the
// client went away and there is nothing to do about it.
func (r *Renderer) Render(w http.ResponseWriter, status int, page string, data any) error {
	t, ok := r.pages[page]
	if !ok {
		return fmt.Errorf("unknown page %q", page)
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, page+".html", data); err != nil {
		return fmt.Errorf("render %s: %w", page, err)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
	return nil
}

// StaticHandler serves the files under /static/. It doesn't list directories.
func (r *Renderer) StaticHandler() http.Handler {
	files := http.FileServerFS(noListing{r.static})
	return http.StripPrefix("/static/", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		files.ServeHTTP(w, req)
	}))
}

// noListing hides directories so that /static/ answers 404 instead of listing the files.
type noListing struct{ fs.FS }

func (n noListing) Open(name string) (fs.File, error) {
	f, err := n.FS.Open(name)
	if err != nil {
		return nil, err
	}
	if info, err := f.Stat(); err == nil && info.IsDir() {
		_ = f.Close()
		return nil, fs.ErrNotExist
	}
	return f, nil
}
