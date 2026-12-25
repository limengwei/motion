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

// Chrome may deliver opaque frames as RGB and others as RGBA; Go's PNG encoder
// would write opaque pixels back without alpha. The raw stream must carry one
// fixed rgba format so ffmpeg frame selection stays stable.
func TestWriteStillsRawUsesOneFormat(t *testing.T) {
	dir := t.TempDir()
	rgba := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	rgba.Set(1, 1, color.NRGBA{R: 10, G: 20, B: 30, A: 128})
	opaque := image.NewRGBA(image.Rect(0, 0, 4, 2))
	opaque.Set(2, 1, color.RGBA{R: 40, G: 50, B: 60, A: 255})
	files := make([]string, 0, 2)
	for _, item := range []struct {
		name string
		img  image.Image
	}{{"alpha", rgba}, {"opaque", opaque}} {
		var buf bytes.Buffer
		if err := png.Encode(&buf, item.img); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, item.name+".png")
		if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		files = append(files, path)
	}
	raw, size, err := writeStillsRaw(dir, files)
	if err != nil {
		t.Fatal(err)
	}
	if size != "4x2" {
		t.Fatal(size)
	}
	data, err := os.ReadFile(raw)
	if err != nil {
		t.Fatal(err)
	}
	const frameBytes = 4 * 2 * 4
	if len(data) != frameBytes*6 {
		t.Fatalf("raw size %d", len(data))
	}
	// With two sources, frames 0-2 repeat the first file; its semi-transparent pixel survives.
	if alpha := data[(1*4+1)*4+3]; alpha != 128 {
		t.Fatalf("alpha %d", alpha)
	}
	// Frames 3-5 come from the opaque RGB image; alpha must be filled in.
	if opaqueAlpha := data[frameBytes*3+(1*4+2)*4+3]; opaqueAlpha != 255 {
		t.Fatalf("opaque alpha %d", opaqueAlpha)
	}
}
