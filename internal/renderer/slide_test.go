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

	imgR := image.NewImageRenderer("", image.ProtocolHalfBlock)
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

	imgR := image.NewImageRenderer("", image.ProtocolHalfBlock)
	sr := NewSlideRenderer(imgR)

	rendered := sr.RenderSlide(slides[0], 1, 100, 30, false, "")
	if !strings.Contains(rendered, "Split Slide") {
		t.Errorf("rendered output should contain title")
	}
	if !strings.Contains(rendered, "left side text") {
		t.Errorf("rendered output should contain body text")
	}
}
