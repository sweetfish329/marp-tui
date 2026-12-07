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

	r := NewImageRendererWithProtocol(tmpDir, ProtocolHalfBlock)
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

	r := NewImageRendererWithProtocol(tmpDir, ProtocolHalfBlock)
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

func TestDetectProtocolGhosttyAndMultiplexer(t *testing.T) {
	t.Setenv("TMUX", "")
	t.Setenv("ZELLIJ", "")
	t.Setenv("STY", "")
	t.Setenv("HERDR", "")
	t.Setenv("HERDR_PANE_ID", "")
	t.Setenv("WT_SESSION", "")
	t.Setenv("KITTY_WINDOW_ID", "")
	t.Setenv("KITTY_PID", "")
	t.Setenv("GHOSTTY_RESOURCES_DIR", "")
	t.Setenv("TERM_PROGRAM", "ghostty")
	t.Setenv("TERM", "xterm-ghostty")

	if got := DetectProtocol(); got != ProtocolKitty {
		t.Errorf("expected Ghostty to detect ProtocolKitty, got %v", got)
	}

	// Windows Terminal session detects Sixel directly
	t.Setenv("TERM_PROGRAM", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("WT_SESSION", "1234-5678")
	if got := DetectProtocol(); got != ProtocolSixel {
		t.Errorf("expected Windows Terminal WT_SESSION to detect ProtocolSixel, got %v", got)
	}

	// Inside Herdr multiplexer (TERM_PROGRAM=herdr), auto detection should safely fall back to HalfBlock
	t.Setenv("TERM_PROGRAM", "herdr")
	if got := DetectProtocol(); got != ProtocolHalfBlock {
		t.Errorf("expected Herdr multiplexer session to fall back to ProtocolHalfBlock, got %v", got)
	}
}

func TestKittyAndSixelProtocols(t *testing.T) {
	t.Setenv("HERDR", "")
	t.Setenv("HERDR_PANE_ID", "")
	t.Setenv("TMUX", "")

	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	// Half transparent, half solid blue
	for y := 0; y < 20; y++ {
		for x := 20; x < 40; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 33, G: 150, B: 243, A: 255})
		}
	}

	rAuto := NewImageRenderer(".")
	if !rAuto.SetCellSize(12, 24) {
		t.Errorf("expected SetCellSize(12, 24) to update cell dimensions")
	}
	w, h := rAuto.GetCellSize()
	if w != 12 || h != 24 {
		t.Errorf("expected cell size 12x24, got %dx%d", w, h)
	}

	// Test Kitty sequence uses quiet q=2 and stationary cursor C=1
	rKitty := NewImageRendererWithProtocol(".", ProtocolKitty)
	rKitty.SetCellSize(12, 24)
	kittyOut, err := rKitty.RenderImage(img, 10, 2, "#FFF8E1")
	if err != nil {
		t.Fatalf("unexpected kitty render error: %v", err)
	}
	for _, token := range []string{"\x1b_G", "a=T", "q=2", "C=1", "f=100", "c=10", "r=2", ";"} {
		if !strings.Contains(kittyOut, token) {
			t.Errorf("expected Kitty sequence containing %q, got %q", token, kittyOut[:min(60, len(kittyOut))])
		}
	}

	// Test Sixel sequence uses P2=1 transparent mode
	rSixel := NewImageRendererWithProtocol(".", ProtocolSixel)
	rSixel.SetCellSize(12, 24)
	sixelOut, err := rSixel.RenderImage(img, 10, 2, "#FFF8E1")
	if err != nil {
		t.Fatalf("unexpected sixel render error: %v", err)
	}
	if !strings.HasPrefix(sixelOut, "\x1bP0;1") {
		t.Errorf("expected Sixel P2=1 header, got %q", sixelOut[:min(20, len(sixelOut))])
	}
}

func TestApplyExtendedImageFilters(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			src.SetRGBA(x, y, color.RGBA{R: 200, G: 80, B: 40, A: 255})
		}
	}

	// Grayscale produces equal R, G, B channels
	grayImg := ApplyFilter(src, ImageFilter{Grayscale: 1.0}, "#000000").(*image.RGBA)
	gc := grayImg.RGBAAt(0, 0)
	if gc.R != gc.G || gc.G != gc.B {
		t.Errorf("expected grayscale R=G=B, got %+v", gc)
	}

	// Invert flips color channels
	invImg := ApplyFilter(src, ImageFilter{Invert: 1.0}, "#000000").(*image.RGBA)
	ic := invImg.RGBAAt(0, 0)
	if ic.R != 55 || ic.G != 175 || ic.B != 215 {
		t.Errorf("expected inverted (55,175,215), got %+v", ic)
	}

	// Sepia, Contrast, Saturate, HueRotate all register HasFilter and unique CacheKeys
	filters := []ImageFilter{
		{Sepia: 0.8},
		{Contrast: 1.5},
		{Saturate: 2.0},
		{HueRotate: 120},
	}
	seen := make(map[string]bool)
	for _, f := range filters {
		if !f.HasFilter() {
			t.Errorf("expected HasFilter=true for %+v", f)
		}
		k := f.CacheKey()
		if k == "" || seen[k] {
			t.Errorf("expected unique non-empty CacheKey, got %q", k)
		}
		seen[k] = true
		out := ApplyFilter(src, f, "#000000")
		if out == nil {
			t.Errorf("expected non-nil filtered image for %+v", f)
		}
	}
}

