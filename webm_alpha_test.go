package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func writePNG(t *testing.T, path string, transparent bool) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	alpha := uint8(255)
	if transparent {
		alpha = 0
	}
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.NRGBA{R: 40, G: 50, B: 60, A: alpha})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestPngAlphaAllOpaque(t *testing.T) {
	dir := t.TempDir()
	opaque := filepath.Join(dir, "opaque.png")
	writePNG(t, opaque, false)
	if !pngAlphaAllOpaque(opaque) {
		t.Fatal("opaque image reported translucent")
	}
	translucent := filepath.Join(dir, "translucent.png")
	writePNG(t, translucent, true)
	if pngAlphaAllOpaque(translucent) {
		t.Fatal("transparent image reported opaque")
	}
	missing := filepath.Join(dir, "gone.png")
	if pngAlphaAllOpaque(missing) {
		t.Fatal("missing image reported opaque")
	}
}

func TestWarnFlattenedWebmSkipsNonWebm(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	mockRenderEnvironment(t)
	// 透明模板以 mp4 渲染：不透明的 mp4 属预期，不应触发 webm 警示。
	task, err := s.Submit(RenderOptions{ID: "data.counter", RenderDefaults: RenderDefaults{Format: "mp4", FPS: 30}})
	if err != nil {
		t.Fatal(err)
	}
	job, _, err := s.claim(ctx)
	if err != nil || job.id != task.ID {
		t.Fatalf("claim: %+v, %v", job, err)
	}
	var input queuedRender
	if err := json.Unmarshal([]byte(job.raw), &input); err != nil {
		t.Fatal(err)
	}
	if !input.Transparent {
		t.Fatal("transparent flag not stored")
	}
	staged := filepath.Join(s.root, "render.tmp")
	if err := os.WriteFile(staged, []byte("opaque video"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(s.outputPath(job.id, input.RenderOptions)), 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.finish(ctx, job, input.RenderOptions, staged, nil); err != nil {
		t.Fatal(err)
	}
	done, err := s.Status(job.id)
	if err != nil || done.State != "completed" || done.Detail != "" {
		t.Fatalf("mp4 render should carry no warning: %+v, %v", done, err)
	}
}
