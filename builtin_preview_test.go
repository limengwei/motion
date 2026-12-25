package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInjectPreviewControls(t *testing.T) {
	if got := injectPreviewControls("<html><head><meta></head><body></body></html>"); !strings.HasPrefix(got, "<html><head>") || !strings.Contains(got, "addEventListener('message'") || strings.Count(got, "<head>") != 1 {
		t.Fatalf("script not injected into head: %s", got)
	}
	if got := injectPreviewControls("<body>"); !strings.HasPrefix(got, "<script>") {
		t.Fatalf("fallback missing: %s", got)
	}
}

func TestServeBuiltinPreview(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.previewPack(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}
	page := get("/preview/data.counter/builtin/landscape/index.html")
	if page.Code != 200 || !strings.Contains(page.Body.String(), "addEventListener('message'") || !strings.Contains(page.Body.String(), `data-duration="3"`) || !strings.Contains(page.Body.String(), "./fonts/font.css") {
		t.Fatalf("index: %d %s", page.Code, page.Body.String()[:200])
	}
	portrait := get("/preview/data.counter/builtin/portrait/index.html")
	if portrait.Code != 200 || !strings.Contains(portrait.Body.String(), `data-width="1080"`) {
		t.Fatalf("portrait: %d", portrait.Code)
	}
	for path, contentType := range map[string]string{
		"/preview/data.counter/builtin/landscape/motion.js":   "application/javascript",
		"/preview/data.counter/builtin/landscape/gsap.min.js": "application/javascript",
	} {
		if resp := get(path); resp.Code != 200 || resp.Header().Get("Content-Type") != contentType || resp.Body.Len() == 0 {
			t.Fatalf("%s: %d %s", path, resp.Code, resp.Header().Get("Content-Type"))
		}
	}
	fontResp := get("/preview/data.counter/builtin/landscape/fonts/font.css")
	if fontResp.Code == 200 {
		if fontResp.Header().Get("Access-Control-Allow-Origin") != "*" || fontResp.Header().Get("Content-Type") != "text/css" {
			t.Fatalf("font.css headers: %v", fontResp.Header())
		}
	}
	for _, path := range []string{
		"/preview/unknown.id/builtin/landscape/index.html",
		"/preview/data.counter/builtin/landscape/..%5csecret.txt",
		"/preview/data.counter/builtin/landscape/fonts/",
		"/preview/data.counter/builtin/landscape/fonts/..%5cmain.go",
	} {
		if resp := get(path); resp.Code != 404 {
			t.Fatalf("%s: %d", path, resp.Code)
		}
	}
}

func TestPackPreviewInjectsControls(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	id := "data.preview-inject"
	dir := filepath.Join(t.TempDir(), id)
	if err = os.CopyFS(dir, os.DirFS("studio/examples/data.counter")); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(dir, "motion.json")
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	raw = []byte(strings.NewReplacer("data.counter", id, "D01", "D18").Replace(string(raw)))
	if err = os.WriteFile(manifest, raw, 0600); err != nil {
		t.Fatal(err)
	}
	r, err := s.RegisterPack(dir)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	s.previewPack(w, httptest.NewRequest(http.MethodGet, "/preview/"+id+"/"+r.Revision+"/landscape/index.html?play=1", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "addEventListener('message'") {
		t.Fatalf("pack page: %d %s", w.Code, w.Body.String()[:200])
	}
}
