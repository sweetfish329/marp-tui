package image

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImageRendererHalfBlock(t *testing.T) {
	tmpDir := t.TempDir()
	imgPath := filepath.Join(tmpDir, "test.png")

	// Create a 20x20 test image with a red square
	img := image.NewRGBA(image.Rect(0, 0, 20, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 20; x++ {
			img.Set(x, y, color.RGBA{R: 255, G: 0, B: 0, A: 255})
		}
	}

	f, err := os.Create(imgPath)
	if err != nil {
		t.Fatalf("failed creating image file: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("failed encoding png: %v", err)
	}
	f.Close()

	r := NewImageRenderer(tmpDir, ProtocolHalfBlock)
	rendered, err := r.Render("test.png", 10, 5, "#FFFFFF")
	if err != nil {
		t.Fatalf("render error: %v", err)
	}

	if !strings.Contains(rendered, "▀") {
		t.Errorf("rendered output does not contain half-block character ▀")
	}
	if !strings.Contains(rendered, "\x1b[38;2;255;0;0m") {
		t.Errorf("rendered output does not contain 24-bit red escape code")
	}
}

func TestImageRendererCover(t *testing.T) {
	tmpDir := t.TempDir()
	imgPath := filepath.Join(tmpDir, "test.png")

	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			img.Set(x, y, color.RGBA{R: 0, G: 0, B: 255, A: 255})
		}
	}
	f, err := os.Create(imgPath)
	if err != nil {
		t.Fatalf("failed creating image file: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("failed encoding png: %v", err)
	}
	f.Close()

	r := NewImageRenderer(tmpDir, ProtocolHalfBlock)
	rendered, err := r.RenderCover("test.png", 20, 10, "#FFFFFF")
	if err != nil {
		t.Fatalf("render error: %v", err)
	}
	if !strings.Contains(rendered, "▀") {
		t.Errorf("rendered output does not contain half-block character ▀")
	}
}

func TestBlendAlpha(t *testing.T) {
	// 50% transparent white on black background
	src := color.RGBA{R: 255, G: 255, B: 255, A: 128}
	bg := color.RGBA{R: 0, G: 0, B: 0, A: 255}

	r, g, b := blendAlpha(src, bg)
	// Expect ~128
	if r < 120 || r > 135 || g < 120 || g > 135 || b < 120 || b > 135 {
		t.Errorf("unexpected blend result: (%d,%d,%d)", r, g, b)
	}
}
