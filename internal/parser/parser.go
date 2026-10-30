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
	URL      string
	Position BgPosition
	SplitPct int  // e.g. 50, 40, 33 (percentage of slide width)
	Fit      bool // true if 'fit' or 'contain' is specified
}

// Slide represents a single parsed presentation slide.
type Slide struct {
	Index        int
	RawContent   string
	CleanContent string
	Directives   Directives
	BgImages     []BgImage
	Notes        []string
	AST          ast.Node
	Source       []byte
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
			URL:      url,
			Position: BgPositionFull,
			SplitPct: 50,
			Fit:      false,
		}

		if optsStr != "" {
			parts := strings.Fields(optsStr)
			for _, p := range parts {
				pLower := strings.ToLower(p)
				if strings.HasPrefix(pLower, "right") {
					bg.Position = BgPositionRight
					if idx := strings.Index(p, ":"); idx != -1 {
						valStr := strings.TrimSuffix(p[idx+1:], "%")
						if val, err := strconv.Atoi(valStr); err == nil && val > 0 && val < 100 {
							bg.SplitPct = val
						}
					}
				} else if strings.HasPrefix(pLower, "left") {
					bg.Position = BgPositionLeft
					if idx := strings.Index(p, ":"); idx != -1 {
						valStr := strings.TrimSuffix(p[idx+1:], "%")
						if val, err := strconv.Atoi(valStr); err == nil && val > 0 && val < 100 {
							bg.SplitPct = val
						}
					}
				} else if pLower == "fit" || pLower == "contain" {
					bg.Fit = true
				}
			}
		}

		bgImages = append(bgImages, bg)
		return "" // remove background image from inline text flow
	})

	normalized := multiNewlineRegex.ReplaceAllString(cleaned, "\n\n")
	return bgImages, strings.TrimSpace(normalized)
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
			Index:        i + 1,
			RawContent:   raw,
			CleanContent: displayContent,
			Directives:   effective,
			BgImages:     bgImages,
			Notes:        notes,
			AST:          doc,
			Source:       source,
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
