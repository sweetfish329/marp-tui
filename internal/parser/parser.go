package parser

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/extension"
	goldmarkparser "github.com/yuin/goldmark/v2/parser"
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
	Vertical   bool    // true if 'vertical' layout is specified for multiple bg images
	Opacity    float64 // 0.0..1.0 (default 1.0)
	Brightness float64 // 0.0..3.0 (default 1.0)
	Blur       float64 // blur radius in px (default 0)
	Contrast   float64 // 0.0..3.0 (default 1.0)
	Grayscale  float64 // 0.0..1.0 (default 0.0)
	Sepia      float64 // 0.0..1.0 (default 0.0)
	Invert     float64 // 0.0..1.0 (default 0.0)
	Saturate   float64 // 0.0..3.0 (default 1.0)
	HueRotate  float64 // degrees (default 0.0)
}

// ImageFilterSpec represents parsed Marp CSS-like image filter parameters.
type ImageFilterSpec struct {
	Opacity    float64
	Brightness float64
	Blur       float64
	Contrast   float64
	Grayscale  float64
	Sepia      float64
	Invert     float64
	Saturate   float64
	HueRotate  float64
}

// DefaultImageFilterSpec returns identity filter values.
func DefaultImageFilterSpec() ImageFilterSpec {
	return ImageFilterSpec{
		Opacity:    1.0,
		Brightness: 1.0,
		Contrast:   1.0,
		Saturate:   1.0,
	}
}

// ParseImageFilterTokens extracts Marp image filter directives from whitespace-separated tokens.
func ParseImageFilterTokens(tokens []string) ImageFilterSpec {
	f := DefaultImageFilterSpec()
	for _, p := range tokens {
		pLower := strings.ToLower(strings.TrimSpace(p))
		switch {
		case strings.HasPrefix(pLower, "opacity:"):
			if v, ok := parseFilterFactor(pLower[len("opacity:"):]); ok {
				f.Opacity = clampFloat(v, 0.001, 1.0)
			}
		case strings.HasPrefix(pLower, "brightness:"):
			if v, ok := parseFilterFactor(pLower[len("brightness:"):]); ok {
				f.Brightness = clampFloat(v, 0.001, 3.0)
			}
		case pLower == "blur":
			f.Blur = 4.0
		case strings.HasPrefix(pLower, "blur:"):
			raw := strings.TrimSuffix(pLower[len("blur:"):], "px")
			if v, err := strconv.ParseFloat(raw, 64); err == nil && v >= 0 {
				f.Blur = clampFloat(v, 0.0, 20.0)
			}
		case strings.HasPrefix(pLower, "contrast:"):
			if v, ok := parseFilterFactor(pLower[len("contrast:"):]); ok {
				f.Contrast = clampFloat(v, 0.001, 3.0)
			}
		case pLower == "grayscale":
			f.Grayscale = 1.0
		case strings.HasPrefix(pLower, "grayscale:"):
			if v, ok := parseFilterFactor(pLower[len("grayscale:"):]); ok {
				f.Grayscale = clampFloat(v, 0.0, 1.0)
			}
		case pLower == "sepia":
			f.Sepia = 1.0
		case strings.HasPrefix(pLower, "sepia:"):
			if v, ok := parseFilterFactor(pLower[len("sepia:"):]); ok {
				f.Sepia = clampFloat(v, 0.0, 1.0)
			}
		case pLower == "invert":
			f.Invert = 1.0
		case strings.HasPrefix(pLower, "invert:"):
			if v, ok := parseFilterFactor(pLower[len("invert:"):]); ok {
				f.Invert = clampFloat(v, 0.0, 1.0)
			}
		case strings.HasPrefix(pLower, "saturate:"):
			if v, ok := parseFilterFactor(pLower[len("saturate:"):]); ok {
				f.Saturate = clampFloat(v, 0.001, 3.0)
			}
		case strings.HasPrefix(pLower, "hue-rotate:"):
			if deg, ok := parseAngleDegrees(pLower[len("hue-rotate:"):]); ok {
				f.HueRotate = deg
			}
		}
	}
	return f
}

