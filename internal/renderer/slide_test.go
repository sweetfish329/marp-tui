package renderer

import (
	"strings"
	"testing"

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

	// 1. Generate image of enlarged font (Level 1 has cellH 5)
	img, cellH := GenerateHeadingImage("Marp TUI 見出しテスト", 1, 60, "#2196F3", "#F5F6F8", true)
	if img == nil || cellH != 5 {
		t.Fatalf("expected non-nil image with cellH 5, got %d", cellH)
	}

	// 2. Render through Sixel protocol
	sixelStr, ok := RenderHeadingImage(imgR, "Marp TUI 見出しテスト", 1, 60, "#2196F3", "#F5F6F8", true)
	if !ok || sixelStr == "" {
		t.Fatalf("expected RenderHeadingImage to succeed")
	}
	trimmed := strings.TrimLeft(sixelStr, " ")
	if !strings.HasPrefix(trimmed, "\x1bP") {
		t.Errorf("expected Sixel DCS escape sequence prefix after centering spaces, got %q", trimmed[:min(10, len(trimmed))])
	}

	// 3. HalfBlock protocol skips heading rasterization cleanly so standard text fallback is used
	imgRHalf := image.NewImageRendererWithProtocol(".", image.ProtocolHalfBlock)
	if _, okHalf := RenderHeadingImage(imgRHalf, "Marp TUI", 1, 60, "#2196F3", "#F5F6F8", true); okHalf {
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
		// Expect 1 title overlay (H1 "Marp TUI") while H3 subtitle stays crisp native text
		if len(overlays) != 1 {
			t.Fatalf("[%s] expected 1 extracted H1 title overlay, got %d", proto, len(overlays))
		}
		if !strings.Contains(stageStr, "High-Fidelity") {
			t.Errorf("[%s] expected H3 subtitle to render as crisp native text", proto)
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
		lines := strings.Split(out, "\n")
		expectedWidth := dims[0]
		for i, l := range lines {
			if w := visualWidth(l); w != expectedWidth {
				t.Errorf("[%dx%d] row %d visual width mismatch: got %d, want %d", dims[0], dims[1], i, w, expectedWidth)
			}
		}
	}
}
