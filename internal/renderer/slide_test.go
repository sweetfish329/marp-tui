package renderer

import (
	"fmt"
	stdimage "image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/sweetfish329/marp-tui/internal/image"
	"github.com/sweetfish329/marp-tui/internal/parser"
)

func TestRenderSlide(t *testing.T) {
	doc := `---
marp: true
theme: default
paginate: true
header: "Header Info"
footer: "Footer Info"
---
# Main Title

Here is a paragraph with **bold** text and ` + "`code`" + `.

- Item 1
- Item 2
`
	p := parser.NewMarpParser()
	slides, err := p.Parse(doc)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	imgR := image.NewImageRendererWithProtocol("", image.ProtocolHalfBlock)
	sr := NewSlideRenderer(imgR)

	rendered := sr.RenderSlide(slides[0], 1, 100, 30, false, "")
	if rendered == "" {
		t.Fatalf("expected rendered slide output")
	}

	if !strings.Contains(rendered, "Main Title") {
		t.Errorf("rendered output should contain title")
	}
	if !strings.Contains(rendered, "━") {
		t.Errorf("rendered output should contain heavy H1 underline rule")
	}
	if !strings.Contains(rendered, "Item 1") {
		t.Errorf("rendered output should contain list item")
	}
	if !strings.Contains(rendered, "Header Info") {
		t.Errorf("rendered output should contain header")
	}
	if !strings.Contains(rendered, "Footer Info") {
		t.Errorf("rendered output should contain footer")
	}
	if strings.Contains(rendered, "[halfblock]") {
		t.Errorf("slide footer should not display protocol debug badge")
	}
	if strings.Contains(rendered, "\x1b[m") {
		t.Errorf("rendered output should not contain bare SGR reset \\x1b[m that drops slide background")
	}
}

func TestRenderSlideSplitBg(t *testing.T) {
	doc := `---
marp: true
theme: default
---
# Split Slide

![bg right:40%](hero.png)

This is the left side text content.
`
	p := parser.NewMarpParser()
	slides, err := p.Parse(doc)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	imgR := image.NewImageRendererWithProtocol("", image.ProtocolHalfBlock)
	sr := NewSlideRenderer(imgR)

	rendered := sr.RenderSlide(slides[0], 1, 100, 30, false, "")
	if !strings.Contains(rendered, "Split Slide") {
		t.Errorf("rendered output should contain title")
	}
	if !strings.Contains(rendered, "left side text") {
		t.Errorf("rendered output should contain body text")
	}
}

func TestRenderHeadingImage(t *testing.T) {
	imgR := image.NewImageRendererWithProtocol(".", image.ProtocolSixel)
	opts := HeadingImageOptions{
		Spans:     []HeadingSpan{{Text: "Marp TUI 見出しテスト"}},
		Level:     1,
		MaxCellsW: 60,
		FgHex:     "#2196F3",
		AccentHex: "#2196F3",
		BgHex:     "#F5F6F8",
		Center:    true,
	}

	// 1. Generate image of enlarged font (Level 1 has default cellH 5)
	img, _, cellH := generateDecoratedHeadingImage(opts, 0, 14, 24)
	if img == nil || cellH != 5 {
		t.Fatalf("expected non-nil image with cellH 5, got %d", cellH)
	}

	// 2. Render through Sixel protocol
	sixelStr, _, ok := RenderHeadingImageStyled(imgR, opts)
	if !ok || sixelStr == "" {
		t.Fatalf("expected RenderHeadingImageStyled to succeed")
	}
	trimmed := strings.TrimLeft(sixelStr, " ")
	if !strings.HasPrefix(trimmed, "\x1bP") {
		t.Errorf("expected Sixel DCS escape sequence prefix after centering spaces, got %q", trimmed[:min(10, len(trimmed))])
	}

	// 3. HalfBlock protocol skips heading rasterization cleanly so standard text fallback is used
	imgRHalf := image.NewImageRendererWithProtocol(".", image.ProtocolHalfBlock)
	if _, _, okHalf := RenderHeadingImageStyled(imgRHalf, opts); okHalf {
		t.Errorf("expected HalfBlock protocol to skip rasterized heading image")
	}
}

