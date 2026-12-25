package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func mockRenderEnvironment(t *testing.T) {
	t.Helper()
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
}

func TestBatchPresetPrecedence(t *testing.T) {
	warm, reset, text := "warm", "", "single title"
	defaults := RenderDefaults{Preset: &warm, Params: map[string]any{"text": "batch title", "color": "#123456"}}
	first := inherit(RenderOptions{}, defaults)
	if first.presetName() != warm || packValues(first)["text"] != "batch title" {
		t.Fatalf("missing shared defaults: %+v", first)
	}
	second := inherit(RenderOptions{RenderDefaults: RenderDefaults{Preset: &reset, Text: &text, Params: map[string]any{"color": "#ffffff"}}}, defaults)
	values := packValues(second)
	if second.presetName() != "" || values["text"] != text || values["color"] != "#ffffff" || defaults.Params["text"] != "batch title" {
		t.Fatalf("individual overrides: %+v", second)
	}
}

func TestBatchQueueLifecycle(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.db.Close() })
	mockRenderEnvironment(t)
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

func TestSharedConcurrencyAndTargetedCancellation(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	s, err := openStudio(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	// Interleave a batch with two unrelated jobs in submission order.
	for _, id := range []string{"batch-1", "desktop", "batch-2", "batch-3", "next"} {
		if _, err := s.db.Exec("INSERT INTO tasks(id,state,input) VALUES(?,'queued','{}')", id); err != nil {
			t.Fatal(err)
		}
	}
	for pos, id := range []string{"batch-1", "batch-2", "batch-3"} {
		if _, err := s.db.Exec("INSERT INTO batch_items VALUES('batch',?,?)", pos, id); err != nil {
			t.Fatal(err)
		}
	}
	claim := func(id string) (claimedTask, context.Context) {
		t.Helper()
		job, run, err := s.claim(ctx)
		if err != nil || job.id != id {
			t.Fatalf("wanted %s, claimed %+v: %v", id, job, err)
		}
		return job, run
	}
	assertFull := func() {
		t.Helper()
		if job, _, err := s.claim(ctx); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("new claim at capacity: %+v, %v", job, err)
		}
	}
	finishCancelled := func(job claimedTask) {
		t.Helper()
		if err := s.finish(ctx, job, RenderOptions{}, "", context.Canceled); err != nil {
			t.Fatal(err)
		}
	}
	first, firstCtx := claim("batch-1")
	assertFull()
	if err := s.SetRenderConcurrency(3); err != nil {
		t.Fatal(err)
	}
	other, otherCtx := claim("desktop")
	second, secondCtx := claim("batch-2")
	assertFull()
	if err := s.SetRenderConcurrency(1); err != nil {
		t.Fatal(err)
	}
	if firstCtx.Err() != nil || secondCtx.Err() != nil || otherCtx.Err() != nil {
		t.Fatal("lowering concurrency interrupted active jobs")
	}
	if err := s.SetRenderConcurrency(0); err == nil {
		t.Fatal("accepted zero concurrency")
	}
	if err := s.SetRenderConcurrency(-1); err == nil {
		t.Fatal("accepted negative concurrency")
	}
	batch, err := s.CancelBatch("batch")
	if err != nil || batch.Counts["cancelled"] != 3 || firstCtx.Err() == nil || secondCtx.Err() == nil || otherCtx.Err() != nil {
		t.Fatalf("batch cancellation: %+v, %v", batch, err)
	}
	overview, err := s.RenderQueue()
	if err != nil || overview != (QueueOverview{Concurrency: 1, Occupied: 3, Queued: 1}) {
		t.Fatalf("unexpected queue while renderers exit: %+v, %v", overview, err)
	}
	finishCancelled(first)
	assertFull()
	finishCancelled(second)
	assertFull()
	if _, err := s.CancelTask(other.id); err != nil || otherCtx.Err() == nil {
		t.Fatalf("cancel single job: %v", err)
	}
	finishCancelled(other)
	last, _ := claim("next")
	if _, err := s.CancelTask(last.id); err != nil {
		t.Fatal(err)
	}
	finishCancelled(last)
	if err := s.SetRenderConcurrency(2); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStudio(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.db.Close()
	overview, err = reopened.RenderQueue()
	if err != nil || overview != (QueueOverview{Concurrency: 2}) {
		t.Fatalf("reopened: %+v, %v", overview, err)
	}
}