func parseAngleDegrees(raw string) (float64, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.HasSuffix(s, "deg"):
		v, err := strconv.ParseFloat(strings.TrimSuffix(s, "deg"), 64)
		return v, err == nil
	case strings.HasSuffix(s, "rad"):
		v, err := strconv.ParseFloat(strings.TrimSuffix(s, "rad"), 64)
		return v * 180.0 / 3.141592653589793, err == nil
	case strings.HasSuffix(s, "turn"):
		v, err := strconv.ParseFloat(strings.TrimSuffix(s, "turn"), 64)
		return v * 360.0, err == nil
	default:
		v, err := strconv.ParseFloat(s, 64)
		return v, err == nil
	}
}

// Slide represents a single parsed presentation slide.
type Slide struct {
	Index         int
	PageNumber    int
	PageTotal     int
	ShowPaginate  bool
	RawContent    string
	CleanContent  string
	Directives    Directives
	BgImages      []BgImage
	FitHeadings   map[int]bool
	LayoutBlocks  []LayoutBlock
	Notes         []string
	FragmentCount int
	AST           ast.Node
	Source        []byte
}

// MarpParser handles parsing Marp markdown presentations.
type MarpParser struct {
	md goldmarkparser.Parser
}

// NewMarpParser creates a new parser configured with GFM extensions.
func NewMarpParser() *MarpParser {
	md := goldmarkparser.New(
		goldmarkparser.WithExtensions(
			extension.NewGFMParser(),
			extension.NewTypographerParser(),
		),
		goldmarkparser.WithAutoHeadingID(),
	)
	return &MarpParser{md: md}
}

// bgImageRegex matches ![bg ...](...)
var bgImageRegex = regexp.MustCompile(`!\[\s*bg(?:\s+([^\]]*?))?\]\((.*?)\)`)

// styleBlockRegex matches <style>...</style> or <style scoped>...</style> blocks.
var styleBlockRegex = regexp.MustCompile(`(?is)<style(?:\s[^>]*)?>.*?</style>`)

// fitCommentRegex matches <!-- fit --> inside headings.
var fitCommentRegex = regexp.MustCompile(`(?i)<!--\s*fit\s*-->`)

// cssURLRegex extracts the URL from CSS url("...") / url(...) values.
var cssURLRegex = regexp.MustCompile(`(?i)url\(\s*['"]?([^'")\s]+)['"]?\s*\)`)

// multiNewlineRegex collapses 3 or more newlines into 2
var multiNewlineRegex = regexp.MustCompile(`\n{3,}`)

// ParseBgImages extracts Marp background images from the slide text and returns cleaned text.
func ParseBgImages(content string) ([]BgImage, string) {
	var bgImages []BgImage
	lines := strings.Split(content, "\n")
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0

	for i, line := range lines {
		if ch, cnt, ok := matchCodeFenceLine(line); ok {
			if !inFence {
				inFence = true
				fenceChar = ch
				fenceLen = cnt
			} else if ch == fenceChar && cnt >= fenceLen {
				inFence = false
				fenceChar = 0
				fenceLen = 0
			}
			continue
		}
		if inFence {
			continue
		}

		lines[i] = replaceOutsideInlineCode(line, func(seg string) string {
			return bgImageRegex.ReplaceAllStringFunc(seg, func(m string) string {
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
					Contrast:   1.0,
					Saturate:   1.0,
				}

				if optsStr != "" {
					parts := strings.Fields(optsStr)
					filters := ParseImageFilterTokens(parts)
					bg.Opacity = filters.Opacity
					bg.Brightness = filters.Brightness
					bg.Blur = filters.Blur
					bg.Contrast = filters.Contrast
					bg.Grayscale = filters.Grayscale
					bg.Sepia = filters.Sepia
					bg.Invert = filters.Invert
					bg.Saturate = filters.Saturate
					bg.HueRotate = filters.HueRotate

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
						case pLower == "fit" || pLower == "contain" || pLower == "auto":
							bg.Fit = true
						case pLower == "vertical":
							bg.Vertical = true
						}
					}
				}

				bgImages = append(bgImages, bg)
				return "" // remove background image from inline text flow
			})
		})
	}

	cleaned := strings.Join(lines, "\n")
	normalized := multiNewlineRegex.ReplaceAllString(cleaned, "\n\n")
	return bgImages, strings.TrimSpace(normalized)
}

