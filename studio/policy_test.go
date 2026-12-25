package motionpack

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stagedPolicyPack 复制参考包并注入 durationPolicy 声明，返回包目录。
func stagedPolicyPack(t *testing.T, policy map[string]any) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "data.timing")
	if err := os.CopyFS(dir, os.DirFS("examples/data.counter")); err != nil {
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
	doc["id"] = "data.timing"
	doc["catalogId"] = "D19"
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
	return dir
}

func TestDurationPolicySpecValidation(t *testing.T) {
	cases := []struct {
		name    string
		policy  map[string]any
		wantErr string
	}{
		{"full", map[string]any{"default": "hold", "allowed": []string{"scale", "fixed", "loop", "hold"}, "range": []float64{1, 30}, "phases": []float64{0.2, 0.6, 0.2}}, ""},
		{"default optional", map[string]any{"allowed": []string{"scale", "fixed"}}, ""},
		{"no declaration", nil, ""},
		{"empty allowed", map[string]any{"allowed": []any{}}, "allowed"},
		{"unknown policy", map[string]any{"allowed": []string{"scale", "fast"}}, "fast"},
		{"default outside allowed", map[string]any{"default": "hold", "allowed": []string{"scale"}}, "default"},
		{"hold without phases", map[string]any{"default": "hold", "allowed": []string{"hold"}}, "phases"},
		{"phases sum", map[string]any{"default": "hold", "allowed": []string{"scale", "hold"}, "phases": []float64{0.2, 0.5, 0.2}}, "之和"},
		{"phases bound", map[string]any{"default": "hold", "allowed": []string{"scale", "hold"}, "phases": []float64{1.2, -0.2, 0.0}}, "maximum"},
		{"range order", map[string]any{"allowed": []string{"scale"}, "range": []float64{5, 2}}, "range"},
	}
	for _, tc := range cases {
		dir := stagedPolicyPack(t, tc.policy)
		m, err := Load(dir)
		if tc.wantErr == "" {
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			if tc.policy != nil {
				if want, _ := tc.policy["default"].(string); m.DurationPolicy.Default != want {
					t.Fatalf("%s: default %q, want %q", tc.name, m.DurationPolicy.Default, want)
				}
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Fatalf("%s: want %q, got %v", tc.name, tc.wantErr, err)
		}
	}
}

func TestDurationPolicyRangeBoundsRenderDuration(t *testing.T) {
	dir := stagedPolicyPack(t, map[string]any{"allowed": []string{"scale", "hold"}, "range": []float64{1, 30}, "phases": []float64{0.2, 0.6, 0.2}})
	m, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = HTML(dir, m, "landscape", "1080p", "", nil, 30); err != nil {
		t.Fatalf("max duration rejected: %v", err)
	}
	_, err = HTML(dir, m, "landscape", "1080p", "", nil, 0.5)
	if err == nil || !strings.Contains(err.Error(), "[1,30]") {
		t.Fatalf("below range: %v", err)
	}
	_, err = HTML(dir, m, "landscape", "1080p", "", nil, 31)
	if err == nil || !strings.Contains(err.Error(), "[1,30]") {
		t.Fatalf("above range: %v", err)
	}
}