func TestBuildOverlayFadeSeqsSixelAndKitty(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 24, 12))
	for y := 0; y < 12; y++ {
		for x := 4; x < 20; x++ {
			src.SetRGBA(x, y, color.RGBA{R: 240, G: 80, B: 40, A: 255})
		}
	}

	// 1. Sixel fade-in frames keep P2=1 transparency header and blend progressively from background
	rSixel := NewImageRendererWithProtocol(".", ProtocolSixel)
	rSixel.SetCellSize(10, 20)
	finalSixel, err := rSixel.RenderImage(src, 4, 1, "#102030")
	if err != nil || finalSixel == "" {
		t.Fatalf("expected valid Sixel sequence, err=%v", err)
	}
	fadeSixel := rSixel.BuildOverlayFadeSeqs(finalSixel)
	if len(fadeSixel) != len(OverlayFadeAlphas) {
		t.Fatalf("expected %d Sixel fade frames, got %d", len(OverlayFadeAlphas), len(fadeSixel))
	}
	for i, seq := range fadeSixel {
		if !strings.HasPrefix(seq, "\x1bP0;1") {
			t.Errorf("fade step %d should preserve Sixel P2=1 header, got %q", i, seq[:min(20, len(seq))])
		}
		if seq == finalSixel {
			t.Errorf("fade step %d should differ from final 100%% Sixel frame", i)
		}
	}
	// Cached lookup should return identical frames
	fadeSixelCached := rSixel.BuildOverlayFadeSeqs(finalSixel)
	if len(fadeSixelCached) != len(fadeSixel) || fadeSixelCached[0] != fadeSixel[0] {
		t.Errorf("expected cached Sixel fade frames to match")
	}

	// 2. Kitty fade-in frames emit valid Kitty APC sequences with scaled alpha
	rKitty := NewImageRendererWithProtocol(".", ProtocolKitty)
	rKitty.SetCellSize(10, 20)
	finalKitty, err := rKitty.RenderImage(src, 4, 1, "#102030")
	if err != nil || finalKitty == "" {
		t.Fatalf("expected valid Kitty sequence, err=%v", err)
	}
	fadeKitty := rKitty.BuildOverlayFadeSeqs(finalKitty)
	if len(fadeKitty) != len(OverlayFadeAlphas) {
		t.Fatalf("expected %d Kitty fade frames, got %d", len(OverlayFadeAlphas), len(fadeKitty))
	}
	for i, seq := range fadeKitty {
		if !strings.Contains(seq, "\x1b_G") {
			t.Errorf("fade step %d should emit Kitty APC sequence", i)
		}
		if seq == finalKitty {
			t.Errorf("fade step %d should differ from final 100%% Kitty frame", i)
		}
	}
}

func TestBgFitContainPreservesAspectRatio(t *testing.T) {
	tmpDir := t.TempDir()
	imgPath := filepath.Join(tmpDir, "wide.png")

	// 800x400 (2:1 landscape image)
	img := image.NewRGBA(image.Rect(0, 0, 800, 400))
	for y := 0; y < 400; y++ {
		for x := 0; x < 800; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 40, G: 120, B: 220, A: 255})
		}
	}
	f, err := os.Create(imgPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()

	// Tall split pane: 30x30 cells at 10x20 px/cell = 300x600 px.
	// A 2:1 image contained in 300x600 px fits at 300x150 px -> 30x8 cells (NOT 30x30!).
	rKitty := NewImageRendererWithProtocol(tmpDir, ProtocolKitty)
	rKitty.SetCellSize(10, 20)
	seqKitty, usedW, usedH, err := rKitty.RenderContainWithFilter("wide.png", 30, 30, "#FFFFFF", ImageFilter{})
	if err != nil {
		t.Fatalf("kitty contain error: %v", err)
	}
	if usedW != 30 || usedH != 8 {
		t.Errorf("expected Kitty contain cells 30x8, got %dx%d", usedW, usedH)
	}
	if !strings.Contains(seqKitty, "c=30") || !strings.Contains(seqKitty, "r=8") || strings.Contains(seqKitty, "r=30") {
		t.Errorf("expected Kitty sequence with c=30 and r=8 (not stretched to r=30), got header %q", seqKitty[:min(80, len(seqKitty))])
	}

	// RenderWithFilter itself must also preserve aspect ratio (no stretching)
	seqFit, err := rKitty.RenderWithFilter("wide.png", 30, 30, "#FFFFFF", ImageFilter{})
	if err != nil {
		t.Fatalf("kitty RenderWithFilter error: %v", err)
	}
	if !strings.Contains(seqFit, "r=8") || strings.Contains(seqFit, "r=30") {
		t.Errorf("expected RenderWithFilter to preserve aspect ratio (r=8), got header %q", seqFit[:min(80, len(seqFit))])
	}

	// iTerm2 protocol must also receive aspect-preserving cell dimensions
	rITerm := NewImageRendererWithProtocol(tmpDir, ProtocolITerm2)
	rITerm.SetCellSize(10, 20)
	seqITerm, itW, itH, err := rITerm.RenderContainWithFilter("wide.png", 30, 30, "#FFFFFF", ImageFilter{})
	if err != nil {
		t.Fatalf("iterm2 contain error: %v", err)
	}
	if itW != 30 || itH != 8 {
		t.Errorf("expected iTerm2 contain cells 30x8, got %dx%d", itW, itH)
	}
	if !strings.Contains(seqITerm, "width=30") || !strings.Contains(seqITerm, "height=8") {
		t.Errorf("expected iTerm2 sequence with width=30 and height=8, got header %q", seqITerm[:min(120, len(seqITerm))])
	}
}
