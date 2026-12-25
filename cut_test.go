package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComputeTaskCut(t *testing.T) {
	cases := []struct {
		name     string
		cut      CutSpec
		duration float64
		fps      int
		want     TaskCut
	}{
		{"covered range", CutSpec{At: 0.5, From: 0.43, To: 0.57}, 2, 30, TaskCut{AtFrame: 30, AtSecond: 1, FromFrame: 26, ToFrame: 34, Covered: true}},
		{"rounding keeps cut inside range", CutSpec{At: 0.4312, From: 0.431, To: 0.9}, 2.1, 30, TaskCut{AtFrame: 28, AtSecond: 28.0 / 30, FromFrame: 28, ToFrame: 56, Covered: true}},
		{"single covered frame", CutSpec{At: 0.5, From: 0.5, To: 0.5}, 1, 30, TaskCut{AtFrame: 15, AtSecond: 0.5, FromFrame: 15, ToFrame: 15, Covered: true}},
		{"no fully covered frame", CutSpec{At: 0.52, From: 0.51, To: 0.53}, 1, 10, TaskCut{AtFrame: 5, AtSecond: 0.5, FromFrame: 6, ToFrame: 5, Covered: false}},
	}
	for _, tc := range cases {
		if got := computeTaskCut(tc.cut, tc.duration, tc.fps); got != tc.want {
			t.Fatalf("%s: got %+v want %+v", tc.name, got, tc.want)
		}
	}
}

func TestRenderCarriesTransitionCut(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	mockRenderEnvironment(t)
	want := TaskCut{AtFrame: 30, AtSecond: 1, FromFrame: 26, ToFrame: 34, Covered: true}
	task, err := s.Submit(RenderOptions{ID: "transition.shutters", RenderDefaults: RenderDefaults{Duration: 2, FPS: 30, Format: "mp4"}})
	if err != nil {
		t.Fatal(err)
	}
	if task.Cut == nil || *task.Cut != want {
		t.Fatalf("submit cut %+v", task.Cut)
	}
	got, err := s.Status(task.ID)
	if err != nil || got.Cut == nil || *got.Cut != want {
		t.Fatalf("status cut %+v, %v", got.Cut, err)
	}
	// Edited workspace sources may drift from the declared cut; they stay unannotated.
	w, err := s.createWorkspace(RenderOptions{ID: "transition.shutters"})
	if err != nil {
		t.Fatal(err)
	}
	submitted, err := s.submitWorkspace(WorkspaceRenderInput{WorkspaceID: w.WorkspaceID})
	if err != nil {
		t.Fatal(err)
	}
	if submitted.Cut != nil {
		t.Fatalf("workspace cut %+v", submitted.Cut)
	}
	if queried, err := s.Status(submitted.ID); err != nil || queried.Cut != nil {
		t.Fatalf("workspace status cut %+v, %v", queried.Cut, err)
	}
}

func TestPackCutPropagatesToTask(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	id := "transition.cut-sample"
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
		"D01", "TR18",
		"\"数据\"", "\"转场\"",
		`"loop": false,`, `"loop": false,`+"\n  "+`"cut": {"at": 0.5, "from": 0.4, "to": 0.6},`,
	).Replace(string(raw)))
	if err = os.WriteFile(manifest, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RegisterPack(dir); err != nil {
		t.Fatal(err)
	}
	mockRenderEnvironment(t)
	task, err := s.Submit(RenderOptions{ID: id, RenderDefaults: RenderDefaults{Duration: 1, FPS: 24, Format: "mp4"}})
	if err != nil {
		t.Fatal(err)
	}
	want := TaskCut{AtFrame: 12, AtSecond: 0.5, FromFrame: 10, ToFrame: 14, Covered: true}
	if task.Cut == nil || *task.Cut != want {
		t.Fatalf("pack cut %+v", task.Cut)
	}
}
