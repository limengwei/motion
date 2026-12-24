package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// cli resolves the actual program used by both diagnostics and the render worker.
func cli() string {
	exe, _ := os.Executable()
	return findHyperFrames(filepath.Dir(exe))
}

func findHyperFrames(appDir string) string {
	const entry = "hyperframes/bin/hyperframes.mjs"
	candidates := []string{}
	if p := strings.Trim(strings.TrimSpace(os.Getenv("MOTION_HYPERFRAMES_CLI")), `"`); p != "" {
		candidates = append(candidates, p)
	}
	if p, err := exec.LookPath("hyperframes"); err == nil {
		candidates = append(candidates, p)
	}
	prefixes := []string{appDir, os.Getenv("NPM_CONFIG_PREFIX")}
	if appData := os.Getenv("APPDATA"); appData != "" {
		prefixes = append(prefixes, filepath.Join(appData, "npm"))
	}
	if node, err := exec.LookPath("node"); err == nil {
		prefixes = append(prefixes, filepath.Dir(node))
	}
	if strings.EqualFold(filepath.Base(appDir), "bin") {
		root := filepath.Dir(appDir)
		if _, err := os.Stat(filepath.Join(root, "studio", "templates.json")); err == nil {
			prefixes = append(prefixes, root, filepath.Join(root, ".verify"))
		}
	}
	for _, p := range prefixes {
		if p != "" {
			candidates = append(candidates, filepath.Join(p, "node_modules", entry))
		}
	}
	for _, p := range candidates {
		if !filepath.IsAbs(p) {
			continue
		}
		if strings.EqualFold(filepath.Ext(p), ".cmd") {
			dir := filepath.Dir(p)
			p = filepath.Join(dir, "node_modules", entry)
			if strings.EqualFold(filepath.Base(dir), ".bin") {
				p = filepath.Join(filepath.Dir(dir), entry)
			}
		}
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
			return filepath.Clean(p)
		}
	}
	return ""
}
