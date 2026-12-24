package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBatchQueueLifecycle(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.db.Close() })
	bin := t.TempDir()
	for _, name := range []string{"node", "ffmpeg", "ffprobe", "hyperframes"} {
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		if err := os.WriteFile(filepath.Join(bin, name), []byte("stub"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	t.Setenv("HYPERFRAMES_BROWSER_PATH", filepath.Join(bin, "browser"))
	task := RenderOptions{ID: "data.counter"}
	_, err = s.SubmitBatch(BatchInput{Tasks: []RenderOptions{task, {ID: "missing"}}})
	if err == nil || !strings.Contains(err.Error(), "tasks[1]") {
		t.Fatalf("expected indexed validation error, got %v", err)
	}
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM tasks").Scan(&count); err != nil || count != 0 {
		t.Fatalf("partial enqueue: %d, %v", count, err)
	}

	b, err := s.SubmitBatch(BatchInput{Defaults: RenderDefaults{FPS: 24, Format: "mov"}, Tasks: []RenderOptions{task, {ID: "transition.shutters", RenderDefaults: RenderDefaults{FPS: 12}}, task}})
	if err != nil {
		t.Fatal(err)
	}
	first, _, err := s.claim(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var o RenderOptions
	if err := json.Unmarshal([]byte(first.raw), &o); err != nil || o.FPS != 24 || o.Format != "mov" {
		t.Fatalf("inherited options: %+v, %v", o, err)
	}
	stage := filepath.Join(s.root, "render.tmp")
	if err := os.WriteFile(stage, []byte("render result"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(s.outputPath(first.id, o)), 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.finish(ctx, first, o, stage, nil); err != nil {
		t.Fatal(err)
	}
	page, err := s.History(0)
	if err != nil || len(page.Entries) != 3 || page.Entries[2].Origin != "desktop" || page.Entries[2].CreatedAt == "" || page.Entries[2].State != "completed" {
		t.Fatalf("batch history %+v, %v", page, err)
	}
	var stored string
	if err := s.db.QueryRow("SELECT fingerprint FROM task_history WHERE task_id=?", first.id).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if fp, err := fileFingerprint(page.Entries[2].Output); err != nil || fp != stored || fp == "" {
		t.Fatalf("published fingerprint %q, expected %q, err %v", fp, stored, err)
	}

	second, active, err := s.claim(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(second.raw), &o); err != nil || o.FPS != 12 {
		t.Fatalf("item override: %+v, %v", o, err)
	}
	b, err = s.CancelBatch(b.ID)
	if err != nil || active.Err() == nil || b.Counts["cancelled"] != 2 || b.Counts["completed"] != 1 || b.Tasks[0].ID != first.id {
		t.Fatalf("cancel batch: %+v, %v", b, err)
	}
	if err := s.finish(ctx, second, o, "", context.Canceled); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RetryTask(second.id); err == nil {
		t.Fatal("retried cancelled task")
	}

	single, err := s.Submit(task)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= maxRenderAttempts; i++ {
		item, _, err := s.claim(ctx)
		if err != nil || item.attempt != i {
			t.Fatalf("claim %d: %+v, %v", i, item, err)
		}
		if err := s.finish(ctx, item, o, "", errors.New("test render failure")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.RetryTask(single.ID); err != nil {
		t.Fatal(err)
	}
	item, _, err := s.claim(ctx)
	if err != nil || item.attempt != 1 {
		t.Fatalf("retry claim %+v, %v", item, err)
	}
	if err := s.recoverQueue(ctx); err != nil {
		t.Fatal(err)
	}
	status, err := s.Status(single.ID)
	if err != nil || status.State != "queued" {
		t.Fatalf("recovery: %+v, %v", status, err)
	}
}
