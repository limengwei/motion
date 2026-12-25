package main

import (
	"context"
	"strings"
	"testing"
)

func TestParseDoctorReport(t *testing.T) {
	sample := `{"ok":true,"renderReady":false,"checks":[
		{"name":"Node.js","ok":true,"detail":"v22.22.0 (win32 x64)"},
		{"name":"FFmpeg","ok":true,"detail":"ffmpeg 9.1 at path"},
		{"name":"Chrome","ok":false,"detail":"Not downloaded yet"}
	]}`
	ready, details, err := parseDoctor([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if ready {
		t.Fatal("renderReady should be false")
	}
	if details["Node.js"] != "v22.22.0 (win32 x64)" || details["FFmpeg"] != "ffmpeg 9.1 at path" || details["Chrome"] != "Not downloaded yet" {
		t.Fatalf("details: %+v", details)
	}
	if _, _, err = parseDoctor([]byte(`not json`)); err == nil {
		t.Fatal("accepted invalid json")
	}
}

func TestProbeRenderSubmitsWithProbeOrigin(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.db.Close() })
	mockRenderEnvironment(t)
	task, err := s.ProbeRender()
	if err != nil {
		t.Fatal(err)
	}
	if task.State != "queued" {
		t.Fatalf("probe state: %s", task.State)
	}
	var origin string
	if err = s.db.QueryRow("SELECT origin FROM task_history WHERE task_id=?", task.ID).Scan(&origin); err != nil {
		t.Fatal(err)
	}
	if origin != "probe" {
		t.Fatalf("origin: %q", origin)
	}
}

func TestEnvironmentFallsBackWithoutDoctor(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.db.Close() })
	mockRenderEnvironment(t)
	env := s.Environment()
	for _, key := range []string{"node", "ffmpeg", "ffprobe"} {
		if !strings.Contains(env[key], "node") && !strings.Contains(env[key], "ffmpeg") && !strings.Contains(env[key], "ffprobe") {
			// mock PATH 里的 stub 路径至少要被探测到
			if env[key] == "" {
				t.Fatalf("%s not detected", key)
			}
		}
	}
	if _, ok := env["Doctor"]; ok {
		t.Fatal("doctor should be absent with a broken CLI stub")
	}
}
