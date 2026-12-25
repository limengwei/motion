package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func stageBuiltin(t *testing.T, o RenderOptions) string {
	t.Helper()
	s, err := openStudio(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.db.Close() })
	dir, err := s.stageSource(&o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	data, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestDurationPolicyValidation(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	id := "data.timing"
	dir := filepath.Join(t.TempDir(), id)
	if err = os.CopyFS(dir, os.DirFS("studio/examples/data.counter")); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(dir, "motion.json")
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	raw = []byte(strings.NewReplacer("data.counter", id, "D01", "D19").Replace(string(raw)))
	if err = os.WriteFile(manifest, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RegisterPack(dir); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		o    RenderOptions
		want string
	}{
		{"bad policy", RenderOptions{ID: "data.counter", RenderDefaults: RenderDefaults{DurationPolicy: "fast"}}, "durationPolicy"},
		{"segments on scale", RenderOptions{ID: "data.counter", RenderDefaults: RenderDefaults{DurationPolicy: "scale", Segments: &TimingSegments{Enter: 1, Hold: 1, Exit: 1}, Duration: 3}}, "segments"},
		{"segments sum mismatch", RenderOptions{ID: "data.counter", RenderDefaults: RenderDefaults{Duration: 3, Segments: &TimingSegments{Enter: 1, Hold: 1, Exit: 2}}}, "三段之和"},
		{"negative segment", RenderOptions{ID: "data.counter", RenderDefaults: RenderDefaults{Duration: 3, Segments: &TimingSegments{Enter: -1, Hold: 3, Exit: 1}}}, "非负"},
		{"policy on pack", RenderOptions{ID: id, RenderDefaults: RenderDefaults{DurationPolicy: "hold"}}, "素材包"},
		{"segments on pack", RenderOptions{ID: id, RenderDefaults: RenderDefaults{Segments: &TimingSegments{Enter: 1, Hold: 1, Exit: 1}}}, "素材包"},
	}
	for _, tc := range cases {
		if _, err := s.resolve(&tc.o); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: %v", tc.name, err)
		}
	}
	hold := RenderOptions{ID: "transition.shutters", RenderDefaults: RenderDefaults{Duration: 4.5, DurationPolicy: "hold"}}
	if _, err := s.resolve(&hold); err != nil {
		t.Fatal(err)
	}
	// 未传总时长时按模板默认时长校验三段之和。
	segments := RenderOptions{ID: "transition.shutters", RenderDefaults: RenderDefaults{Segments: &TimingSegments{Enter: 0.5, Hold: 0.5, Exit: 0.5}}}
	if _, err := s.resolve(&segments); err != nil {
		t.Fatalf("default duration segments: %v", err)
	}
}

func TestBuiltinTimingScript(t *testing.T) {
	page := stageBuiltin(t, RenderOptions{ID: "data.counter", RenderDefaults: RenderDefaults{Duration: 6, DurationPolicy: "fixed"}})
	if !strings.Contains(page, `"policy":"fixed"`) || !strings.Contains(page, `"native":3`) || !strings.Contains(page, `"duration":6`) || !strings.Contains(page, "getChildren(false,true,true)") {
		t.Fatal("fixed timing config missing")
	}
	if strings.Contains(page, `"phases"`) {
		t.Fatal("fixed policy must not carry phases")
	}

	hold := stageBuiltin(t, RenderOptions{ID: "transition.shutters", RenderDefaults: RenderDefaults{Duration: 4.5, DurationPolicy: "hold"}})
	if !strings.Contains(hold, `"policy":"hold"`) || !strings.Contains(hold, `"phases":[0.43,0.14,0.43]`) || !strings.Contains(hold, `"native":1.5`) {
		t.Fatal("hold timing config missing")
	}

	segments := &TimingSegments{Enter: 0.5, Hold: 3, Exit: 1}
	explicit := stageBuiltin(t, RenderOptions{ID: "transition.shutters", RenderDefaults: RenderDefaults{Duration: 4.5, Segments: segments}})
	if !strings.Contains(explicit, `"policy":"hold"`) || !strings.Contains(explicit, `"segments":{"enter":0.5,"hold":3,"exit":1}`) {
		t.Fatal("segment timing config missing")
	}

	loop := stageBuiltin(t, RenderOptions{ID: "data.counter", RenderDefaults: RenderDefaults{Duration: 9, DurationPolicy: "loop"}})
	if !strings.Contains(loop, `"policy":"loop"`) {
		t.Fatal("loop timing config missing")
	}

	plain := stageBuiltin(t, RenderOptions{ID: "data.counter"})
	if strings.Contains(plain, "__MOTION_TIMING__") {
		t.Fatal("default render must not inject timing")
	}
}

func TestDurationPolicyReachesWorkspaceAndBlocksPack(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	mockRenderEnvironment(t)
	job, err := s.Submit(RenderOptions{ID: "transition.shutters", RenderDefaults: RenderDefaults{Duration: 4.5, DurationPolicy: "hold", Format: "mp4"}})
	if err != nil {
		t.Fatal(err)
	}
	// 非默认策略下转场不再附带切点，避免误导。
	if job.Cut != nil {
		t.Fatalf("cut on hold policy: %+v", job.Cut)
	}
	claimed, _, err := s.claim(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(claimed.raw, `"durationPolicy":"hold"`) {
		t.Fatalf("policy not stored: %s", claimed.raw)
	}

	// 批次公共参数继承策略。
	defaults := RenderDefaults{DurationPolicy: "loop", Duration: 9}
	merged := inherit(RenderOptions{ID: "data.counter"}, defaults)
	if merged.DurationPolicy != "loop" {
		t.Fatalf("policy inheritance: %+v", merged)
	}
}
