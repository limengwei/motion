package main

import (
	"encoding/json"
	"io"
	"io/fs"
	pack "motion/studio"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Serve authored HTML on loopback, separated from the Wails application origin.
func (s *Studio) previewPack(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/preview/"), "/", 4)
	if len(parts) != 4 || (parts[2] != "portrait" && parts[2] != "landscape") {
		http.NotFound(w, r)
		return
	}
	if parts[1] == "builtin" {
		s.serveBuiltinPreview(w, r, parts[0], parts[2], parts[3])
		return
	}
	p, ok := s.installed(parts[0])
	if !ok {
		http.NotFound(w, r)
		return
	}
	rev := p.state.Active
	if requested := parts[1]; requested != "" && requested != rev {
		if requested != p.state.Pending {
			http.NotFound(w, r)
			return
		}
		rev = requested
	}
	dir := p.dir
	if p.source != packSourceScanned {
		dir = s.versionDir(p.manifest.ID, rev)
	}
	if rev != p.state.Active {
		m, err := pack.Load(dir)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		p.manifest = m
	}
	name := parts[3]
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox allow-scripts; default-src 'none'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; base-uri 'none'; form-action 'none'")
	switch name {
	case "index.html":
		var params map[string]any
		if raw := r.URL.Query().Get("params"); raw != "" {
			if err := json.Unmarshal([]byte(raw), &params); err != nil {
				http.Error(w, "参数 JSON 无效", 400)
				return
			}
		}
		t := asTemplate(p.manifest, rev)
		o, err := previewTiming(r, t)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		html, err := pack.HTML(dir, p.manifest, parts[2], "1080p", r.URL.Query().Get("preset"), params, o.Duration)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, timedPreview(html, t, o))
	case "gsap.min.js":
		data, err := gsapAsset()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "application/javascript")
		w.Write(data)
	default:
		if !fs.ValidPath(name) || strings.ContainsAny(name, `\:`) || (name != "motion.js" && !strings.HasPrefix(name, "assets/")) {
			http.NotFound(w, r)
			return
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer root.Close()
		f, err := root.Open(filepath.FromSlash(name))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", "*")
		http.ServeContent(w, r, info.Name(), info.ModTime(), f)
	}
}
