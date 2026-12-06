package parser

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	goldmarkparser "github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// BgPosition defines where the background image should be placed.
type BgPosition string

const (
	BgPositionFull  BgPosition = "full"
	BgPositionLeft  BgPosition = "left"
	BgPositionRight BgPosition = "right"
)

// BgImage represents a Marp background image specification.
type BgImage struct {
	URL        string
	Position   BgPosition
	SplitPct   int     // e.g. 50, 40, 33 (percentage of slide width)
	Fit        bool    // true if 'fit' or 'contain' is specified
	Opacity    float64 // 0.0..1.0 (default 1.0)
	Brightness float64 // 0.0..3.0 (default 1.0)
	Blur       float64 // blur radius in px (default 0)
}

// Slide represents a single parsed presentation slide.
type Slide struct {
	Index         int
	RawContent    string
	CleanContent  string
	Directives    Directives
	BgImages      []BgImage
	Notes         []string
	FragmentCount int
	AST           ast.Node
	Source        []byte
}

// MarpParser handles parsing Marp markdown presentations.
type MarpParser struct {
	md goldmark.Markdown
}

// NewMarpParser creates a new parser configured with GFM extensions.
func NewMarpParser() *MarpParser {
	md := goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,
			extension.Table,
			extension.Strikethrough,
			extension.TaskList,
		),
		goldmark.WithParserOptions(
			goldmarkparser.WithAutoHeadingID(),
		),
	)
	return &MarpParser{md: md}
}

// bgImageRegex matches ![bg ...](...)
var bgImageRegex = regexp.MustCompile(`!\[\s*bg\s*([^\]]*?)\]\((.*?)\)`)

// multiNewlineRegex collapses 3 or more newlines into 2
var multiNewlineRegex = regexp.MustCompile(`\n{3,}`)

// ParseBgImages extracts Marp background images from the slide text and returns cleaned text.
func ParseBgImages(content string) ([]BgImage, string) {
	var bgImages []BgImage
	cleaned := bgImageRegex.ReplaceAllStringFunc(content, func(m string) string {
		sub := bgImageRegex.FindStringSubmatch(m)
		if len(sub) < 3 {
			return m
		}
		optsStr := strings.TrimSpace(sub[1])
		url := strings.TrimSpace(sub[2])

		bg := BgImage{
			URL:        url,
			Position:   BgPositionFull,
			SplitPct:   50,
			Fit:        false,
			Opacity:    1.0,
			Brightness: 1.0,
			Blur:       0,
		}

		if optsStr != "" {
			parts := strings.Fields(optsStr)
			for _, p := range parts {
				pLower := strings.ToLower(p)
				switch {
				case strings.HasPrefix(pLower, "right"):
					bg.Position = BgPositionRight
					if pct, ok := parseBgPercent(p); ok {
						bg.SplitPct = pct
					}
				case strings.HasPrefix(pLower, "left"):
					bg.Position = BgPositionLeft
					if pct, ok := parseBgPercent(p); ok {
						bg.SplitPct = pct
					}
				case pLower == "fit" || pLower == "contain":
					bg.Fit = true
				case strings.HasPrefix(pLower, "opacity:"):
					if v, ok := parseFilterFactor(pLower[len("opacity:"):]); ok {
						bg.Opacity = clampFloat(v, 0.0, 1.0)
					}
				case strings.HasPrefix(pLower, "brightness:"):
					if v, ok := parseFilterFactor(pLower[len("brightness:"):]); ok {
						bg.Brightness = clampFloat(v, 0.0, 3.0)
					}
				case pLower == "blur":
					bg.Blur = 4.0
				case strings.HasPrefix(pLower, "blur:"):
					raw := strings.TrimSuffix(pLower[len("blur:"):], "px")
					if v, err := strconv.ParseFloat(raw, 64); err == nil && v >= 0 {
						bg.Blur = clampFloat(v, 0.0, 20.0)
					}
				}
			}
		}

		bgImages = append(bgImages, bg)
		return "" // remove background image from inline text flow
	})

	normalized := multiNewlineRegex.ReplaceAllString(cleaned, "\n\n")
	return bgImages, strings.TrimSpace(normalized)
}

func parseBgPercent(opt string) (int, bool) {
	idx := strings.Index(opt, ":")
	if idx == -1 {
		return 0, false
	}
	valStr := strings.TrimSuffix(opt[idx+1:], "%")
	val, err := strconv.Atoi(valStr)
	if err != nil || val <= 0 || val >= 100 {
		return 0, false
	}
	return val, true
}

