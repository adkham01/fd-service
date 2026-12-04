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
		"templates/pages/hello.html":  {Data: []byte(`<p>Hello {{.Name}}</p>`)},
		"templates/pages/broken.html": {Data: []byte(`<p>{{.Missing}}</p>`)},
		"static/css/site.css":         {Data: []byte(`body{color:red}`)},
		"static/js/app.js":            {Data: []byte(`console.log(1)`)},
	}
}

func TestNewParsesTheEmbeddedTemplates(t *testing.T) {
	r, err := view.New(web.FS)
	if err != nil {
		t.Fatalf("the embedded templates don't parse: %v", err)
	}

	pages := strings.Join(r.Pages(), ",")
	for _, want := range []string{"home", "browse", "profile", "public_profile", "profile_edit", "update", "edit_update", "error", "terms", "privacy", "guidelines"} {
		if !strings.Contains(","+pages+",", ","+want+",") {
			t.Errorf("page %q is missing; pages: %s", want, pages)
		}
	}
}

func TestNewFailsOnATemplateSyntaxError(t *testing.T) {
	fsys := testFS()
	fsys["templates/pages/bad.html"] = &fstest.MapFile{Data: []byte(`{{if}}`)}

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

func TestRenderWritesTheStatusAndTheEscapedPage(t *testing.T) {
	r, err := view.New(testFS())
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()

	err = r.Render(rec, http.StatusTeapot, "hello", map[string]string{"Name": "<b>Ada</b>"})

	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if rec.Code != http.StatusTeapot {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusTeapot)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
	if got := rec.Body.String(); got != `<p>Hello &lt;b&gt;Ada&lt;/b&gt;</p>` {
		t.Errorf("body = %q, want the name HTML-escaped", got)
	}
}

func TestRenderWritesNothingWhenTheTemplateFails(t *testing.T) {
	r, err := view.New(testFS())
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()

	err = r.Render(rec, http.StatusOK, "broken", struct{ Name string }{"x"})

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

func TestStaticHandlerServesFilesWithTheRightType(t *testing.T) {
	r, err := view.New(testFS())
	if err != nil {
		t.Fatal(err)
	}
	h := r.StaticHandler()

	for path, wantType := range map[string]string{
		"/static/css/site.css": "text/css",
		"/static/js/app.js":    "text/javascript",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

		if rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", path, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, wantType) {
			t.Errorf("GET %s Content-Type = %q, want %s", path, ct, wantType)
		}
		if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "max-age") {
			t.Errorf("GET %s has no cache header (%q)", path, cc)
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
