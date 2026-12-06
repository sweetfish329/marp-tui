package parser

import (
	"strings"
	"testing"
)

func TestParseFrontmatter(t *testing.T) {
	doc := `---
marp: true
theme: gaia
class: invert
paginate: true
header: "Header Text"
footer: "Footer Text"
backgroundColor: "#123456"
color: "#abcdef"
---
# First Slide
`
	dir, rest, err := ParseFrontmatter(doc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if dir.Theme != "gaia" {
		t.Errorf("expected theme gaia, got %s", dir.Theme)
	}
	if !dir.HasClass("invert") {
		t.Errorf("expected class invert")
	}
	if !dir.Paginate {
		t.Errorf("expected paginate true")
	}
	if dir.Header != "Header Text" {
		t.Errorf("expected header 'Header Text', got '%s'", dir.Header)
	}
	if dir.BackgroundColor != "#123456" {
		t.Errorf("expected bg color #123456, got %s", dir.BackgroundColor)
	}
	if rest != "# First Slide" {
		t.Errorf("unexpected rest content: %q", rest)
	}
}

func TestSplitSlidesWithCodeBlock(t *testing.T) {
	doc := `# Slide 1
Content 1
---
# Slide 2
` + "```go" + `
func main() {
    // --- this should not split ---
}
` + "```" + `
---
# Slide 3
`
	slides := SplitSlides(doc)
	if len(slides) != 3 {
		t.Fatalf("expected 3 slides, got %d", len(slides))
	}
}

func TestParseBgImages(t *testing.T) {
	content := `# Title

![bg right:40%](https://example.com/photo.png)

Body text goes here.
`
	bgImages, clean := ParseBgImages(content)
	if len(bgImages) != 1 {
		t.Fatalf("expected 1 bg image, got %d", len(bgImages))
	}
	if bgImages[0].Position != BgPositionRight {
		t.Errorf("expected position right, got %s", bgImages[0].Position)
	}
	if bgImages[0].SplitPct != 40 {
		t.Errorf("expected split 40, got %d", bgImages[0].SplitPct)
	}
	if bgImages[0].URL != "https://example.com/photo.png" {
		t.Errorf("expected url, got %s", bgImages[0].URL)
	}
	if clean != "# Title\n\nBody text goes here." {
		t.Errorf("unexpected clean content: %q", clean)
	}
}

func TestDirectiveInheritance(t *testing.T) {
	doc := `---
marp: true
theme: default
---
<!-- _class: lead -->
# Slide 1

---
<!-- paginate: true -->
# Slide 2

---
<!-- _paginate: false -->
# Slide 3

---
# Slide 4
`
	p := NewMarpParser()
	slides, err := p.Parse(doc)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	if len(slides) != 4 {
		t.Fatalf("expected 4 slides, got %d", len(slides))
	}

	// Slide 1 has scoped lead
	if !slides[0].Directives.HasClass("lead") {
		t.Errorf("slide 1 should have class lead")
	}
	// Slide 2 does NOT have lead (scoped to slide 1)
	if slides[1].Directives.HasClass("lead") {
		t.Errorf("slide 2 should not have class lead")
	}
	// Slide 2 sets global paginate: true
	if !slides[1].Directives.Paginate {
		t.Errorf("slide 2 should have paginate true")
	}
	// Slide 3 has scoped _paginate: false
	if slides[2].Directives.Paginate {
		t.Errorf("slide 3 should have paginate false")
	}
	// Slide 4 inherits global paginate: true from Slide 2
	if !slides[3].Directives.Paginate {
		t.Errorf("slide 4 should inherit paginate true")
	}
}

func TestPreserveHTMLCommentInsideInlineCode(t *testing.T) {
	doc := `---
marp: true
---
<!-- _class: invert -->
This slide demonstrates ` + "`<!-- _class: invert -->`" + ` and custom colors.
`
	p := NewMarpParser()
	slides, err := p.Parse(doc)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if len(slides) != 1 {
		t.Fatalf("expected 1 slide, got %d", len(slides))
	}
	if !slides[0].Directives.HasClass("invert") {
		t.Errorf("expected slide to have class invert")
	}
	if !strings.Contains(slides[0].CleanContent, "`<!-- _class: invert -->`") {
		t.Errorf("expected inline code comment to be preserved in CleanContent, got: %q", slides[0].CleanContent)
	}
}

func TestParseBgImageFiltersAndFragments(t *testing.T) {
	doc := `---
marp: true
---
![bg right:40% opacity:.4 brightness:1.2 blur:6px](hero.png)

# Fragment Slide

* First step
* Second step

- Static item
`
	p := NewMarpParser()
	slides, err := p.Parse(doc)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if len(slides) != 1 {
		t.Fatalf("expected 1 slide, got %d", len(slides))
	}
	s := slides[0]
	if len(s.BgImages) != 1 {
		t.Fatalf("expected 1 bg image, got %d", len(s.BgImages))
	}
	bg := s.BgImages[0]
	if bg.Position != BgPositionRight || bg.SplitPct != 40 {
		t.Errorf("unexpected position/split: %+v", bg)
	}
	if bg.Opacity < 0.39 || bg.Opacity > 0.41 {
		t.Errorf("expected opacity 0.4, got %v", bg.Opacity)
	}
	if bg.Brightness < 1.19 || bg.Brightness > 1.21 {
		t.Errorf("expected brightness 1.2, got %v", bg.Brightness)
	}
	if bg.Blur < 5.9 || bg.Blur > 6.1 {
		t.Errorf("expected blur 6, got %v", bg.Blur)
	}
	if s.FragmentCount != 2 {
		t.Errorf("expected FragmentCount=2 (only '*' items), got %d", s.FragmentCount)
	}
}
