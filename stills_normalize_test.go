package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// Chrome may deliver opaque frames as RGB and others as RGBA; the stills must
// end up in one pixel format or ffmpeg drops selected frames.
func TestWriteStillNormalizesMixedFormats(t *testing.T) {
	dir := t.TempDir()
	rgba := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	rgba.Set(1, 1, color.NRGBA{R: 10, G: 20, B: 30, A: 128})
	opaque := image.NewRGBA(image.Rect(0, 0, 4, 4))
	opaque.Set(2, 2, color.RGBA{R: 40, G: 50, B: 60, A: 255})
	src := make(map[string]*image.Image)
	for name, img := range map[string]image.Image{"alpha": rgba, "opaque": opaque} {
		path := filepath.Join(dir, name+".png")
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		src[name] = &img
	}
	for name := range src {
		dst := filepath.Join(dir, "still-"+name+".png")
		if err := writeStill(dst, filepath.Join(dir, name+".png")); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(dst)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := decoded.(*image.NRGBA); !ok {
			t.Fatalf("%s stayed %T", name, decoded)
		}
	}
}
