package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
)

// 预览页注入的控制器：宿主通过 postMessage 发送 pause/play/replay 控制时间线。
const previewControlScript = `<script>addEventListener('message',function(e){var t=window.__timelines&&window.__timelines.motion;if(!t)return;if(e.data==='pause')t.pause();else if(e.data==='play')t.play();else if(e.data==='replay')t.restart();});</script>`

func injectPreviewControls(html string) string {
	lower := strings.ToLower(html)
	if i := strings.Index(lower, "</head>"); i >= 0 {
		return html[:i] + previewControlScript + html[i:]
	}
	return previewControlScript + html
}

// 内置样例的预览页与 v1 素材包一样由本机服务输出，两者共享暂停与重播控制。
func (s *Studio) serveBuiltinPreview(w http.ResponseWriter, r *http.Request, id, orientation, name string) {
	var template *Template
	for i := range s.items {
		if s.items[i].ID == id {
			template = &s.items[i]
			break
		}
	}
	if template == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox allow-scripts; default-src 'none'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; base-uri 'none'; form-action 'none'")
	switch name {
	case "index.html":
		// phases 与 durationPolicy 是编排元数据，不属于渲染参数，注入页面时剔除。
		stripped := *template
		stripped.Phases = nil
		stripped.DurationPolicy = nil
		params, err := json.Marshal(&stripped)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		raw, err := source.ReadFile("studio/frame.html")
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		width, height := 1920, 1080
		if orientation == "portrait" {
			width, height = height, width
		}
		html := strings.NewReplacer("__W__", fmt.Sprint(width), "__H__", fmt.Sprint(height), "__D__", fmt.Sprint(template.Duration), "__PARAMS__", string(params)).Replace(string(raw))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, injectPreviewControls(html))
	case "motion.js":
		data, err := source.ReadFile("studio/motion.js")
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writePreviewBytes(w, "application/javascript", data)
	case "gsap.min.js":
		data, err := gsapAsset()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writePreviewBytes(w, "application/javascript", data)
	default:
		if !strings.HasPrefix(name, "fonts/") || len(name) <= len("fonts/") {
			http.NotFound(w, r)
			return
		}
		rel := name[len("fonts/"):]
		if !fs.ValidPath(rel) || strings.ContainsAny(rel, `\:`) {
			http.NotFound(w, r)
			return
		}
		root, err := fs.Sub(assets, "frontend/dist/motion/fonts")
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		f, err := root.Open(rel)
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
		contentType := "application/octet-stream"
		switch {
		case strings.HasSuffix(rel, ".css"):
			contentType = "text/css"
		case strings.HasSuffix(rel, ".woff2"):
			contentType = "font/woff2"
		}
		// 沙箱预览 iframe 是不透明来源，字体等跨源资源需要 CORS。
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Content-Type", contentType)
		io.Copy(w, f)
	}
}

func writePreviewBytes(w http.ResponseWriter, contentType string, data []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Write(data)
}
