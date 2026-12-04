package view_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/adkham01/goals-hub/internal/view"
	"github.com/adkham01/goals-hub/web"
)

func testFS() fstest.MapFS {
	return fstest.MapFS{
		"templates/layout.html":        {Data: []byte(`<html><title>{{.Title}}</title>{{template "header" .}}<main>{{template "content" .}}</main></html>`)},
		"templates/partials/head.html": {Data: []byte(`{{define "header"}}<header>{{static "css/site.css"}}</header>{{end}}`)},
		"templates/pages/hello.html":   {Data: []byte(`{{define "content"}}<p>Hello {{.Name}}</p>{{end}}`)},
		"templates/pages/broken.html":  {Data: []byte(`{{define "content"}}<p>{{.Missing}}</p>{{end}}`)},
		"static/css/site.css":          {Data: []byte(`body{color:red}`)},
		"static/js/app.js":             {Data: []byte(`console.log(1)`)},
	}
}

type data struct{ Title, Name string }

func TestNewParsesTheEmbeddedTemplates(t *testing.T) {
	r, err := view.New(web.FS)
	if err != nil {
		t.Fatalf("the embedded templates don't parse: %v", err)
	}

	pages := "," + strings.Join(r.Pages(), ",") + ","
	for _, want := range []string{"home", "browse", "profile", "public_profile", "profile_edit", "update", "edit_update", "error", "terms", "privacy", "guidelines"} {
		if !strings.Contains(pages, ","+want+",") {
			t.Errorf("page %q is missing; pages: %s", want, pages)
		}
	}
}

func TestNewFailsOnATemplateSyntaxError(t *testing.T) {
	fsys := testFS()
	fsys["templates/pages/bad.html"] = &fstest.MapFile{Data: []byte(`{{define "content"}}{{if}}{{end}}`)}

	_, err := view.New(fsys)

	if err == nil || !strings.Contains(err.Error(), "bad.html") {
		t.Errorf("error = %v, want one that names bad.html", err)
	}
}

func TestNewFailsWithoutTemplates(t *testing.T) {
	if _, err := view.New(fstest.MapFS{"static/a.css": {Data: []byte("x")}}); err == nil {
		t.Error("New accepted a file system without page templates")
	}
}

func TestPagesAreSorted(t *testing.T) {
	r, err := view.New(testFS())
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(r.Pages(), ","); got != "broken,hello" {
		t.Errorf("Pages() = %s, want broken,hello", got)
	}
}

func TestRenderPutsThePageInTheLayoutAndEscapesData(t *testing.T) {
	r, err := view.New(testFS())
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()

	err = r.Render(rec, http.StatusTeapot, "hello", data{Title: "Greeting", Name: "<b>Ada</b>"})

	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if rec.Code != http.StatusTeapot {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusTeapot)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{"<title>Greeting</title>", "<header>", "<p>Hello &lt;b&gt;Ada&lt;/b&gt;</p>"} {
		if !strings.Contains(body, want) {
			t.Errorf("body %q does not contain %q", body, want)
		}
	}
}

func TestStaticURLsCarryAContentHash(t *testing.T) {
	r, err := view.New(testFS())
	if err != nil {
		t.Fatal(err)
	}
	first := httptest.NewRecorder()
	_ = r.Render(first, http.StatusOK, "hello", data{})

	changed := testFS()
	changed["static/css/site.css"] = &fstest.MapFile{Data: []byte(`body{color:blue}`)}
	r2, _ := view.New(changed)
	second := httptest.NewRecorder()
	_ = r2.Render(second, http.StatusOK, "hello", data{})

	if !strings.Contains(first.Body.String(), "/static/css/site.css?v=") {
		t.Errorf("no versioned URL in %q", first.Body.String())
	}
	if first.Body.String() == second.Body.String() {
		t.Error("the URL did not change when the file changed")
	}
}

func TestRenderWritesNothingWhenTheTemplateFails(t *testing.T) {
	r, err := view.New(testFS())
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()

	err = r.Render(rec, http.StatusOK, "broken", data{})

	if err == nil {
		t.Fatal("Render did not report the template error")
	}
	if rec.Body.Len() != 0 || rec.Result().Header.Get("Content-Type") != "" {
		t.Errorf("a failed render must not write a partial page; body = %q", rec.Body.String())
	}
}

func TestRenderRejectsAnUnknownPage(t *testing.T) {
	r, err := view.New(testFS())
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Render(httptest.NewRecorder(), http.StatusOK, "nope", nil); err == nil {
		t.Error("Render accepted an unknown page")
	}
}

func TestStaticHandlerServesFilesWithTheRightTypeAndCacheHeader(t *testing.T) {
	r, err := view.New(testFS())
	if err != nil {
		t.Fatal(err)
	}
	h := r.StaticHandler()

	tests := []struct{ path, wantType, wantCache string }{
		{"/static/css/site.css", "text/css", "max-age=3600"},
		{"/static/js/app.js", "text/javascript", "max-age=3600"},
		{"/static/css/site.css?v=abc123", "text/css", "immutable"},
	}
	for _, tt := range tests {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))

		if rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", tt.path, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, tt.wantType) {
			t.Errorf("GET %s Content-Type = %q, want %s", tt.path, ct, tt.wantType)
		}
		if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, tt.wantCache) {
			t.Errorf("GET %s Cache-Control = %q, want %s", tt.path, cc, tt.wantCache)
		}
	}
}

func TestStaticHandlerDoesNotListDirectories(t *testing.T) {
	r, err := view.New(testFS())
	if err != nil {
		t.Fatal(err)
	}
	h := r.StaticHandler()

	for _, path := range []string{"/static/", "/static/css/", "/static/css", "/static/missing.css"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "site.css") {
			t.Errorf("GET %s lists files: %q", path, rec.Body.String())
		}
	}
}
