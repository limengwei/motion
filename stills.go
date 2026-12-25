package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/image/webp"
)

type StillPaths struct {
	Cover string `json:"cover,omitempty"`
	Sheet string `json:"sheet,omitempty"`
}

type PreviewInput struct {
	ID          string         `json:"id"`
	Kind        string         `json:"kind,omitempty"`
	Orientation string         `json:"orientation,omitempty"`
	Preset      string         `json:"preset,omitempty"`
	Params      map[string]any `json:"params,omitempty"`
	Text        *string        `json:"text,omitempty"`
	Subtitle    *string        `json:"subtitle,omitempty"`
	Color       string         `json:"color,omitempty"`
	Value       *float64       `json:"value,omitempty"`
}

func (p PreviewInput) options() RenderOptions {
	return RenderOptions{ID: p.ID, RenderDefaults: RenderDefaults{Orientation: p.Orientation, Preset: &p.Preset, Params: p.Params, Text: p.Text, Subtitle: p.Subtitle, Color: p.Color, Value: p.Value}}
}

// Preview variants are keyed by the preset and merged parameter values.
func previewVariant(preset string, values map[string]any) (string, error) {
	if len(values) == 0 && preset == "" {
		return "default", nil
	}
	data, err := json.Marshal(struct {
		Preset string
		Values map[string]any
	}{preset, values})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

func builtinPreviewRevision() string {
	sum := sha256.New()
	for _, name := range []string{"studio/frame.html", "studio/motion.js", "studio/templates.json"} {
		data, _ := source.ReadFile(name)
		sum.Write(data)
	}
	// Font files and the bundled timeline implementation affect rendered pixels.
	fs.WalkDir(assets, "frontend/dist/motion", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if strings.Contains(path, "/fonts/") || strings.HasSuffix(path, "/data.counter/landscape/gsap.min.js") {
			f, err := assets.Open(path)
			if err != nil {
				return err
			}
			defer f.Close()
			fmt.Fprintln(sum, path)
			_, err = io.Copy(sum, f)
			return err
		}
		return nil
	})
	return fmt.Sprintf("%x", sum.Sum(nil))
}

func (s *Studio) stillCache(id, revision, orientation, variant string) string {
	if revision == "" {
		revision = s.builtinRevision
	}
	return filepath.Join(s.root, "cache", "stills-v1", id, revision, orientation, variant)
}

const maxStillBytes = 12 << 20

func existingStill(dir, kind string) string {
	if dir == "" {
		return ""
	}
	path := filepath.Join(dir, kind+".webp")
	info, err := os.Stat(path)
	if err == nil && info.Mode().IsRegular() && info.Size() > 0 && info.Size() <= maxStillBytes {
		return path
	}
	return ""
}

func (s *Studio) stillPaths(id, revision, orientation, variant string) StillPaths {
	cache := s.stillCache(id, revision, orientation, variant)
	var paths StillPaths
	if revision != "" && variant == "default" {
		suppliedDir, err := s.packDirFor(id, revision)
		if err == nil {
			supplied := filepath.Join(suppliedDir, "preview", orientation)
			paths.Cover = existingStill(supplied, "cover")
			paths.Sheet = existingStill(supplied, "sheet")
		}
	}
	if paths.Cover == "" {
		paths.Cover = existingStill(cache, "cover")
	}
	if paths.Sheet == "" {
		paths.Sheet = existingStill(cache, "sheet")
	}
	return paths
}

func (s *Studio) defaultStills(t Template) map[string]StillPaths {
	var available map[string]StillPaths
	for _, orientation := range []string{"landscape", "portrait"} {
		p := s.stillPaths(t.ID, t.Revision, orientation, "default")
		if p.Cover != "" || p.Sheet != "" {
			if available == nil {
				available = map[string]StillPaths{}
			}
			available[orientation] = p
		}
	}
	return available
}

func (p StillPaths) ready(kind string) bool {
	switch kind {
	case "cover":
		return p.Cover != ""
	case "sheet":
		return p.Sheet != ""
	}
	return p.Cover != "" && p.Sheet != ""
}