func TestRenderSlideWithOverlaysSixelAndGhostty(t *testing.T) {
	doc := `---
marp: true
theme: gaia
---
<!-- _class: lead -->
# Marp TUI
### High-Fidelity Terminal Presentation Tool
Presented with Go 1.27
`
	p := parser.NewMarpParser()
	slides, err := p.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}

	for _, proto := range []image.Protocol{image.ProtocolSixel, image.ProtocolKitty} {
		imgR := image.NewImageRendererWithProtocol(".", proto)
		imgR.SetCellSize(10, 22)
		sr := NewSlideRenderer(imgR)

		stageStr, overlays := sr.RenderSlideWithOverlays(slides[0], 1, 120, 36, false, "")
		if stageStr == "" {
			t.Fatalf("[%s] expected non-empty stage output", proto)
		}
		// Cell grid must NOT contain raw Sixel or Kitty sequences that would cause cursor drift or black bars
		if strings.Contains(stageStr, "\x1bP") || strings.Contains(stageStr, "\x1b_G") {
			t.Errorf("[%s] expected graphic sequences to be extracted out of cell stage", proto)
		}
		// Expect 2 heading overlays (H1 "Marp TUI" and H3 subtitle) while body paragraph stays crisp native text
		if len(overlays) != 2 {
			t.Fatalf("[%s] expected 2 extracted heading overlays (H1+H3), got %d", proto, len(overlays))
		}
		if !strings.Contains(stageStr, "Presented with Go 1.27") {
			t.Errorf("[%s] expected body paragraph to render as crisp native text", proto)
		}
		if overlays[0].Col <= 10 {
			t.Errorf("[%s] expected centered H1 overlay column > 10, got %d", proto, overlays[0].Col)
		}

		seq := FormatOverlaySequence(overlays, proto)
		if !strings.HasPrefix(seq, "\x1b[?2026h\x1b7") || !strings.HasSuffix(seq, "\x1b8\x1b[?2026l") {
			t.Errorf("[%s] expected synchronized cursor-preserving overlay wrapper", proto)
		}
		if proto == image.ProtocolKitty && !strings.Contains(seq, "\x1b_Ga=d,d=a,q=2\x1b\\") {
			t.Errorf("[kitty] expected placement cleanup sequence before drawing new placements")
		}
	}
}

func TestCompositeSlideRowWithGraphicsAndSixel(t *testing.T) {
	imgR := image.NewImageRendererWithProtocol(".", image.ProtocolSixel)
	sr := NewSlideRenderer(imgR)

	doc := `---
marp: true
theme: default
---
# Sixel Heading Test

Paragraph text after sixel image.
`
	p := parser.NewMarpParser()
	slides, err := p.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}

	rendered := sr.RenderSlide(slides[0], 1, 80, 24, false, "")
	if rendered == "" {
		t.Fatal("expected non-empty rendered slide")
	}
	if !strings.Contains(rendered, "Paragraph text after sixel image.") {
		t.Errorf("rendered output should contain body text")
	}
}

func TestTableAlignmentNarrowAndStandardWindow(t *testing.T) {
	doc := `---
marp: true
theme: default
---
## 📊 Feature Comparison Table

| Feature | Legacy CLI Viewers | marp-tui |
| :--- | :---: | :---: |
| 16:9 Aspect Ratio Staging | ❌ | **Yes (Card Staging)** |
| Marp Split Background (` + "`![bg]`" + `) | ❌ | **Yes** |
| Chroma 24-bit Syntax Highlight | ⚠️ Partial | **Yes** |
`
	p := parser.NewMarpParser()
	slides, err := p.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}

	imgR := image.NewImageRendererWithProtocol(".", image.ProtocolSixel)
	sr := NewSlideRenderer(imgR)

	for _, dims := range [][2]int{{120, 29}, {80, 24}} {
		out := sr.RenderSlide(slides[0], 1, dims[0], dims[1], false, "")
		for _, want := range []string{"Feature", "marp-tui", "16:9 Aspect Ratio", "Marp Split Background", "Chroma 24-bit", "Partial"} {
			if !strings.Contains(out, want) {
				t.Errorf("[%dx%d] expected table output to contain %q", dims[0], dims[1], want)
			}
		}
		lines := strings.Split(out, "\n")
		expectedWidth := dims[0]
		for i, l := range lines {
			if w := lipgloss.Width(l); w != expectedWidth {
				t.Errorf("[%dx%d] row %d visual width mismatch: got %d, want %d", dims[0], dims[1], i, w, expectedWidth)
			}
		}
	}
}

