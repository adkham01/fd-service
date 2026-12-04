// Package view renders the HTML pages and serves the static files.
package view

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"
)

const layoutFile = "templates/layout.html"

// Renderer renders the pages found in templates/pages inside the shared layout and partials.
// Every page is parsed once at startup, so a broken template stops the server from starting
// instead of failing a request.
type Renderer struct {
	pages  map[string]*template.Template
	static fs.FS
}

// New parses the templates in fsys, which holds the templates/ and static/ directories.
func New(fsys fs.FS) (*Renderer, error) {
	pageFiles, err := fs.Glob(fsys, "templates/pages/*.html")
	if err != nil {
		return nil, err
	}
	if len(pageFiles) == 0 {
		return nil, fmt.Errorf("no page templates found in templates/pages")
	}
	partials, err := fs.Glob(fsys, "templates/partials/*.html")
	if err != nil {
		return nil, err
	}

	static, err := fs.Sub(fsys, "static")
	if err != nil {
		return nil, fmt.Errorf("find static files: %w", err)
	}
	assets, err := hashAssets(static)
	if err != nil {
		return nil, fmt.Errorf("hash static files: %w", err)
	}
	helpers := funcs(assets, time.Now)

	pages := make(map[string]*template.Template, len(pageFiles))
	for _, page := range pageFiles {
		files := append([]string{layoutFile}, partials...)
		files = append(files, page)
		t, err := template.New(path.Base(layoutFile)).Funcs(helpers).ParseFS(fsys, files...)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", page, err)
		}
		pages[strings.TrimSuffix(path.Base(page), ".html")] = t
	}
	return &Renderer{pages: pages, static: static}, nil
}

// hashAssets returns a short hash of every static file, keyed by its path such as "css/style.css".
func hashAssets(static fs.FS) (map[string]string, error) {
	assets := map[string]string{}
	err := fs.WalkDir(static, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		content, err := fs.ReadFile(static, name)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(content)
		assets[name] = hex.EncodeToString(sum[:5])
		return nil
	})
	return assets, err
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
	if err := t.ExecuteTemplate(&buf, path.Base(layoutFile), data); err != nil {
		return fmt.Errorf("render %s: %w", page, err)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
	return nil
}

// StaticHandler serves the files under /static/. It doesn't list directories. A request with
// the ?v= hash from the static template function can be cached for a year, because the URL
// changes when the file does.
func (r *Renderer) StaticHandler() http.Handler {
	files := http.FileServerFS(noListing{r.static})
	return http.StripPrefix("/static/", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Query().Get("v") != "" {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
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
