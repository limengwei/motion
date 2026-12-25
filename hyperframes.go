package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// cli resolves the actual program used by both diagnostics and the render worker.
func cli() string {
	exe, _ := os.Executable()
	return findHyperFrames(filepath.Dir(exe))
}

// doctorReport 在 HyperFrames CLI 可用时执行 doctor --json，返回渲染就绪态与各项检测详情。
func doctorReport() (bool, map[string]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := hyperframesCommand(ctx, "doctor", "--json")
	cmd.Env = append(os.Environ(), "HYPERFRAMES_NO_TELEMETRY=1")
	raw, err := cmd.Output()
	if err != nil {
		return false, nil, err
	}
	return parseDoctor(raw)
}

func parseDoctor(raw []byte) (bool, map[string]string, error) {
	var report struct {
		RenderReady bool `json:"renderReady"`
		Checks      []struct {
			Name   string `json:"name"`
			Detail string `json:"detail"`
		} `json:"checks"`
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		return false, nil, err
	}
	details := map[string]string{}
	for _, c := range report.Checks {
		details[c.Name] = c.Detail
	}
	return report.RenderReady, details, nil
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
