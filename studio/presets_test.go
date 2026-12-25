package motionpack

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPackagePresets(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data.counter")
	if err := os.CopyFS(dir, os.DirFS("examples/data.counter")); err != nil {
		t.Fatal(err)
	}
	m, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	styles, err := m.Presets(dir)
	if err != nil || styles["warm"]["color"] != "#ff9360" {
		t.Fatalf("presets %+v, %v", styles, err)
	}
	for _, test := range []struct {
		preset string
		params map[string]any
		color  string
	}{
		{"", nil, "#68f1d0"}, {"warm", nil, "#ff9360"}, {"warm", map[string]any{"color": "#112233", "text": "edited"}, "#112233"},
	} {
		result, err := m.Values(dir, test.preset, test.params)
		if err != nil || result["color"] != test.color {
			t.Fatalf("merged values %+v, %v", result, err)
		}
	}
	if _, err = m.Values(dir, "../warm", nil); err == nil {
		t.Fatal("accepted unknown preset")
	}
	for _, bad := range []string{`null`, `{"text":"changed content"}`, `{"color":"red"}`, `{"unknown":true}`} {
		if err := os.WriteFile(filepath.Join(dir, "presets", "invalid.json"), []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := m.Presets(dir); err == nil {
			t.Fatalf("accepted invalid preset %s", bad)
		}
		if _, err := m.Values(dir, "", nil); err != nil {
			t.Fatalf("existing default render blocked by unused preset: %v", err)
		}
	}
}