func TestHeadingAutoResize(t *testing.T) {
	smallH1 := headingCellHeight(1, 60, 14)
	stdH1 := headingCellHeight(1, 100, 26)
	largeH1 := headingCellHeight(1, 140, 42)
	if !(smallH1 < stdH1 && stdH1 < largeH1) {
		t.Errorf("expected H1 cell height to scale with contentH: small=%d std=%d large=%d", smallH1, stdH1, largeH1)
	}

	h1 := headingCellHeight(1, 100, 28)
	h2 := headingCellHeight(2, 100, 28)
	h3 := headingCellHeight(3, 100, 28)
	if !(h1 > h2 && h2 >= h3) {
		t.Errorf("expected H1 > H2 >= H3 scaling, got H1=%d H2=%d H3=%d", h1, h2, h3)
	}

	imgR := image.NewImageRendererWithProtocol(".", image.ProtocolKitty)
	imgR.SetCellSize(10, 20)
	smallStr, _, ok1 := RenderHeadingImageStyled(imgR, HeadingImageOptions{
		Spans:     []HeadingSpan{{Text: "Auto Resize"}},
		Level:     1,
		MaxCellsW: 60,
		ContentH:  14,
		FgHex:     "#FFFFFF",
		AccentHex: "#FFFFFF",
		BgHex:     "#000000",
		Center:    true,
	})
	largeStr, _, ok2 := RenderHeadingImageStyled(imgR, HeadingImageOptions{
		Spans:     []HeadingSpan{{Text: "Auto Resize"}},
		Level:     1,
		MaxCellsW: 120,
		ContentH:  40,
		FgHex:     "#FFFFFF",
		AccentHex: "#FFFFFF",
		BgHex:     "#000000",
		Center:    true,
	})
	if !ok1 || !ok2 {
		t.Fatalf("expected RenderHeadingImageStyled to succeed for both sizes")
	}
	if strings.Count(smallStr, "\n")+1 >= strings.Count(largeStr, "\n")+1 {
		t.Errorf("expected larger viewport to reserve more heading rows: small=%d large=%d",
			strings.Count(smallStr, "\n")+1, strings.Count(largeStr, "\n")+1)
	}
}

func TestParseMarpImageSize(t *testing.T) {
	w, h := parseMarpImageSize("w:640", 100, 30)
	if w != 50 {
		t.Errorf("expected w:640 on width 100 to map to 50 cells, got %d", w)
	}
	if h < 16 {
		t.Errorf("expected generous height when only width is specified, got %d", h)
	}

	wPct, hPct := parseMarpImageSize("width:50% height:50%", 100, 30)
	if wPct != 50 || hPct != 15 {
		t.Errorf("expected width:50%% height:50%% -> (50, 15), got (%d, %d)", wPct, hPct)
	}
}