func (s *Studio) ensureStills(ctx context.Context, input PreviewInput, kind string) (StillPaths, error) {
	o := input.options()
	_, err := s.resolve(&o)
	if err != nil {
		return StillPaths{}, err
	}
	variant, err := previewVariant(input.Preset, packValues(o))
	if err != nil {
		return StillPaths{}, err
	}
	paths := s.stillPaths(o.ID, o.revision, o.Orientation, variant)
	if paths.ready(kind) {
		return paths, nil
	}
	select {
	case s.stillSlot <- struct{}{}:
		defer func() { <-s.stillSlot }()
	case <-ctx.Done():
		return paths, ctx.Err()
	}
	paths = s.stillPaths(o.ID, o.revision, o.Orientation, variant)
	if paths.ready(kind) {
		return paths, nil
	}
	if cli() == "" {
		return paths, errors.New("缺少 HyperFrames，无法生成静态预览")
	}
	dir, err := s.stageSource(&o)
	if err != nil {
		return paths, err
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	cache := s.stillCache(o.ID, o.revision, o.Orientation, variant)
	if err := s.captureStills(ctx, dir, cache, o, paths); err != nil {
		return paths, err
	}
	return s.stillPaths(o.ID, o.revision, o.Orientation, variant), nil
}

func (s *Studio) captureStills(ctx context.Context, dir, cache string, o RenderOptions, paths StillPaths) error {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return err
	}
	frames := filepath.Join(dir, ".stills")
	interval := fmt.Sprintf("%.9f,%.9f", o.Duration*.05, o.Duration*.95)
	cmd := hyperframesCommand(ctx, "snapshot", dir, "--frames", "6", "--range", interval, "--output", frames)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("截取关键帧：%w · %s", err, out)
	}
	files, err := filepath.Glob(filepath.Join(frames, "frame-*-at-*.png"))
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return errors.New("HyperFrames 没有输出关键帧")
	}
	// Very short compositions can have fewer distinct timestamps; repeat their nearest frame.
	// Chrome stores fully opaque frames without alpha, and Go's PNG encoder writes opaque
	// images back as RGB, so a PNG sequence can still mix pixel formats. One fixed rgba raw
	// stream keeps ffmpeg's filter graph stable and frame selection deterministic.
	raw, size, err := writeStillsRaw(frames, files)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(cache, 0700); err != nil {
		return err
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-y", "-f", "rawvideo", "-pix_fmt", "rgba", "-s", size, "-i", raw}
	coverScale, tileScale := "640:360", "320:180"
	if o.Orientation == "portrait" {
		coverScale, tileScale = "360:640", "180:320"
	}
	for _, asset := range []struct{ kind, filter, path string }{
		{"cover", "select=eq(n\\,3),scale=" + coverScale, paths.Cover},
		{"sheet", "scale=" + tileScale + ",tile=3x2", paths.Sheet},
	} {
		if asset.path != "" {
			continue
		}
		// Publish only a fully encoded file, on the same volume as the cache.
		tmp, err := os.CreateTemp(cache, "."+asset.kind+"-*.webp")
		if err != nil {
			return err
		}
		tmp.Close()
		defer os.Remove(tmp.Name())
		inputs := append(append([]string{}, args...), "-vf", asset.filter, "-frames:v", "1", "-c:v", "libwebp", "-quality", "85", tmp.Name())
		if out, err := exec.CommandContext(ctx, ffmpeg, inputs...).CombinedOutput(); err != nil {
			return fmt.Errorf("编码 %s：%w · %s", asset.kind, err, out)
		}
		if err = checkWebP(tmp.Name()); err != nil {
			return err
		}
		if err = os.Rename(tmp.Name(), filepath.Join(cache, asset.kind+".webp")); err != nil {
			return err
		}
	}
	return nil
}

func decodeStill(path string) (*image.NRGBA, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	nrgba, ok := img.(*image.NRGBA)
	if !ok {
		nrgba = image.NewNRGBA(img.Bounds())
		draw.Draw(nrgba, nrgba.Bounds(), img, image.Point{}, draw.Src)
	}
	return nrgba, nil
}

func writeStillsRaw(dir string, files []string) (string, string, error) {
	path := filepath.Join(dir, "stills.raw")
	file, err := os.Create(path)
	if err != nil {
		return "", "", err
	}
	defer file.Close()
	size := ""
	for i := range 6 {
		img, err := decodeStill(files[(i*(len(files)-1)+2)/5])
		if err != nil {
			return "", "", err
		}
		if size == "" {
			size = fmt.Sprintf("%dx%d", img.Bounds().Dx(), img.Bounds().Dy())
		}
		if _, err := file.Write(img.Pix); err != nil {
			return "", "", err
		}
	}
	return path, size, nil
}

func checkWebP(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() || st.Size() > maxStillBytes {
		return fmt.Errorf("静态预览应为 12 MiB 以内的 WebP 文件：%s", path)
	}
	config, err := webp.DecodeConfig(f)
	if err != nil || config.Width < 1 || config.Height < 1 || int64(config.Width)*int64(config.Height) > 16<<20 {
		return fmt.Errorf("无效的 WebP 尺寸或超过 16 百万像素：%s", path)
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if _, err = webp.Decode(f); err != nil {
		return fmt.Errorf("读取 WebP 预览 %s：%w", path, err)
	}
	return nil
}

func (s *Studio) prepareStills(ctx context.Context) {
	// A failed version is tried again on demand or at next launch.
	attempted := map[string]bool{}
	for {
		for _, item := range s.Search("") {
			for _, orientation := range []string{"landscape", "portrait"} {
				if ctx.Err() != nil {
					return
				}
				key := item.ID + "/" + item.Revision + "/" + orientation
				if attempted[key] || item.Previews[orientation].ready("") {
					continue
				}
				attempted[key] = true
				_, err := s.ensureStills(ctx, PreviewInput{ID: item.ID, Orientation: orientation}, "")
				if err != nil && ctx.Err() == nil {
					log.Printf("生成静态预览 %s：%v", key, err)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-s.stillWake:
		}
	}
}
