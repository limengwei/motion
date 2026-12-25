package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeImageFile(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("fake image payload"), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestBuiltinImageInput(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	source := t.TempDir()
	image := writeImageFile(t, source, "avatar.png")

	o := RenderOptions{ID: "packaging.lower-third", RenderDefaults: RenderDefaults{Image: &image}}
	if _, err = s.resolve(&o); err != nil {
		t.Fatal(err)
	}
	dir, err := s.stageSource(&o)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	html, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), `"image":"inputs/`) {
		t.Fatal("staged params do not reference the copied image")
	}
	entries, err := os.ReadDir(filepath.Join(dir, "inputs"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("inputs dir: %v, %v", entries, err)
	}

	// Missing and non-image files are rejected at submit time.
	missing := filepath.Join(source, "gone.png")
	o = RenderOptions{ID: "packaging.lower-third", RenderDefaults: RenderDefaults{Image: &missing}}
	if _, err = s.resolve(&o); err == nil || !strings.Contains(err.Error(), "不可用") {
		t.Fatalf("missing image accepted: %v", err)
	}
	notImage := writeImageFile(t, source, "notes.txt")
	o = RenderOptions{ID: "packaging.lower-third", RenderDefaults: RenderDefaults{Image: &notImage}}
	if _, err = s.resolve(&o); err == nil || !strings.Contains(err.Error(), "PNG") {
		t.Fatalf("non-image accepted: %v", err)
	}
	relative := "avatar.png"
	o = RenderOptions{ID: "packaging.lower-third", RenderDefaults: RenderDefaults{Image: &relative}}
	if _, err = s.resolve(&o); err == nil || !strings.Contains(err.Error(), "绝对路径") {
		t.Fatalf("relative path accepted: %v", err)
	}
}

func TestPackImageInput(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	id := "packaging.image-bar"
	dir := filepath.Join(t.TempDir(), id)
	if err = os.CopyFS(dir, os.DirFS("studio/examples/data.counter")); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(dir, "motion.json")
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	raw = []byte(strings.NewReplacer(
		"data.counter", id,
		"D01", "P18",
		"\"数据\"", "\"包装\"",
		`"color": {`, `"avatar": {"type": "string", "title": "头像", "default": "", "x-group": "basic"},`+"\n    "+`"color": {`,
	).Replace(string(raw)))
	if err = os.WriteFile(manifest, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RegisterPack(dir); err != nil {
		t.Fatal(err)
	}
	source := t.TempDir()
	image := writeImageFile(t, source, "logo.jpeg")

	o := RenderOptions{ID: id, RenderDefaults: RenderDefaults{Params: map[string]any{"avatar": image}}}
	if _, err = s.resolve(&o); err != nil {
		t.Fatal(err)
	}
	staged, err := s.stageSource(&o)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(staged)
	html, err := os.ReadFile(filepath.Join(staged, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	// The staged page must reference the copied file instead of the original absolute path.
	escaped, _ := json.Marshal(image)
	if strings.Contains(string(html), string(escaped)) {
		t.Fatal("absolute path still present")
	}
	if !strings.Contains(string(html), `"avatar":"inputs/`) {
		t.Fatal("relative image reference missing")
	}
	if entries, err := os.ReadDir(filepath.Join(staged, "inputs")); err != nil || len(entries) != 1 {
		t.Fatalf("inputs dir: %v, %v", entries, err)
	}

	missing := filepath.Join(source, "lost.png")
	o = RenderOptions{ID: id, RenderDefaults: RenderDefaults{Params: map[string]any{"avatar": missing}}}
	if _, err = s.resolve(&o); err == nil || !strings.Contains(err.Error(), "avatar") {
		t.Fatalf("missing pack image accepted: %v", err)
	}
}
