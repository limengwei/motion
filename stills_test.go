package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestAuthoredStills(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	id := "data.test-preview"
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
	art := filepath.Join(dir, "preview", "portrait")
	if err = os.MkdirAll(art, 0700); err != nil {
		t.Fatal(err)
	}
	webp, err := base64.StdEncoding.DecodeString("UklGRhwAAABXRUJQVlA4TBAAAAAvAUAAEAdQ/2hfAQMR0f8A")
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"cover", "sheet"} {
		if err = os.WriteFile(filepath.Join(art, kind+".webp"), webp, 0600); err != nil {
			t.Fatal(err)
		}
	}
	r, err := s.RegisterPack(dir)
	if err != nil {
		t.Fatal(err)
	}
	items := s.searchMCP(SearchInput{Query: id, Orientation: "portrait"})
	if len(items) != 1 || items[0].CoverPath == "" || items[0].SheetPath == "" || strings.HasPrefix(items[0].CoverPath, dir) {
		t.Fatalf("unusable paths %+v", items)
	}
	landscape := s.searchMCP(SearchInput{Query: id, Orientation: "landscape"})
	if len(landscape) != 1 || landscape[0].CoverPath != "" {
		t.Fatal(landscape)
	}
	if _, err = os.Stat(filepath.Join(s.root, "cache")); !os.IsNotExist(err) {
		t.Fatal("search wrote cache", err)
	}
	result, _, err := s.previewMotion(ctx, nil, PreviewInput{ID: id, Orientation: "portrait"})
	if err != nil {
		t.Fatal(err)
	}
	img := result.Content[0].(*mcp.ImageContent)
	if img.MIMEType != "image/webp" || !bytes.Equal(img.Data, webp) {
		t.Fatal("missing authored image")
	}
	url := "/stills/" + id + "/" + r.Revision + "/portrait/cover.webp"
	for _, tc := range []struct {
		method, path string
		status       int
	}{{"GET", url, 200}, {"HEAD", url, 200}, {"POST", url, 405}, {"GET", strings.Replace(url, r.Revision, "unknown", 1), 404}, {"GET", strings.Replace(url, "cover.webp", "motion.json", 1), 404}} {
		w := httptest.NewRecorder()
		s.serveStill(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.status {
			t.Fatalf("%s %s got %d", tc.method, tc.path, w.Code)
		}
		if tc.method == "GET" && tc.status == 200 && !bytes.Equal(w.Body.Bytes(), webp) {
			t.Fatal("HTTP content differs from MCP image")
		}
	}
	if err = os.WriteFile(filepath.Join(art, "sheet.webp"), webp[:20], 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.importPack(dir, true); err == nil {
		t.Fatal("truncated image accepted")
	}
	if len(s.PendingUpdates()) != 0 {
		t.Fatal("invalid update published")
	}
}