func replaceOutsideInlineCode(line string, fn func(string) string) string {
	if !strings.Contains(line, "`") {
		return fn(line)
	}
	var sb strings.Builder
	n := len(line)
	i := 0
	segStart := 0
	for i < n {
		if line[i] == '`' {
			if i > segStart {
				sb.WriteString(fn(line[segStart:i]))
			}
			tickStart := i
			for i < n && line[i] == '`' {
				i++
			}
			tickLen := i - tickStart
			foundClose := false
			for i < n {
				if line[i] == '`' {
					closeStart := i
					for i < n && line[i] == '`' {
						i++
					}
					if i-closeStart == tickLen {
						foundClose = true
						break
					}
				} else {
					i++
				}
			}
			if !foundClose {
				i = tickStart + tickLen
			}
			sb.WriteString(line[tickStart:i])
			segStart = i
			continue
		}
		i++
	}
	if segStart < n {
		sb.WriteString(fn(line[segStart:]))
	}
	return sb.String()
}

func matchCodeFenceLine(line string) (byte, int, bool) {
	trimmed := strings.TrimRight(line, "\r")
	j := 0
	for j < len(trimmed) && j < 3 && trimmed[j] == ' ' {
		j++
	}
	if j >= len(trimmed) || (trimmed[j] != '`' && trimmed[j] != '~') {
		return 0, 0, false
	}
	ch := trimmed[j]
	k := j
	for k < len(trimmed) && trimmed[k] == ch {
		k++
	}
	cnt := k - j
	if cnt < 3 {
		return 0, 0, false
	}
	return ch, cnt, true
}

// isSlideSeparatorLine reports whether line is a CommonMark thematic break
// (---, ***, ___, or 3+ identical markers with optional spaces) used by Marp to split slides.
func isSlideSeparatorLine(line string) bool {
	trimmed := strings.TrimSpace(strings.TrimRight(line, "\r"))
	if len(trimmed) < 3 {
		return false
	}
	marker := trimmed[0]
	if marker != '-' && marker != '*' && marker != '_' {
		return false
	}
	count := 0
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		if c == marker {
			count++
		} else if c != ' ' && c != '\t' {
			return false
		}
	}
	return count >= 3
}

// matchATXHeadingLevel returns the ATX heading level (1..6) of a line, or 0 if not an ATX heading.
func matchATXHeadingLevel(line string) int {
	trimmed := strings.TrimRight(line, "\r")
	j := 0
	for j < len(trimmed) && j < 3 && trimmed[j] == ' ' {
		j++
	}
	if j >= len(trimmed) || trimmed[j] != '#' {
		return 0
	}
	k := j
	for k < len(trimmed) && trimmed[k] == '#' && k-j < 7 {
		k++
	}
	lv := k - j
	if lv < 1 || lv > 6 {
		return 0
	}
	if k < len(trimmed) && trimmed[k] != ' ' && trimmed[k] != '\t' {
		return 0
	}
	return lv
}

// StripStyleBlocks removes <style>...</style> blocks outside fenced code blocks.
func StripStyleBlocks(content string) string {
	if !strings.Contains(strings.ToLower(content), "<style") {
		return content
	}
	lines := strings.Split(content, "\n")
	var out []string
	var buf strings.Builder
	flushBuf := func() {
		if buf.Len() == 0 {
			return
		}
		cleaned := styleBlockRegex.ReplaceAllString(buf.String(), "")
		out = append(out, cleaned)
		buf.Reset()
	}

	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	for idx, line := range lines {
		if ch, cnt, ok := matchCodeFenceLine(line); ok {
			if !inFence {
				flushBuf()
				inFence = true
				fenceChar = ch
				fenceLen = cnt
				out = append(out, line)
				continue
			} else if ch == fenceChar && cnt >= fenceLen {
				inFence = false
				fenceChar = 0
				fenceLen = 0
				out = append(out, line)
				continue
			}
		}
		if inFence {
			out = append(out, line)
			continue
		}
		if buf.Len() > 0 {
			buf.WriteByte('\n')
		} else if idx > 0 && len(out) > 0 {
			// preserve newline boundary via out join
		}
		buf.WriteString(line)
	}
	flushBuf()
	return strings.Join(out, "\n")
}

