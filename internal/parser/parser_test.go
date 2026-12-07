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

func TestHeadingDividerAndSeparatorVariants(t *testing.T) {
	doc := `---
marp: true
headingDivider: 2
---
<!-- _class: lead -->
# Cover Slide

Intro text

## Section 1

Body 1

### Subsection (should stay on Section 1)

## Section 2

Body 2
____
Manual Split Slide
- - -
Last Slide
`
	p := NewMarpParser()
	slides, err := p.Parse(doc)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if len(slides) != 5 {
		t.Fatalf("expected 5 slides, got %d", len(slides))
	}
	if !slides[0].Directives.HasClass("lead") || !strings.Contains(slides[0].CleanContent, "# Cover Slide") {
		t.Errorf("slide 0 should keep lead directive with cover heading: %+v", slides[0].CleanContent)
	}
	if !strings.Contains(slides[1].CleanContent, "### Subsection") {
		t.Errorf("H3 should stay in Section 1 when headingDivider=2, got: %q", slides[1].CleanContent)
	}
	if !strings.Contains(slides[3].CleanContent, "Manual Split Slide") {
		t.Errorf("expected ____ separator to split slide 3, got: %q", slides[3].CleanContent)
	}
	if !strings.Contains(slides[4].CleanContent, "Last Slide") {
		t.Errorf("expected - - - separator to split slide 4, got: %q", slides[4].CleanContent)
	}
}

func TestPaginateSkipAndHold(t *testing.T) {
	doc := `---
marp: true
paginate: true
---
<!-- _paginate: skip -->
# Cover

---
# Page One

---
<!-- _paginate: hold -->
# Still Page One

---
# Page Two
`
	p := NewMarpParser()
	slides, err := p.Parse(doc)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if len(slides) != 4 {
		t.Fatalf("expected 4 slides, got %d", len(slides))
	}
	if slides[0].ShowPaginate {
		t.Errorf("slide 0 (skip) should not show paginate")
	}
	if !slides[1].ShowPaginate || slides[1].PageNumber != 1 || slides[1].PageTotal != 2 {
		t.Errorf("slide 1 expected show=true page=1/2, got show=%v page=%d/%d", slides[1].ShowPaginate, slides[1].PageNumber, slides[1].PageTotal)
	}
	if !slides[2].ShowPaginate || slides[2].PageNumber != 1 || slides[2].PageTotal != 2 {
		t.Errorf("slide 2 (hold) expected show=true page=1/2, got show=%v page=%d/%d", slides[2].ShowPaginate, slides[2].PageNumber, slides[2].PageTotal)
	}
	if !slides[3].ShowPaginate || slides[3].PageNumber != 2 || slides[3].PageTotal != 2 {
		t.Errorf("slide 3 expected show=true page=2/2, got show=%v page=%d/%d", slides[3].ShowPaginate, slides[3].PageNumber, slides[3].PageTotal)
	}
}

func TestTransitionSizeFitStyleAndEmoji(t *testing.T) {
	doc := `---
marp: true
size: 4:3
transition: fade 500ms
header: "**Demo** :rocket:"
---
<style scoped>
section { background: red; }
</style>

# <!-- fit --> Auto Fit :sparkles:

Launch :rocket: and keep ` + "`:rocket:`" + ` literal.

---
<!-- _transition: slide-vertical 0.4s -->
![bg left:40% vertical grayscale contrast:1.5 sepia:50% invert:20% saturate:1.8 hue-rotate:90deg](a.png)
![bg left](b.png)

# Second
`
	p := NewMarpParser()
	slides, err := p.Parse(doc)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if len(slides) != 2 {
		t.Fatalf("expected 2 slides, got %d", len(slides))
	}
	s0 := slides[0]
	if s0.Directives.Size != "4:3" {
		t.Errorf("expected size 4:3, got %q", s0.Directives.Size)
	}
	if s0.Directives.Transition != "fade" || s0.Directives.TransitionDurationMs != 500 {
		t.Errorf("expected fade 500ms, got %q %d", s0.Directives.Transition, s0.Directives.TransitionDurationMs)
	}
	if !strings.Contains(s0.Directives.Header, "🚀") {
		t.Errorf("expected emoji expanded in header, got %q", s0.Directives.Header)
	}
	if !s0.FitHeadings[0] {
		t.Errorf("expected heading 0 to be marked as fit")
	}
	if len(s0.Notes) != 0 {
		t.Errorf("expected <!-- fit --> not to become speaker note, got %+v", s0.Notes)
	}
	if strings.Contains(s0.CleanContent, "background: red") {
		t.Errorf("expected <style> block to be stripped, got %q", s0.CleanContent)
	}
	if !strings.Contains(s0.CleanContent, "✨") || !strings.Contains(s0.CleanContent, "🚀") || !strings.Contains(s0.CleanContent, "`:rocket:`") {
		t.Errorf("unexpected emoji substitution result: %q", s0.CleanContent)
	}

	s1 := slides[1]
	if s1.Directives.Transition != "slide-vertical" || s1.Directives.TransitionDurationMs != 400 {
		t.Errorf("expected scoped slide-vertical 400ms, got %q %d", s1.Directives.Transition, s1.Directives.TransitionDurationMs)
	}
	if len(s1.BgImages) != 2 {
		t.Fatalf("expected 2 bg images, got %d", len(s1.BgImages))
	}
	bg := s1.BgImages[0]
	if !bg.Vertical || bg.Grayscale < 0.99 || bg.Contrast < 1.49 || bg.Sepia < 0.49 || bg.Invert < 0.19 || bg.Saturate < 1.79 || bg.HueRotate < 89 {
		t.Errorf("unexpected extended bg filters: %+v", bg)
	}
}

