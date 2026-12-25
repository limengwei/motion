package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// registerPolicyPack 注册一个带 durationPolicy 声明的 v1 包，返回模板 ID。
func registerPolicyPack(t *testing.T, s *Studio, id, catalogID string, policy map[string]any) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), id)
	if err := os.CopyFS(dir, os.DirFS("studio/examples/data.counter")); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "motion.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err = json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	doc["id"] = id
	doc["catalogId"] = catalogID
	if policy != nil {
		doc["durationPolicy"] = policy
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "motion.json"), out, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RegisterPack(dir); err != nil {
		t.Fatal(err)
	}
	return id
}

func stagePack(t *testing.T, s *Studio, o RenderOptions) string {
	t.Helper()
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

func TestPackDurationPolicyValidation(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	declared := registerPolicyPack(t, s, "data.timing", "D19", map[string]any{
		"default": "scale", "allowed": []string{"scale", "fixed", "hold"},
		"range":   []float64{1, 30}, "phases": []float64{0.2, 0.6, 0.2},
	})
	undeclared := registerPolicyPack(t, s, "data.plain", "D20", nil)

	cases := []struct {
		name    string
		o       RenderOptions
		wantErr string
	}{
		{"declared fixed", RenderOptions{ID: declared, RenderDefaults: RenderDefaults{Duration: 6, DurationPolicy: "fixed"}}, ""},
		{"declared hold", RenderOptions{ID: declared, RenderDefaults: RenderDefaults{Duration: 6, DurationPolicy: "hold"}}, ""},
		{"below range", RenderOptions{ID: declared, RenderDefaults: RenderDefaults{Duration: 0.5, DurationPolicy: "fixed"}}, "[1,30]"},
		{"above range", RenderOptions{ID: declared, RenderDefaults: RenderDefaults{Duration: 31, DurationPolicy: "hold"}}, "[1,30]"},
		{"policy outside allowed", RenderOptions{ID: declared, RenderDefaults: RenderDefaults{Duration: 6, DurationPolicy: "loop"}}, "之一"},
		{"default from declaration", RenderOptions{ID: declared, RenderDefaults: RenderDefaults{Duration: 6, Segments: &TimingSegments{Enter: 1, Hold: 4, Exit: 1}}}, "segments"},
		{"segments sum", RenderOptions{ID: declared, RenderDefaults: RenderDefaults{Duration: 6, DurationPolicy: "hold", Segments: &TimingSegments{Enter: 1, Hold: 4, Exit: 2}}}, "三段之和"},
		{"undeclared pack", RenderOptions{ID: undeclared, RenderDefaults: RenderDefaults{Duration: 6, DurationPolicy: "fixed"}}, "素材包"},
	}
	for _, tc := range cases {
		_, err := s.resolve(&tc.o)
		if tc.wantErr == "" {
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Fatalf("%s: want %q, got %v", tc.name, tc.wantErr, err)
		}
	}
}

func TestPackDurationPolicyStagesTimingScript(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	id := registerPolicyPack(t, s, "data.timing", "D19", map[string]any{
		"default": "scale", "allowed": []string{"scale", "fixed", "hold"},
		"range":   []float64{1, 30}, "phases": []float64{0.2, 0.6, 0.2},
	})

	fixed := stagePack(t, s, RenderOptions{ID: id, RenderDefaults: RenderDefaults{Duration: 6, DurationPolicy: "fixed"}})
	if !strings.Contains(fixed, `"policy":"fixed"`) || !strings.Contains(fixed, `"native":3`) || !strings.Contains(fixed, `"duration":6`) {
		t.Fatal("fixed timing config missing on pack page")
	}
	if strings.Contains(fixed, `"phases"`) {
		t.Fatal("fixed policy must not carry phases on pack page")
	}

	hold := stagePack(t, s, RenderOptions{ID: id, RenderDefaults: RenderDefaults{Duration: 6, DurationPolicy: "hold"}})
	if !strings.Contains(hold, `"policy":"hold"`) || !strings.Contains(hold, `"phases":[0.2,0.6,0.2]`) {
		t.Fatal("hold timing config missing on pack page")
	}

	scale := stagePack(t, s, RenderOptions{ID: id, RenderDefaults: RenderDefaults{Duration: 6}})
	if strings.Contains(scale, "__MOTION_TIMING__") {
		t.Fatal("default render must not inject timing on pack page")
	}
}

func TestPackDurationPolicyExposedToClients(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	id := registerPolicyPack(t, s, "data.timing", "D19", map[string]any{
		"allowed": []string{"scale", "hold"}, "range": []float64{1, 30}, "phases": []float64{0.2, 0.6, 0.2},
	})
	found := s.Search("data.timing")
	if len(found) != 1 {
		t.Fatalf("search found %d", len(found))
	}
	tt := found[0]
	if tt.DurationPolicy == nil || len(tt.DurationPolicy.Allowed) != 2 || tt.DurationPolicy.Default != "" {
		t.Fatalf("policy not exposed: %+v", tt.DurationPolicy)
	}
	if tt.DurationPolicy.Range == nil || (*tt.DurationPolicy.Range)[1] != 30 {
		t.Fatalf("range not exposed: %+v", tt.DurationPolicy.Range)
	}
	// 页面参数不携带编排元数据。
	page := stagePack(t, s, RenderOptions{ID: id, RenderDefaults: RenderDefaults{Duration: 6}})
	if strings.Contains(page, `"durationPolicy"`) || strings.Contains(page, `"phases"`) {
		t.Fatal("orchestration metadata leaked into page params")
	}
}