func TestInlinePNGImageRendering(t *testing.T) {
	tmpDir := t.TempDir()
	imgPath := filepath.Join(tmpDir, "diagram.png")

	rgba := stdimage.NewRGBA(stdimage.Rect(0, 0, 320, 160))
	for y := 0; y < 160; y++ {
		for x := 0; x < 320; x++ {
			rgba.SetRGBA(x, y, color.RGBA{R: 33, G: 150, B: 243, A: 255})
		}
	}
	f, err := os.Create(imgPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, rgba); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()

	doc := `---
marp: true
theme: default
---
## Diagram Slide

![w:480](diagram.png)

Caption below image.
`
	p := parser.NewMarpParser()
	slides, err := p.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Kitty overlay mode: H2 heading + inline PNG should both be extracted as overlays without overlapping caption
	imgRKitty := image.NewImageRendererWithProtocol(tmpDir, image.ProtocolKitty)
	imgRKitty.SetCellSize(10, 20)
	srKitty := NewSlideRenderer(imgRKitty)
	stageKitty, overlaysKitty := srKitty.RenderSlideWithOverlays(slides[0], 1, 120, 36, false, "")
	if len(overlaysKitty) != 2 {
		t.Fatalf("expected 2 Kitty overlays (H2 + PNG), got %d", len(overlaysKitty))
	}
	if !strings.Contains(overlaysKitty[1].Seq, "\x1b_G") {
		t.Errorf("expected second overlay to be Kitty PNG sequence")
	}
	if !strings.Contains(stageKitty, "Caption below image.") {
		t.Errorf("expected caption text below PNG image to remain intact")
	}
	if strings.Contains(stageKitty, "\x1b_G") {
		t.Errorf("expected no raw Kitty sequences left in cell stage")
	}

	// 2. HalfBlock fallback mode: inline PNG should render using half-block art without breaking layout
	imgRHalf := image.NewImageRendererWithProtocol(tmpDir, image.ProtocolHalfBlock)
	srHalf := NewSlideRenderer(imgRHalf)
	stageHalf, overlaysHalf := srHalf.RenderSlideWithOverlays(slides[0], 1, 120, 36, false, "")
	if len(overlaysHalf) != 0 {
		t.Errorf("expected 0 overlays in HalfBlock mode, got %d", len(overlaysHalf))
	}
	if !strings.Contains(stageHalf, "▀") {
		t.Errorf("expected HalfBlock PNG rendering to contain ▀ characters")
	}
	if !strings.Contains(stageHalf, "Caption below image.") {
		t.Errorf("expected caption text below HalfBlock PNG image to remain intact")
	}
}

func TestHeadingImageDecorationsMatchTextMode(t *testing.T) {
	// 1. Verify left accent bar pixels and bold highlight pixels on canvas
	opts := HeadingImageOptions{
		Spans: []HeadingSpan{
			{Text: "Normal ", Bold: false},
			{Text: "Highlight", Bold: true},
		},
		Level:       1,
		MaxCellsW:   80,
		ContentH:    26,
		FgHex:       "#FFFFFF",
		AccentHex:   "#FF5500",
		BgHex:       "#111111",
		Center:      false,
		ShowLeftBar: true,
	}
	img, boxW, cellH := generateDecoratedHeadingImage(opts, 5, 10, 20)
	if img == nil || boxW <= 0 || cellH != 5 {
		t.Fatalf("expected valid decorated heading image, got boxW=%d cellH=%d", boxW, cellH)
	}
	rgba, ok := img.(*stdimage.RGBA)
	if !ok {
		t.Fatalf("expected *image.RGBA canvas")
	}
	hasLeftBar := false
	hasFgText := false
	hasBoldAccent := false
	b := rgba.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := rgba.RGBAAt(x, y)
			if c.A < 200 {
				continue
			}
			if x < 12 && c.R == 0xFF && c.G == 0x55 && c.B == 0x00 {
				hasLeftBar = true
			}
			if x >= 20 && c.R == 0xFF && c.G == 0xFF && c.B == 0xFF {
				hasFgText = true
			}
			if x >= 20 && c.R == 0xFF && c.G == 0x55 && c.B == 0x00 {
				hasBoldAccent = true
			}
		}
	}
	if !hasLeftBar {
		t.Errorf("expected left accent bar pixels in #FF5500 on left edge")
	}
	if !hasFgText {
		t.Errorf("expected normal text pixels in #FFFFFF")
	}
	if !hasBoldAccent {
		t.Errorf("expected bold span pixels in accent color #FF5500")
	}

	// 2. Verify Lead H1 top/bottom bars and standard H1/H2 underline rules in Kitty mode
	doc := `---
marp: true
theme: gaia
---
<!-- _class: lead -->
# Lead **Title**

---

# Standard H1

## Standard H2
`
	p := parser.NewMarpParser()
	slides, err := p.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}
	imgR := image.NewImageRendererWithProtocol(".", image.ProtocolKitty)
	imgR.SetCellSize(10, 20)
	sr := NewSlideRenderer(imgR)

	leadStage, leadOverlays := sr.RenderSlideWithOverlays(slides[0], 2, 120, 36, false, "")
	if len(leadOverlays) != 1 {
		t.Fatalf("expected 1 lead H1 overlay, got %d", len(leadOverlays))
	}
	if strings.Count(leadStage, "━━━━") < 2 {
		t.Errorf("expected Lead H1 image heading to have top and bottom accent bars")
	}

	stdStage, stdOverlays := sr.RenderSlideWithOverlays(slides[1], 2, 120, 36, false, "")
	if len(stdOverlays) != 2 {
		t.Fatalf("expected 2 overlays (H1 + H2) on standard slide, got %d", len(stdOverlays))
	}
	if !strings.Contains(stdStage, "━━━━") {
		t.Errorf("expected standard H1 image heading to have bottom ━ rule")
	}
	if !strings.Contains(stdStage, "────") {
		t.Errorf("expected standard H2 image heading to have bottom ─ rule")
	}
}