// detectFitHeadings records 0-based heading indices that contain a Marp <!-- fit --> comment.
func detectFitHeadings(content string) map[int]bool {
	var fits map[int]bool
	lines := strings.Split(content, "\n")
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	headingIdx := 0

	for _, line := range lines {
		if ch, cnt, ok := matchCodeFenceLine(line); ok {
			if !inFence {
				inFence = true
				fenceChar = ch
				fenceLen = cnt
			} else if ch == fenceChar && cnt >= fenceLen {
				inFence = false
				fenceChar = 0
				fenceLen = 0
			}
			continue
		}
		if inFence {
			continue
		}
		if matchATXHeadingLevel(line) > 0 {
			if fitCommentRegex.MatchString(line) {
				if fits == nil {
					fits = make(map[int]bool)
				}
				fits[headingIdx] = true
			}
			headingIdx++
		}
	}
	return fits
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

// hasSlideBodyContent reports whether lines contain visible slide content beyond blank lines,
// HTML comments (directives/notes), and <style> blocks.
func hasSlideBodyContent(lines []string) bool {
	if len(lines) == 0 {
		return false
	}
	joined := strings.Join(lines, "\n")
	stripped := StripStyleBlocks(StripHTMLComments(joined))
	return strings.TrimSpace(stripped) != ""
}

// SplitSlides splits the markdown content into separate slides by horizontal rules
// (---, ***, ___), ignoring any separators inside code blocks.
func SplitSlides(content string) []string {
	return SplitSlidesWithHeadingDivider(content, nil)
}

// SplitSlidesWithHeadingDivider splits markdown into slides by horizontal rules as well as
// Marp's headingDivider directive (both initial frontmatter levels and inline HTML comments).
func SplitSlidesWithHeadingDivider(content string, initialLevels []int) []string {
	lines := strings.Split(content, "\n")
	var slides []string
	var current []string
	inCodeBlock := false
	fenceChar := byte(0)
	fenceLen := 0

	activeLevels := make([]int, len(initialLevels))
	copy(activeLevels, initialLevels)

	for _, line := range lines {
		if ch, cnt, ok := matchCodeFenceLine(line); ok {
			if !inCodeBlock {
				inCodeBlock = true
				fenceChar = ch
				fenceLen = cnt
			} else if ch == fenceChar && cnt >= fenceLen {
				inCodeBlock = false
				fenceChar = 0
				fenceLen = 0
			}
			current = append(current, line)
			continue
		}

		if !inCodeBlock {
			// Check explicit slide separator (---, ***, ___, etc.)
			if isSlideSeparatorLine(line) {
				slideText := strings.TrimSpace(strings.Join(current, "\n"))
				if slideText != "" {
					slides = append(slides, slideText)
				}
				current = nil
				continue
			}

			// Track dynamic <!-- headingDivider: ... --> directive comments
			if strings.Contains(line, "<!--") && strings.Contains(strings.ToLower(line), "headingdivider") {
				globalEntries, _, _ := ParseHTMLComments(line)
				for _, entry := range globalEntries {
					if strings.EqualFold(entry.Key, "headingdivider") {
						activeLevels = parseHeadingDividerString(entry.Value)
					}
				}
			}

			// Automatic split before matching ATX heading when current slide already has visible content
			if len(activeLevels) > 0 {
				if lv := matchATXHeadingLevel(line); lv > 0 && hasHeadingDividerLevel(activeLevels, lv) && hasSlideBodyContent(current) {
					slideText := strings.TrimSpace(strings.Join(current, "\n"))
					if slideText != "" {
						slides = append(slides, slideText)
					}
					current = nil
				}
			}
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

	// 2. Split into slide chunks (supporting horizontal rules and headingDivider)
	rawSlides := SplitSlidesWithHeadingDivider(body, globalDirectives.HeadingDivider)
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

		// Expand emoji shortcodes in header and footer
		if effective.Header != "" {
			effective.Header = ReplaceEmojiShortcodes(effective.Header)
		}
		if effective.Footer != "" {
			effective.Footer = ReplaceEmojiShortcodes(effective.Footer)
		}

		// Strip <style>...</style> blocks outside code fences
		noStyle := StripStyleBlocks(raw)

		// Extract background images
		bgImages, cleanContent := ParseBgImages(noStyle)

		// Fallback to backgroundImage CSS directive (e.g. backgroundImage: url('hero.jpg')) if no ![bg] was set
		if len(bgImages) == 0 && effective.BackgroundImage != "" {
			if m := cssURLRegex.FindStringSubmatch(effective.BackgroundImage); len(m) >= 2 {
				bgImages = append(bgImages, BgImage{
					URL:        m[1],
					Position:   BgPositionFull,
					SplitPct:   50,
					Fit:        strings.Contains(strings.ToLower(effective.BackgroundSize), "contain"),
					Opacity:    1.0,
					Brightness: 1.0,
					Contrast:   1.0,
					Saturate:   1.0,
				})
			}
		}

		// Detect <!-- fit --> headings before stripping HTML comments
		fitHeadings := detectFitHeadings(cleanContent)

		// Detect multi-column / grid layout containers before stripping HTML comments
		layoutBlocks := ParseLayoutBlocks(cleanContent)

		// Remove HTML comments from display content (preserving inline code and code blocks)
		displayContent := StripHTMLComments(cleanContent)
		displayContent = ReplaceEmojiShortcodes(displayContent)
		displayContent = strings.TrimSpace(displayContent)

		// Parse AST
		source := []byte(displayContent)
		doc := p.md.Parse(source)

		fragCount := countFragmentItems(doc)
		if len(layoutBlocks) > 0 {
			fragCount = 0
			for bi := range layoutBlocks {
				blk := &layoutBlocks[bi]
				if blk.Kind == LayoutBlockMarkdown {
					blk.FitHeadings = detectFitHeadings(blk.Content)
					cleaned := strings.TrimSpace(ReplaceEmojiShortcodes(StripHTMLComments(blk.Content)))
					blk.Content = cleaned
					blk.Source = []byte(cleaned)
					blk.AST = p.md.Parse(blk.Source)
					fragCount += countFragmentItems(blk.AST)
				} else {
					for ci := range blk.Cells {
						cell := &blk.Cells[ci]
						cell.FitHeadings = detectFitHeadings(cell.Content)
						cleaned := strings.TrimSpace(ReplaceEmojiShortcodes(StripHTMLComments(cell.Content)))
						cell.Content = cleaned
						cell.Source = []byte(cleaned)
						cell.AST = p.md.Parse(cell.Source)
						fragCount += countFragmentItems(cell.AST)
					}
				}
			}
		}

		slides = append(slides, &Slide{
			Index:         i + 1,
			RawContent:    raw,
			CleanContent:  displayContent,
			Directives:    effective,
			BgImages:      bgImages,
			FitHeadings:   fitHeadings,
			LayoutBlocks:  layoutBlocks,
			Notes:         notes,
			FragmentCount: fragCount,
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

	// Compute pagination numbers following Marpit semantics:
	// - true:  increment page counter and display
	// - false: increment page counter and hide
	// - skip:  do NOT increment page counter and hide
	// - hold:  do NOT increment page counter and display current page number
	page := 0
	for _, s := range slides {
		mode := s.Directives.PaginateMode
		if mode == "" {
			if s.Directives.Paginate {
				mode = "true"
			} else {
				mode = "false"
			}
		}
		switch mode {
		case "skip":
			s.ShowPaginate = false
			s.PageNumber = max(1, page)
		case "hold":
			s.ShowPaginate = true
			s.PageNumber = max(1, page)
		case "true":
			page++
			s.ShowPaginate = true
			s.PageNumber = page
		default: // "false"
			page++
			s.ShowPaginate = false
			s.PageNumber = page
		}
	}
	pageTotal := max(1, page)
	for _, s := range slides {
		s.PageTotal = pageTotal
	}

	return slides, nil
}
