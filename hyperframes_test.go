package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHyperFramesDiscovery(t *testing.T) {
	for _, key := range []string{"PATH", "MOTION_HYPERFRAMES_CLI", "NPM_CONFIG_PREFIX", "APPDATA"} {
		t.Setenv(key, "")
	}
	root := t.TempDir()
	create := func(name string) string {
		t.Helper()
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte{}, 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	create("studio/templates.json")
	local := create(".verify/node_modules/hyperframes/bin/hyperframes.mjs")
	bin := filepath.Join(root, "bin")
	if got := findHyperFrames(bin); got != local {
		t.Fatalf("desktop launch found %q, want %q", got, local)
	}
	for _, prefix := range []string{"global", "work/node_modules/.bin"} {
		shim := create(prefix + "/hyperframes.cmd")
		entry := filepath.Join(prefix, "node_modules/hyperframes/bin/hyperframes.mjs")
		if filepath.Base(prefix) == ".bin" {
			entry = "work/node_modules/hyperframes/bin/hyperframes.mjs"
		}
		want := create(entry)
		t.Setenv("MOTION_HYPERFRAMES_CLI", shim)
		if got := findHyperFrames(bin); got != want {
			t.Fatalf("shim %q resolved to %q, want %q", shim, got, want)
		}
	}
	t.Setenv("MOTION_HYPERFRAMES_CLI", filepath.Join(root, "missing.mjs"))
	if got := findHyperFrames(bin); got != local {
		t.Fatalf("stale override hid valid installation: %q", got)
	}
}
