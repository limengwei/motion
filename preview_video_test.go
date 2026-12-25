package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestVideoPreviewLifecycle(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	mockRenderEnvironment(t)

	task, err := s.SubmitVideoPreview(VideoPreviewInput{ID: "data.counter"})
	if err != nil {
		t.Fatal(err)
	}
	if task.State != "queued" {
		t.Fatalf("state %q", task.State)
	}
	var taskID, path string
	if err := s.db.QueryRow("SELECT task_id,path FROM preview_cache").Scan(&taskID, &path); err != nil {
		t.Fatal(err)
	}
	if taskID != task.ID || filepath.Base(path) != task.ID+".mp4" || filepath.Dir(path) != s.videoPreviewDir("data.counter", s.builtinRevision, "landscape") {
		t.Fatalf("cache row %q %q", taskID, path)
	}

	// The same request shares the in-flight task instead of enqueueing a second one.
	dup, err := s.SubmitVideoPreview(VideoPreviewInput{ID: "data.counter"})
	if err != nil || dup.ID != task.ID || dup.State != "queued" {
		t.Fatalf("dedupe: %+v, %v", dup, err)
	}
	color := "#112233"
	other, err := s.SubmitVideoPreview(VideoPreviewInput{ID: "data.counter", Color: color})
	if err != nil || other.ID == task.ID {
		t.Fatalf("variant task: %+v, %v", other, err)
	}

	job, _, err := s.claim(ctx)
	if err != nil {
		t.Fatal(err)
	}
	staged := filepath.Join(s.root, "render.tmp")
	if err := os.WriteFile(staged, []byte("preview video"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	var input queuedRender
	if err := json.Unmarshal([]byte(job.raw), &input); err != nil {
		t.Fatal(err)
	}
	if input.Format != "mp4" || input.OutputDir != filepath.Dir(path) {
		t.Fatalf("render options: %+v", input)
	}
	if err := s.finish(ctx, job, input.RenderOptions, staged, nil); err != nil {
		t.Fatal(err)
	}

	// A finished preview is served from the cache without a new task.
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM tasks").Scan(&count); err != nil || count != 2 {
		t.Fatalf("task count %d, %v", count, err)
	}
	hit, err := s.SubmitVideoPreview(VideoPreviewInput{ID: "data.counter"})
	if err != nil || hit.ID != task.ID || hit.State != "completed" || hit.Output != path {
		t.Fatalf("cache hit: %+v, %v", hit, err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "preview video" {
		t.Fatalf("cached file: %q, %v", data, err)
	}
	if err := s.db.QueryRow("SELECT COUNT(*) FROM tasks").Scan(&count); err != nil || count != 2 {
		t.Fatalf("cache hit enqueued work: %d, %v", count, err)
	}
}

func TestVideoPreviewRetriesFailedTask(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	mockRenderEnvironment(t)
	first, err := s.SubmitVideoPreview(VideoPreviewInput{ID: "data.counter"})
	if err != nil {
		t.Fatal(err)
	}
	job, _, err := s.claim(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if job.id != first.ID {
		t.Fatalf("claimed %q", job.id)
	}
	var input queuedRender
	if err := json.Unmarshal([]byte(job.raw), &input); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= maxRenderAttempts; i++ {
		if err := s.finish(ctx, job, input.RenderOptions, "", errors.New("render failed")); err != nil {
			t.Fatal(err)
		}
		if i == maxRenderAttempts {
			break
		}
		job, _, err = s.claim(ctx)
		if err != nil {
			t.Fatal(err)
		}
	}
	// A permanently failed preview is replaced by a fresh task on the next request.
	second, err := s.SubmitVideoPreview(VideoPreviewInput{ID: "data.counter"})
	if err != nil || second.ID == first.ID || second.State != "queued" {
		t.Fatalf("replacement: %+v, %v", second, err)
	}
}

func TestEvictPreviewVideos(t *testing.T) {
	dir := t.TempDir()
	other := filepath.Join(dir, "notes.txt")
	write := func(name, content string, mod time.Time) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	base := time.Now().Add(-time.Hour)
	write("old.mp4", "123456", base)
	write("new.mp4", "1234", base.Add(time.Minute))
	if err := os.WriteFile(other, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	evictPreviewVideos(dir, 9)
	if _, err := os.Stat(filepath.Join(dir, "old.mp4")); !os.IsNotExist(err) {
		t.Fatal("oldest preview kept")
	}
	for _, name := range []string{"new.mp4", "notes.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("%s evicted: %v", name, err)
		}
	}
	// Under budget, nothing changes.
	evictPreviewVideos(dir, 100)
	if _, err := os.Stat(filepath.Join(dir, "new.mp4")); err != nil {
		t.Fatal("eviction below budget")
	}
}