func parseFilterFactor(raw string) (float64, bool) {
	if strings.HasSuffix(raw, "%") {
		v, err := strconv.ParseFloat(strings.TrimSuffix(raw, "%"), 64)
		if err != nil {
			return 0, false
		}
		return v / 100.0, true
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func clampFloat(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

// countFragmentItems counts list items belonging to Marp fragmented lists ('*' or ')').
func countFragmentItems(doc ast.Node) int {
	count := 0
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if li, ok := n.(*ast.ListItem); ok {
			if parent, ok := li.Parent().(*ast.List); ok && (parent.Marker == '*' || parent.Marker == ')') {
				count++
			}
		}
		return ast.WalkContinue, nil
	})
	return count
}

// SplitSlides splits the markdown content into separate slides by '---',
// ignoring any '---' inside code blocks.
func SplitSlides(content string) []string {
	lines := strings.Split(content, "\n")
	var slides []string
	var current []string
	inCodeBlock := false
	fenceMarker := ""

	for _, line := range lines {
		trimmed := strings.TrimRight(line, "\r")
		trimmedLeft := strings.TrimSpace(trimmed)

		// Check for code fence start/end
		if strings.HasPrefix(trimmedLeft, "```") || strings.HasPrefix(trimmedLeft, "~~~") {
			fence := trimmedLeft[:3]
			if !inCodeBlock {
				inCodeBlock = true
				fenceMarker = fence
			} else if fence == fenceMarker {
				inCodeBlock = false
				fenceMarker = ""
			}
		}

		// Slide separator: "---" outside code blocks
		if !inCodeBlock && (trimmedLeft == "---" || trimmedLeft == "***") {
			slideText := strings.TrimSpace(strings.Join(current, "\n"))
			if slideText != "" {
				slides = append(slides, slideText)
			}
			current = nil
			continue
		}

		current = append(current, line)
	}

	if len(current) > 0 {
		slideText := strings.TrimSpace(strings.Join(current, "\n"))
		if slideText != "" {
			slides = append(slides, slideText)
		}
	}

	return slides
}

// Parse parses the full Marp markdown document and returns a slice of Slide objects.
func (p *MarpParser) Parse(content string) ([]*Slide, error) {
	// 1. Parse frontmatter
	globalDirectives, body, err := ParseFrontmatter(content)
	if err != nil {
		// Log or ignore non-fatal frontmatter unmarshal error and continue
	}

	// 2. Split into slide chunks
	rawSlides := SplitSlides(body)
	if len(rawSlides) == 0 {
		rawSlides = []string{""}
	}

	var slides []*Slide
	currentGlobal := globalDirectives.Clone()
	docTheme := currentGlobal.Theme
	hasScopedTheme := make([]bool, len(rawSlides))

	for i, raw := range rawSlides {
		// Extract HTML comment directives
		globalEntries, scopedEntries, notes := ParseHTMLComments(raw)

		// Apply global entries to running state
		for _, entry := range globalEntries {
			currentGlobal.ApplyEntry(entry.Key, entry.Value)
			if strings.EqualFold(entry.Key, "theme") {
				docTheme = strings.TrimSpace(entry.Value)
			}
		}

		// Effective directives for this slide start with a copy of currentGlobal
		effective := currentGlobal.Clone()

		// Apply scoped (spot) entries
		for _, entry := range scopedEntries {
			effective.ApplyEntry(entry.Key, entry.Value)
			if strings.EqualFold(entry.Key, "theme") {
				hasScopedTheme[i] = true
			}
		}

		// Extract background images
		bgImages, cleanContent := ParseBgImages(raw)

		// Remove HTML comments from display content (preserving inline code and code blocks)
		displayContent := StripHTMLComments(cleanContent)
		displayContent = strings.TrimSpace(displayContent)

		// Parse AST
		source := []byte(displayContent)
		reader := text.NewReader(source)
		doc := p.md.Parser().Parse(reader)

		slides = append(slides, &Slide{
			Index:         i + 1,
			RawContent:    raw,
			CleanContent:  displayContent,
			Directives:    effective,
			BgImages:      bgImages,
			Notes:         notes,
			FragmentCount: countFragmentItems(doc),
			AST:           doc,
			Source:        source,
		})
	}

	// In Marpit/Marp Core, 'theme' is a global directive that applies to the entire deck
	// (unless explicitly scoped with '_theme' for marp-tui flexibility).
	for i, s := range slides {
		if !hasScopedTheme[i] && docTheme != "" {
			s.Directives.Theme = docTheme
		}
	}

	return slides, nil
}