func TestFragmentListStepRendering(t *testing.T) {
	doc := `---
marp: true
---
# Fragments

* Alpha
* Beta
* Gamma
`
	p := parser.NewMarpParser()
	slides, err := p.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}
	imgR := image.NewImageRendererWithProtocol(".", image.ProtocolHalfBlock)
	sr := NewSlideRenderer(imgR)

	s0, _ := sr.RenderSlideWithStep(slides[0], 1, 80, 24, false, "", 0)
	if strings.Contains(s0, "Alpha") || strings.Contains(s0, "Beta") {
		t.Errorf("expected step 0 to hide all fragment items")
	}

	s1, _ := sr.RenderSlideWithStep(slides[0], 1, 80, 24, false, "", 1)
	if !strings.Contains(s1, "Alpha") || strings.Contains(s1, "Beta") {
		t.Errorf("expected step 1 to reveal only Alpha")
	}

	s3, _ := sr.RenderSlideWithStep(slides[0], 1, 80, 24, false, "", 3)
	if !strings.Contains(s3, "Alpha") || !strings.Contains(s3, "Beta") || !strings.Contains(s3, "Gamma") {
		t.Errorf("expected step 3 to reveal all fragment items")
	}
}

func TestMathRawHTMLHeaderMarkdownAndMultipleBg(t *testing.T) {
	tmpDir := t.TempDir()
	imgPath := filepath.Join(tmpDir, "tile.png")
	rgba := stdimage.NewRGBA(stdimage.Rect(0, 0, 80, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 80; x++ {
			rgba.SetRGBA(x, y, color.RGBA{R: 120, G: 200, B: 90, A: 255})
		}
	}
	f, err := os.Create(imgPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = png.Encode(f, rgba)
	f.Close()

	doc := `---
marp: true
size: 4:3
paginate: true
header: "**Bold Header** :rocket:"
footer: "*Italic Footer*"
---
<!-- _paginate: hold -->
# <!-- fit --> Fit Title

Formula: $E = mc^2$ and $\alpha + \beta \leq \infty$

$$
\frac{a}{b} = \sqrt{x}
$$

Line1<br>Line2 <mark>Marked</mark> H<sub>2</sub>O x<sup>2</sup> <span style="color: #ff0000">Red</span>

---
![bg right:40% vertical grayscale](tile.png)
![bg right sepia](tile.png)

# Multi Bg Slide

---
![bg](tile.png)
`
	p := parser.NewMarpParser()
	slides, err := p.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(slides) != 3 {
		t.Fatalf("expected 3 slides, got %d", len(slides))
	}

	imgR := image.NewImageRendererWithProtocol(tmpDir, image.ProtocolHalfBlock)
	sr := NewSlideRenderer(imgR)

	out0 := sr.RenderSlide(slides[0], len(slides), 100, 32, false, "")
	for _, want := range []string{"Bold Header", "🚀", "Italic Footer", "mc²", "α + β ≤ ∞", "a/b = √x", "Line1", "Line2", "Marked", "H₂O", "x²", "Red"} {
		if !strings.Contains(out0, want) {
			t.Errorf("slide 0 output missing expected content %q", want)
		}
	}

	// Multiple vertical split bg images in Kitty mode should produce 2 graphic overlays
	imgRKitty := image.NewImageRendererWithProtocol(tmpDir, image.ProtocolKitty)
	imgRKitty.SetCellSize(10, 20)
	srKitty := NewSlideRenderer(imgRKitty)

	_, overlaysFit := srKitty.RenderSlideWithOverlays(slides[0], len(slides), 100, 32, false, "")
	if len(overlaysFit) != 1 {
		t.Errorf("expected 1 fit heading overlay on slide 0, got %d", len(overlaysFit))
	}

	_, overlaysMulti := srKitty.RenderSlideWithOverlays(slides[1], len(slides), 100, 32, false, "")
	if len(overlaysMulti) < 3 {
		t.Errorf("expected heading + 2 stacked bg overlays on slide 1, got %d", len(overlaysMulti))
	}

	// Image-only full-bg slide (![bg](tile.png)) should render full-slide overlay
	_, overlaysFullBg := srKitty.RenderSlideWithOverlays(slides[2], len(slides), 100, 32, false, "")
	if len(overlaysFullBg) != 1 {
		t.Errorf("expected 1 full-slide background overlay on image-only slide, got %d", len(overlaysFullBg))
	}

	// Cell-only transition frames for overlay protocols should reserve blank layout space
	// (no coarse HalfBlock ▀ mosaic) so regular images fade in cleanly alongside heading images.
	cellMulti := srKitty.RenderSlideCellOnly(slides[1], len(slides), 100, 32, false, "", -1)
	if strings.Contains(cellMulti, "\x1b_G") {
		t.Errorf("expected cell-only frame not to embed raw Kitty sequences")
	}
	if !strings.Contains(cellMulti, "Multi Bg Slide") {
		t.Errorf("expected cell-only frame to retain text heading")
	}
	// Stage rows (excluding bottom drop shadow line) should not contain HalfBlock mosaic cells
	cellLines := strings.Split(cellMulti, "\n")
	for i := 0; i < len(cellLines)-2; i++ {
		if strings.Contains(cellLines[i], "▀") {
			t.Errorf("expected no HalfBlock mosaic in cell-only slide body row %d during overlay transition", i)
		}
	}
}

func TestBgRightFitAspectRatioAndCentering(t *testing.T) {
	tmpDir := t.TempDir()
	imgPath := filepath.Join(tmpDir, "wide.png")
	rgba := stdimage.NewRGBA(stdimage.Rect(0, 0, 800, 400))
	for y := 0; y < 400; y++ {
		for x := 0; x < 800; x++ {
			rgba.SetRGBA(x, y, color.RGBA{R: 50, G: 180, B: 120, A: 255})
		}
	}
	f, err := os.Create(imgPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, rgba); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()

	doc := `---
marp: true
---
![bg right:40% fit](wide.png)

## Fit Layout
- Aspect ratio preserved
`
	p := parser.NewMarpParser()
	slides, err := p.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}

	imgRKitty := image.NewImageRendererWithProtocol(tmpDir, image.ProtocolKitty)
	imgRKitty.SetCellSize(10, 20)
	sr := NewSlideRenderer(imgRKitty)
	_, overlays := sr.RenderSlideWithOverlays(slides[0], 1, 120, 36, true, "")
	if len(overlays) < 2 {
		t.Fatalf("expected heading + bg fit overlays, got %d", len(overlays))
	}

	// Find the bg image overlay (the one positioned in the right 40% pane: Col >= 70)
	var bgOv *GraphicOverlay
	for i := range overlays {
		if overlays[i].Col >= 70 {
			bgOv = &overlays[i]
			break
		}
	}
	if bgOv == nil {
		t.Fatalf("could not find right-pane bg overlay in %+v", overlays)
	}
	// Landscape image in a 48x35 right pane should be vertically centered (Row > 5), NOT anchored at row 0,
	// and must not be stretched to full pane height (r=35).
	if bgOv.Row < 5 {
		t.Errorf("expected fitted bg overlay to be vertically centered (Row >= 5), got Row=%d", bgOv.Row)
	}
	if strings.Contains(bgOv.Seq, "r=35") {
		t.Errorf("expected fitted bg overlay NOT to stretch to full pane height r=35")
	}
}

func TestMultiColumnAndGridRendering(t *testing.T) {
	doc := `---
marp: true
---
## Compare

<!-- columns -->
LEFT_COL_MARKER
<!-- column -->
RIGHT_COL_MARKER
<!-- /columns -->

---
## Grid

<div class="grid-2x2">
  <div>QUAD_TOP_LEFT</div>
  <div>QUAD_TOP_RIGHT</div>
  <div>QUAD_BOT_LEFT</div>
  <div>QUAD_BOT_RIGHT</div>
</div>
`
	p := parser.NewMarpParser()
	slides, err := p.Parse(doc)
	if err != nil {
		t.Fatal(err)
	}

	imgR := image.NewImageRendererWithProtocol(".", image.ProtocolHalfBlock)
	sr := NewSlideRenderer(imgR)

	outCols := sr.RenderSlide(slides[0], 2, 120, 34, false, "")
	foundSameRow := false
	for _, line := range strings.Split(outCols, "\n") {
		if strings.Contains(line, "LEFT_COL_MARKER") && strings.Contains(line, "RIGHT_COL_MARKER") {
			foundSameRow = true
			break
		}
	}
	if !foundSameRow {
		t.Errorf("expected LEFT_COL_MARKER and RIGHT_COL_MARKER to render side-by-side on the same row")
	}

	outGrid := sr.RenderSlide(slides[1], 2, 120, 34, false, "")
	foundTop := false
	foundBot := false
	for _, line := range strings.Split(outGrid, "\n") {
		if strings.Contains(line, "QUAD_TOP_LEFT") && strings.Contains(line, "QUAD_TOP_RIGHT") {
			foundTop = true
		}
		if strings.Contains(line, "QUAD_BOT_LEFT") && strings.Contains(line, "QUAD_BOT_RIGHT") {
			foundBot = true
		}
	}
	if !foundTop || !foundBot {
		t.Errorf("expected 2x2 grid rows side-by-side (foundTop=%v, foundBot=%v)", foundTop, foundBot)
	}
}

func TestVerticalOverflowAndScroll(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("---\nmarp: true\npaginate: true\n---\n## Long Slide\n\n")
	for i := 1; i <= 24; i++ {
		sb.WriteString(fmt.Sprintf("- Bullet item line %02d\n", i))
	}

	p := parser.NewMarpParser()
	slides, err := p.Parse(sb.String())
	if err != nil {
		t.Fatal(err)
	}

	imgR := image.NewImageRendererWithProtocol(".", image.ProtocolHalfBlock)
	sr := NewSlideRenderer(imgR)

	// Render at scrollOffset = 0 on a compact terminal (80x20)
	resTop := sr.RenderSlideFull(slides[0], 1, 80, 20, false, "", -1, 0)
	if resTop.Overflow.MaxScroll <= 0 {
		t.Fatalf("expected positive MaxScroll for 24-item slide on 80x20, got %+v", resTop.Overflow)
	}
	if !strings.Contains(resTop.Content, "▼ +") {
		t.Errorf("expected bottom overflow indicator (▼ +) when content overflows")
	}
	if !strings.Contains(resTop.Content, "┃") {
		t.Errorf("expected vertical scrollbar thumb (┃) when content overflows")
	}
	if strings.Contains(resTop.Content, "Bullet item line 24") {
		t.Errorf("expected last item to be clipped before scrolling")
	}

	// Scroll to bottom and verify last line & top indicator appear
	resBot := sr.RenderSlideFull(slides[0], 1, 80, 20, false, "", -1, resTop.Overflow.MaxScroll)
	if resBot.Overflow.ScrollOffset != resTop.Overflow.MaxScroll {
		t.Errorf("expected ScrollOffset=%d, got %d", resTop.Overflow.MaxScroll, resBot.Overflow.ScrollOffset)
	}
	if !strings.Contains(resBot.Content, "Bullet item line 24") {
		t.Errorf("expected last item to appear after scrolling to bottom")
	}
	if !strings.Contains(resBot.Content, "▲ +") {
		t.Errorf("expected top scroll indicator (▲ +) after scrolling down")
	}
}
