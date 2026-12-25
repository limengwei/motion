package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
)

func TestWorkspaceFreezesEachSubmission(t *testing.T) {
	mockRenderEnvironment(t)
	ctx := context.Background()
	root := t.TempDir()
	s, err := openStudio(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	w, err := s.createWorkspace(RenderOptions{ID: "data.counter", RenderDefaults: RenderDefaults{FPS: 12, Format: "mov"}})
	if err != nil {
		t.Fatal(err)
	}
	submit := func(value string) Task {
		t.Helper()
		if err := os.WriteFile(filepath.Join(w.Directory, "motion.js"), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
		task, err := s.submitWorkspace(WorkspaceRenderInput{WorkspaceID: w.WorkspaceID})
		if err != nil {
			t.Fatal(err)
		}
		return task
	}
	a := submit("first edit")
	b := submit("second edit")
	running, _, err := s.claim(ctx)
	if err != nil || running.id != a.ID {
		t.Fatalf("claim: %+v, %v", running, err)
	}
	var input queuedRender
	if err := json.Unmarshal([]byte(running.raw), &input); err != nil || input.WorkspaceID != w.WorkspaceID || input.Format != "mov" || input.FPS != 12 || input.ID != "data.counter" {
		t.Fatalf("queued source %+v, %v", input, err)
	}
	if err := os.RemoveAll(w.Directory); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStudio(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.db.Close()
	orphan := reopened.snapshotPath(uuid.NewString())
	if err := os.WriteFile(orphan, []byte("interrupted submission"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := reopened.recoverQueue(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(orphan); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("orphan snapshot still present: %v", err)
	}
	for _, test := range []struct {
		task Task
		want string
	}{{a, "first edit"}, {b, "second edit"}} {
		status, err := reopened.Status(test.task.ID)
		if err != nil || status.State != "queued" {
			t.Fatalf("recovered task %+v, %v", status, err)
		}
		for range 2 {
			dir, err := reopened.stageSnapshot(test.task.ID)
			if err != nil {
				t.Fatal(err)
			}
			js := filepath.Join(dir, "motion.js")
			actual, err := os.ReadFile(js)
			if err != nil || string(actual) != test.want {
				t.Fatalf("snapshot: %q, %v", actual, err)
			}
			if err := os.WriteFile(js, []byte("attempt mutated this file"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := reopened.CancelTask(test.task.ID); err != nil {
			t.Fatal(err)
		}
		if err := reopened.DeleteHistory(test.task.ID, false); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(reopened.snapshotPath(test.task.ID)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("deleted task snapshot: %v", err)
		}
	}
	untouched, err := reopened.ExportSource(RenderOptions{ID: "data.counter"})
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(filepath.Join(untouched, "motion.js"))
	if err != nil {
		t.Fatal(err)
	}
	embedded, err := source.ReadFile("studio/motion.js")
	if err != nil || string(embedded) != string(original) {
		t.Fatal("library source changed")
	}
	for _, id := range []string{w.WorkspaceID, w.Directory, "../studio"} {
		if _, err := reopened.submitWorkspace(WorkspaceRenderInput{WorkspaceID: id}); err == nil {
			t.Fatalf("invalid workspace accepted: %q", id)
		}
	}
}