func TestParseMultiColumnAndGridLayouts(t *testing.T) {
	doc := `---
marp: true
---
## Shorthand Columns

<!-- columns: 40% 60% -->
### Left Col
* First fragment
<!-- column -->
### Right Col
* Second fragment
<!-- /columns -->

---
## HTML cols-equal & grid-2x2

<div class="cols-equal">
  <div>
    ### Before
    - Slow build
  </div>
  <div>
    ### After
    - Fast build
  </div>
</div>

---
## Grid 2x2

<div class="grid-2x2">
  <div>
    **Cell 1**
  </div>
  <div>
    **Cell 2**
  </div>
  <div>
    **Cell 3**
  </div>
  <div>
    **Cell 4**
  </div>
</div>
`
	p := NewMarpParser()
	slides, err := p.Parse(doc)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if len(slides) != 3 {
		t.Fatalf("expected 3 slides, got %d", len(slides))
	}

	// Slide 0: shorthand <!-- columns: 40% 60% -->
	s0 := slides[0]
	if len(s0.Notes) != 0 {
		t.Errorf("layout comments must not become speaker notes, got %+v", s0.Notes)
	}
	if len(s0.LayoutBlocks) != 2 {
		t.Fatalf("expected 2 layout blocks on slide 0 (heading + columns), got %d", len(s0.LayoutBlocks))
	}
	cols0 := s0.LayoutBlocks[1]
	if cols0.Kind != LayoutBlockColumns || len(cols0.Cells) != 2 {
		t.Fatalf("expected 2-cell columns block, got kind=%v cells=%d", cols0.Kind, len(cols0.Cells))
	}
	if len(cols0.Weights) != 2 || cols0.Weights[0] != 40 || cols0.Weights[1] != 60 {
		t.Errorf("expected weights [40 60], got %+v", cols0.Weights)
	}
	if s0.FragmentCount != 2 {
		t.Errorf("expected 2 fragment items across columns, got %d", s0.FragmentCount)
	}

	// Slide 1: HTML <div class="cols-equal"> with indented Markdown
	s1 := slides[1]
	if len(s1.LayoutBlocks) != 2 || s1.LayoutBlocks[1].Kind != LayoutBlockColumns || len(s1.LayoutBlocks[1].Cells) != 2 {
		t.Fatalf("expected HTML cols-equal to parse into 2 cells, got %+v", s1.LayoutBlocks)
	}
	if !strings.HasPrefix(s1.LayoutBlocks[1].Cells[0].Content, "### Before") {
		t.Errorf("expected indented HTML cell to be dedented cleanly, got %q", s1.LayoutBlocks[1].Cells[0].Content)
	}

	// Slide 2: HTML <div class="grid-2x2">
	s2 := slides[2]
	if len(s2.LayoutBlocks) != 2 || s2.LayoutBlocks[1].Kind != LayoutBlockColumns {
		t.Fatalf("expected grid-2x2 layout block, got %+v", s2.LayoutBlocks)
	}
	grid := s2.LayoutBlocks[1]
	if grid.MaxCols != 2 || len(grid.Cells) != 4 {
		t.Errorf("expected MaxCols=2 and 4 cells for grid-2x2, got MaxCols=%d cells=%d", grid.MaxCols, len(grid.Cells))
	}
}
