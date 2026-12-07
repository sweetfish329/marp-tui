package renderer

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/lexers"
	"github.com/alecthomas/chroma/v3/styles"
	"github.com/sweetfish329/marp-tui/internal/image"
	"github.com/sweetfish329/marp-tui/internal/parser"
	"github.com/sweetfish329/marp-tui/internal/theme"
	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/extension"
	extast "github.com/yuin/goldmark/v2/extension/ast"
	goldmarkparser "github.com/yuin/goldmark/v2/parser"
)

func init() {
	// Register authentic Marp highlight.js (Sunburst / Gaia) syntax style matching VSCode Marp HTML output
	styles.Register(chroma.MustNewStyle("marp-hljs", chroma.StyleEntries{
		chroma.Text:                  "#f8f8f8",
		chroma.Comment:               "italic #aeaeae",
		chroma.CommentSingle:         "italic #aeaeae",
		chroma.CommentMultiline:      "italic #aeaeae",
		chroma.Keyword:               "#e28964",
		chroma.KeywordDeclaration:    "#e28964",
		chroma.KeywordNamespace:      "#e28964",
		chroma.KeywordType:           "#e28964",
		chroma.Operator:              "#f8f8f8",
		chroma.Punctuation:           "#f8f8f8",
		chroma.Name:                  "#f8f8f8",
		chroma.NameFunction:          "#89bdff",
		chroma.NameClass:             "#89bdff",
		chroma.NameBuiltin:           "#89bdff",
		chroma.NameVariable:          "#3e87e3",
		chroma.NameTag:               "#89bdff",
		chroma.NameAttribute:         "#cda869",
		chroma.LiteralString:         "#65b042",
		chroma.LiteralStringInterpol: "#daefa3",
		chroma.LiteralNumber:         "#3387cc",
		chroma.GenericInserted:       "#65b042",
		chroma.GenericDeleted:        "#e28964",
	}))
}

// MarkdownRenderer converts a parsed Goldmark AST into styled terminal output matching Marp Core.
type MarkdownRenderer struct {
	palette              theme.Palette
	imgRenderer          *image.ImageRenderer
	width                int
	height               int
	isLead               bool
	isUncover            bool
	inHeading            bool
	activeBgHex          string
	activeFgHex          string
	source               []byte
	listDepth            int
	fragmentStep         int // -1 shows all items; >=0 shows up to fragmentStep fragmented items
	fragmentSeen         int
	matchHeadingImageBox bool
	placeholderImages    bool
	blankHeadingImages   bool
	fitHeadings          map[int]bool
	headingIdx           int
	subMode              bool
	supMode              bool
}

// NewMarkdownRenderer creates a new renderer with the given palette and content width.
func NewMarkdownRenderer(pal theme.Palette, imgRenderer *image.ImageRenderer, width int, isLead bool) *MarkdownRenderer {
	if width < 20 {
		width = 20
	}
	isUncover := strings.HasPrefix(strings.ToLower(pal.Name), "uncover")
	return &MarkdownRenderer{
		palette:      pal,
		imgRenderer:  imgRenderer,
		width:        width,
		isLead:       isLead,
		isUncover:    isUncover,
		fragmentStep: -1,
	}
}

// SetHeight sets the available slide content height in terminal rows for responsive heading
// and inline image sizing.
func (r *MarkdownRenderer) SetHeight(h int) {
	if h > 0 {
		r.height = h
	}
}

// SetFragmentStep limits how many fragmented list items ('*' or ')') are revealed.
// Negative values reveal all items.
func (r *MarkdownRenderer) SetFragmentStep(step int) {
	r.fragmentStep = step
}

// SetMatchHeadingImageBox pads text headings vertically to match vector heading image height
// so transition animations keep identical slide geometry without coarse HalfBlock text.
func (r *MarkdownRenderer) SetMatchHeadingImageBox(match bool) {
	r.matchHeadingImageBox = match
}

// SetPlaceholderImages reserves exact layout space for inline images and falls back headings
// to box-matched text during cell-only transitions so all pixel-layer images fade in uniformly.
func (r *MarkdownRenderer) SetPlaceholderImages(enable bool) {
	r.placeholderImages = enable
}

// SetBlankHeadingImages reserves exact blank vertical space for vector heading images during
// fade transitions so headings do not flash as plain text right before fading in as vector images.
func (r *MarkdownRenderer) SetBlankHeadingImages(enable bool) {
	r.blankHeadingImages = enable
}

// SetFitHeadings specifies which 0-based headings in the slide carry Marp's <!-- fit --> directive.
func (r *MarkdownRenderer) SetFitHeadings(fits map[int]bool) {
	r.fitHeadings = fits
}

func fgAnsiHex(hex string) string {
	c, err := theme.ParseHexColor(hex)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", c.R, c.G, c.B)
}

func bgAnsiHex(hex string) string {
	c, err := theme.ParseHexColor(hex)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("\x1b[48;2;%d;%d;%dm", c.R, c.G, c.B)
}

func (r *MarkdownRenderer) baseFgHex() string {
	if r.activeFgHex != "" {
		return r.activeFgHex
	}
	if r.inHeading && r.palette.HeadingFg != "" {
		return r.palette.HeadingFg
	}
	return r.palette.Foreground
}

func (r *MarkdownRenderer) restoreAnsi() string {
	seq := "\x1b[0m"
	if r.activeBgHex != "" {
		seq += bgAnsiHex(r.activeBgHex)
	}
	seq += fgAnsiHex(r.baseFgHex())
	if r.inHeading {
		seq += "\x1b[1m"
	}
	return seq
}

// RenderNode renders an AST node and its children.
func (r *MarkdownRenderer) RenderNode(node ast.Node, source []byte) string {
	r.source = source
	r.fragmentSeen = 0
	r.headingIdx = 0
	r.subMode = false
	r.supMode = false
	var blocks []string

	for child := range node.Children() {
		rendered := r.renderBlock(child)
		if strings.TrimSpace(rendered) != "" {
			blocks = append(blocks, strings.TrimRight(rendered, "\n"))
		}
	}

	return strings.Join(blocks, "\n\n")
}

func (r *MarkdownRenderer) renderBlock(node ast.Node) string {
	switch n := node.(type) {
	case *ast.Heading:
		return r.renderHeading(n)
	case *ast.Paragraph:
		return r.renderParagraph(n)
	case *ast.CodeBlock:
		return r.renderCodeBlock(n)
	case *ast.Blockquote:
		return r.renderBlockquote(n)
	case *ast.List:
		return r.renderList(n)
	case *ast.ThematicBreak:
		return r.renderThematicBreak()
	case *extast.Table:
		return r.renderTable(n)
	case *ast.HTMLBlock:
		return r.renderHTMLBlock(n)
	default:
		return r.renderInlines(node)
	}
}

func (r *MarkdownRenderer) extractHeadingSpans(node ast.Node, bold bool) []HeadingSpan {
	var spans []HeadingSpan
	for child := range node.Children() {
		switch n := child.(type) {
		case *ast.Text:
			txt := sanitizeTerminalText(n.Value.Value(r.source))
			if n.SoftLineBreak() || n.HardLineBreak() {
				txt += " "
			}
			if txt != "" {
				spans = append(spans, HeadingSpan{Text: txt, Bold: bold})
			}
		case *ast.Strong:
			spans = append(spans, r.extractHeadingSpans(n, true)...)
		case *ast.Emphasis:
			spans = append(spans, r.extractHeadingSpans(n, bold)...)
		case *ast.CodeSpan:
			if txt := sanitizeTerminalText(n.Value.Value(r.source)); txt != "" {
				spans = append(spans, HeadingSpan{Text: txt, Bold: true})
			}
		default:
			spans = append(spans, r.extractHeadingSpans(child, bold)...)
		}
	}
	return spans
}

func (r *MarkdownRenderer) renderHeading(h *ast.Heading) string {
	idx := r.headingIdx
	r.headingIdx++
	isFit := r.fitHeadings != nil && r.fitHeadings[idx]

	r.inHeading = true
	text := r.renderInlines(h)
	r.inHeading = false

	headingColor := r.palette.HeadingFg
	if headingColor == "" {
		headingColor = r.palette.Foreground
	}
	if strings.HasPrefix(r.palette.Name, "default") && h.Level >= 2 && r.palette.Foreground != "" {
		headingColor = r.palette.Foreground
	}

	accentColor := r.palette.Primary
	if accentColor == "" {
		accentColor = headingColor
	}
	ruleColor := r.palette.TableBorder
	if ruleColor == "" {
		ruleColor = r.palette.Muted
	}

	centered := r.isLead || r.isUncover || isFit

	// During fade transitions, reserve blank layout space for headings that will fade in as vector images
	// so there is no abrupt text -> blank -> image flash.
	if r.blankHeadingImages && IsHeadingImageEnabled() && r.imgRenderer != nil && r.imgRenderer.IsOverlayProtocol() && (h.Level <= 3 || isFit) {
		if _, fullText := cleanHeadingSpans(r.extractHeadingSpans(h, false)); fullText != "" {
			targetH := headingCellHeight(h.Level, r.width, r.height)
			blank := formatOverlayBlock("\x1b[0m", 0, targetH)
			return r.decorateHeading(h.Level, blank, lipgloss.Width(text)+2, centered, accentColor, ruleColor)
		}
	}

	// When a pixel-layer graphics protocol (Sixel, Kitty/Ghostty, iTerm2) is active,
	// automatically render enlarged vector font headings for slide titles (H1-H3, or any <!-- fit --> heading)
	// with the same visual decorations as text headings (left accent bar, rules, lead bars, bold highlight).
	if !r.placeholderImages && r.imgRenderer != nil && r.imgRenderer.IsOverlayProtocol() && (h.Level <= 3 || isFit) {
		opts := HeadingImageOptions{
			Spans:       r.extractHeadingSpans(h, false),
			Level:       h.Level,
			MaxCellsW:   r.width,
			ContentH:    r.height,
			FgHex:       headingColor,
			AccentHex:   accentColor,
			BgHex:       r.palette.Background,
			Center:      centered,
			ShowLeftBar: !centered,
			Fit:         isFit,
		}
		if imgStr, boxCellsW, ok := RenderHeadingImageStyled(r.imgRenderer, opts); ok {
			return r.decorateHeading(h.Level, imgStr, boxCellsW, centered, accentColor, ruleColor)
		}
	}

	style := lipgloss.NewStyle().
		Foreground(lipgloss.Color(headingColor)).
		Bold(true)

	padHeadingBox := func(rendered string) string {
		if !r.matchHeadingImageBox || !IsHeadingImageEnabled() || (h.Level > 3 && !isFit) {
			return rendered
		}
		targetH := headingCellHeight(h.Level, r.width, r.height)
		curH := strings.Count(rendered, "\n") + 1
		if curH >= targetH {
			return rendered
		}
		topPad := (targetH - curH) / 2
		botPad := targetH - curH - topPad
		return strings.Repeat("\n", topPad) + rendered + strings.Repeat("\n", botPad)
	}

	if centered {
		rendered := style.Width(r.width).Align(lipgloss.Center).Render(text)
		return r.decorateHeading(h.Level, padHeadingBox(rendered), lipgloss.Width(text)+2, true, accentColor, ruleColor)
	}

	var prefixGlyph string
	switch h.Level {
	case 1:
		prefixGlyph = "██ "
	case 2:
		prefixGlyph = "▌ "
	default:
		prefixGlyph = "▍ "
	}
	prefix := lipgloss.NewStyle().
		Foreground(lipgloss.Color(accentColor)).
		Bold(true).
		Render(prefixGlyph)
	return r.decorateHeading(h.Level, padHeadingBox(prefix+style.Render(text)), 0, false, accentColor, ruleColor)
}

func (r *MarkdownRenderer) decorateHeading(level int, content string, barContentW int, centered bool, accentColor, ruleColor string) string {
	if centered {
		if level == 1 {
			barW := min(r.width, max(barContentW+8, 20))
			bar := lipgloss.NewStyle().
				Foreground(lipgloss.Color(accentColor)).
				Width(r.width).
				Align(lipgloss.Center).
				Render(strings.Repeat("━", barW))
			return bar + "\n" + content + "\n" + bar
		}
		return content
	}
	switch level {
	case 1:
		rule := lipgloss.NewStyle().
			Foreground(lipgloss.Color(accentColor)).
			Render(strings.Repeat("━", r.width))
		return content + "\n" + rule
	case 2:
		rule := lipgloss.NewStyle().
			Foreground(lipgloss.Color(ruleColor)).
			Render(strings.Repeat("─", r.width))
		return content + "\n" + rule
	default:
		return content
	}
}

func (r *MarkdownRenderer) extractParagraphRawText(p *ast.Paragraph) (string, bool) {
	var sb strings.Builder
	for child := range p.Children() {
		t, ok := child.(*ast.Text)
		if !ok {
			return "", false
		}
		sb.WriteString(t.Value.Value(r.source))
		if t.SoftLineBreak() || t.HardLineBreak() {
			sb.WriteByte('\n')
		}
	}
	return sb.String(), true
}

func (r *MarkdownRenderer) renderParagraph(p *ast.Paragraph) string {
	// Check for display math block ($$ ... $$)
	if rawText, onlyText := r.extractParagraphRawText(p); onlyText {
		if mathExpr, isMath := extractBlockMath(rawText); isMath {
			formatted := formatLatexMath(mathExpr)
			accent := r.palette.Primary
			if accent == "" {
				accent = r.baseFgHex()
			}
			mathStyle := lipgloss.NewStyle().
				Foreground(lipgloss.Color(accent)).
				Italic(true).
				Width(r.width).
				Align(lipgloss.Center)
			return mathStyle.Render(formatted)
		}
	}

	// Check whether the paragraph contains any inline image nodes.
	// Image escape sequences (Kitty/Sixel/iTerm2) and multi-row HalfBlock art must not be
	// passed through lipgloss Width() wrapping, which can corrupt escape streams or layout.
	hasImage := false
	for child := range p.Children() {
		if _, ok := child.(*ast.Image); ok {
			hasImage = true
			break
		}
	}

	style := lipgloss.NewStyle().
		Foreground(lipgloss.Color(r.baseFgHex())).
		Width(r.width)
	if r.isLead || r.isUncover {
		style = style.Align(lipgloss.Center)
	}

	if !hasImage {
		content := r.renderInlines(p)
		return style.Render(content)
	}

	var blocks []string
	var textBuf strings.Builder
	flushText := func() {
		txt := strings.TrimSpace(textBuf.String())
		textBuf.Reset()
		if txt != "" {
			blocks = append(blocks, style.Render(txt))
		}
	}

	for child := range p.Children() {
		if imgNode, ok := child.(*ast.Image); ok {
			flushText()
			blocks = append(blocks, r.renderImageBlock(imgNode, true))
		} else {
			textBuf.WriteString(r.renderInline(child))
		}
	}
	flushText()
	return strings.Join(blocks, "\n")
}

// parseMarpImageSize parses Marp image sizing directives (e.g. w:400, width:50%, h:300, height:40%)
// from an image's alt text and computes target cell bounds inside (slideW, slideH).
func parseMarpImageSize(alt string, slideW, slideH int) (int, int) {
	defaultH := 12
	if slideH > 0 {
		defaultH = max(6, int(math.Round(float64(slideH)*0.55)))
	}
	maxW := max(8, slideW)
	maxH := max(4, defaultH)

	targetW := maxW
	targetH := maxH
	hasExplicitW := false
	hasExplicitH := false

	for _, tok := range strings.Fields(alt) {
		lower := strings.ToLower(tok)
		var val string
		isW, isH := false, false
		switch {
		case strings.HasPrefix(lower, "w:"):
			isW = true
			val = lower[2:]
		case strings.HasPrefix(lower, "width:"):
			isW = true
			val = lower[6:]
		case strings.HasPrefix(lower, "h:"):
			isH = true
			val = lower[2:]
		case strings.HasPrefix(lower, "height:"):
			isH = true
			val = lower[7:]
		default:
			continue
		}

		if strings.HasSuffix(val, "%") {
			pct, err := strconv.ParseFloat(strings.TrimSuffix(val, "%"), 64)
			if err != nil || pct <= 0 {
				continue
			}
			if isW {
				targetW = min(maxW, max(4, int(math.Round(float64(maxW)*pct/100.0))))
				hasExplicitW = true
			} else if isH {
				baseH := maxH
				if slideH > 0 {
					baseH = slideH
				}
				targetH = min(baseH, max(3, int(math.Round(float64(baseH)*pct/100.0))))
				hasExplicitH = true
			}
		} else {
			px, err := strconv.ParseFloat(strings.TrimSuffix(val, "px"), 64)
			if err != nil || px <= 0 {
				continue
			}
			if isW {
				// Standard Marp slide canvas is 1280x720
				targetW = min(maxW, max(4, int(math.Round(float64(maxW)*px/1280.0))))
				hasExplicitW = true
			} else if isH {
				baseH := maxH
				if slideH > 0 {
					baseH = slideH
				}
				targetH = min(baseH, max(3, int(math.Round(float64(baseH)*px/720.0))))
				hasExplicitH = true
			}
		}
	}

	// If only height was specified, allow full slide width; if only width was specified, allow generous height.
	if hasExplicitH && !hasExplicitW {
		targetW = maxW
	}
	if hasExplicitW && !hasExplicitH && slideH > 0 {
		targetH = max(defaultH, int(math.Round(float64(slideH)*0.70)))
	}
	return targetW, targetH
}

func parseMarpImageAlign(alt string) string {
	for _, tok := range strings.Fields(alt) {
		switch strings.ToLower(tok) {
		case "left":
			return "left"
		case "center":
			return "center"
		case "right":
			return "right"
		}
	}
	return ""
}

func toImageFilter(spec parser.ImageFilterSpec) image.ImageFilter {
	return image.ImageFilter{
		Opacity:    spec.Opacity,
		Brightness: spec.Brightness,
		Blur:       spec.Blur,
		Contrast:   spec.Contrast,
		Grayscale:  spec.Grayscale,
		Sepia:      spec.Sepia,
		Invert:     spec.Invert,
		Saturate:   spec.Saturate,
		HueRotate:  spec.HueRotate,
	}
}

func (r *MarkdownRenderer) renderImageBlock(n *ast.Image, centerStandalone bool) string {
	url := n.Destination.Value(r.source)
	alt := strings.TrimSpace(r.renderInlines(n))

	if r.imgRenderer != nil {
		maxW, maxH := parseMarpImageSize(alt, r.width, r.height)
		if r.placeholderImages {
			_, usedH, err := r.imgRenderer.MeasureFittedCells(url, maxW, maxH)
			if err == nil && usedH > 0 {
				return formatOverlayBlock("\x1b[0m", 0, usedH)
			}
		}
		imgFilter := toImageFilter(parser.ParseImageFilterTokens(strings.Fields(alt)))
		rendered, usedW, usedH, err := r.imgRenderer.RenderFittedWithFilter(url, maxW, maxH, r.palette.Background, imgFilter)
		if err == nil && rendered != "" {
			align := parseMarpImageAlign(alt)
			leftCols := 0
			if usedW > 0 && usedW < r.width {
				switch align {
				case "left":
					leftCols = 0
				case "right":
					leftCols = r.width - usedW
				case "center":
					leftCols = (r.width - usedW) / 2
				default:
					if centerStandalone || r.isLead || r.isUncover || r.palette.CenterContent {
						leftCols = (r.width - usedW) / 2
					}
				}
			}

			if r.imgRenderer.IsOverlayProtocol() {
				return formatOverlayBlock(rendered, leftCols, usedH)
			}

			// HalfBlock multi-line art: indent each row for horizontal alignment
			if leftCols > 0 {
				pad := strings.Repeat(" ", leftCols)
				lines := strings.Split(rendered, "\n")
				for i, l := range lines {
					lines[i] = pad + l
				}
				return strings.Join(lines, "\n")
			}
			return rendered
		}
	}

	if alt == "" {
		alt = url
	}
	return fmt.Sprintf("[image: %s]", alt)
}

func (r *MarkdownRenderer) renderCodeBlock(n *ast.CodeBlock) string {
	lang, _ := n.Language(r.source)
	code := strings.ReplaceAll(n.Value.Str(r.source), "\t", "    ")
	return r.formatCodeBlock(code, strings.TrimSpace(lang))
}

// formatCodeBlock renders a flat, full-width Marp-authentic code block with solid background fill
// using chroma/v3's SplitTokensIntoLines iterator directly (no post-hoc ANSI reset patching).
func (r *MarkdownRenderer) formatCodeBlock(code, lang string) string {
	code = strings.TrimRight(code, "\r\n")

	blockW := r.width
	if blockW < 20 {
		blockW = 20
	}

	codeBgHex := r.palette.CodeBg
	if codeBgHex == "" {
		codeBgHex = "#455A64"
	}
	codeFgHex := r.palette.CodeFg
	if codeFgHex == "" {
		codeFgHex = "#F8F8F8"
	}

	bgSeq := bgAnsiHex(codeBgHex)
	fgSeq := fgAnsiHex(codeFgHex)

	styledLines := r.highlightCodeLines(code, lang, bgSeq, fgSeq)

	var outLines []string
	// Top padding line (solid code block background)
	outLines = append(outLines, bgSeq+fgSeq+strings.Repeat(" ", blockW)+"\x1b[0m")

	for _, line := range styledLines {
		visW := lipgloss.Width(line)
		padRight := max(0, blockW-4-visW)
		outLines = append(outLines, bgSeq+fgSeq+"  "+line+bgSeq+fgSeq+strings.Repeat(" ", padRight+2)+"\x1b[0m")
	}

	// Bottom padding line (solid code block background)
	outLines = append(outLines, bgSeq+fgSeq+strings.Repeat(" ", blockW)+"\x1b[0m")

	return strings.Join(outLines, "\n")
}

func (r *MarkdownRenderer) highlightCodeLines(code, lang, bgSeq, fgSeq string) (lines []string) {
	fallback := func() []string {
		raw := strings.Split(code, "\n")
		for i, l := range raw {
			raw[i] = strings.TrimRight(l, "\r")
		}
		return raw
	}

	if lang == "" {
		return fallback()
	}

	lexer := lexers.Get(lang)
	if lexer == nil {
		return fallback()
	}
	lexer = chroma.Coalesce(lexer)

	chromaTheme := r.palette.ChromaTheme
	if chromaTheme == "" {
		chromaTheme = "monokai"
	}
	style := styles.Get(chromaTheme)
	if style == nil {
		style = styles.Fallback
	}

	tokens, err := lexer.Tokenise(code)
	if err != nil {
		return fallback()
	}

	defer func() {
		if rec := recover(); rec != nil {
			lines = fallback()
		}
	}()

	for tokenLine := range chroma.SplitTokensIntoLines(tokens) {
		var sb strings.Builder
		for _, tok := range tokenLine {
			val := strings.TrimRight(tok.Value, "\r\n")
			if val == "" {
				continue
			}
			entry := style.Get(tok.Type)
			hasCustom := false
			if entry.Colour.IsSet() {
				sb.WriteString(fmt.Sprintf("\x1b[38;2;%d;%d;%dm", entry.Colour.Red(), entry.Colour.Green(), entry.Colour.Blue()))
				hasCustom = true
			}
			if entry.Bold == chroma.Yes {
				sb.WriteString("\x1b[1m")
				hasCustom = true
			}
			if entry.Italic == chroma.Yes {
				sb.WriteString("\x1b[3m")
				hasCustom = true
			}
			if entry.Underline == chroma.Yes {
				sb.WriteString("\x1b[4m")
				hasCustom = true
			}
			sb.WriteString(val)
			if hasCustom {
				sb.WriteString("\x1b[0m")
				sb.WriteString(bgSeq)
				sb.WriteString(fgSeq)
			}
		}
		lines = append(lines, sb.String())
	}
	if len(lines) == 0 {
		return fallback()
	}
	return lines
}

func (r *MarkdownRenderer) renderBlockquote(b *ast.Blockquote) string {
	savedW := r.width
	savedLead := r.isLead
	savedUncover := r.isUncover
	// Marp blockquotes are left-aligned even inside lead slides, and padded on both sides
	r.width = max(20, savedW-6)
	r.isLead = false
	r.isUncover = false

	var blocks []string
	for child := range b.Children() {
		rendered := r.renderBlock(child)
		if strings.TrimSpace(rendered) != "" {
			blocks = append(blocks, strings.TrimRight(rendered, "\n"))
		}
	}

	r.width = savedW
	r.isLead = savedLead
	r.isUncover = savedUncover

	content := strings.Join(blocks, "\n")
	lines := strings.Split(content, "\n")
	if len(lines) == 0 {
		return ""
	}

	isGaiaOrUncover := strings.HasPrefix(r.palette.Name, "gaia") || strings.HasPrefix(r.palette.Name, "uncover")
	var out []string

	if isGaiaOrUncover {
		// Marp Gaia / Uncover style: decorative “ at top-left and ” at bottom-right
		openQuote := lipgloss.NewStyle().
			Foreground(lipgloss.Color(r.palette.Muted)).
			Bold(true).
			Render("“ ")
		closeQuote := lipgloss.NewStyle().
			Foreground(lipgloss.Color(r.palette.Muted)).
			Bold(true).
			Render("”")

		for i, line := range lines {
			prefix := "   "
			if i == 0 {
				prefix = " " + openQuote
			}
			lineStyled := fgAnsiHex(r.palette.Foreground) + line + "\x1b[0m"
			if i == len(lines)-1 {
				lineW := lipgloss.Width(prefix) + lipgloss.Width(line)
				gap := r.width - lineW - 2
				if gap < 1 {
					gap = 1
				}
				out = append(out, prefix+lineStyled+strings.Repeat(" ", gap)+closeQuote)
			} else {
				out = append(out, prefix+lineStyled)
			}
		}
	} else {
		// Default GitHub style: vertical left border bar
		bar := lipgloss.NewStyle().
			Foreground(lipgloss.Color(r.palette.BlockquoteBorder)).
			Render("▎ ")
		for _, line := range lines {
			out = append(out, "  "+bar+fgAnsiHex(r.palette.Muted)+line+"\x1b[0m")
		}
	}

	return strings.Join(out, "\n")
}

func (r *MarkdownRenderer) renderList(l *ast.List) string {
	r.listDepth++
	defer func() { r.listDepth-- }()

	isFragment := l.Marker == '*' || l.Marker == ')'
	var renderedItems []string
	idx := l.Start
	if idx <= 0 {
		idx = 1
	}

	for child := range l.Children() {
		li, ok := child.(*ast.ListItem)
		if !ok {
			continue
		}

		bullet := "• "
		if l.IsOrdered() {
			bullet = fmt.Sprintf("%d. ", idx)
			idx++
		} else if r.listDepth == 2 {
			bullet = "◦ "
		} else if r.listDepth >= 3 {
			bullet = "▪ "
		}

		if isFragment {
			r.fragmentSeen++
			if r.fragmentStep >= 0 && r.fragmentSeen > r.fragmentStep {
				continue
			}
		}

		indent := strings.Repeat("  ", r.listDepth)
		bulletStyled := fgAnsiHex(r.palette.Foreground) + "\x1b[1m" + bullet + "\x1b[0m"
		prefixW := lipgloss.Width(indent) + lipgloss.Width(bullet)

		itemContent := r.renderListItem(li, max(16, r.width-prefixW))
		if status, ok := extension.TaskStatusOf(li); ok {
			if status != extension.TaskStatusActive {
				itemContent = fgAnsiHex(r.baseFgHex()) + "[x] " + r.restoreAnsi() + itemContent
			} else {
				itemContent = fgAnsiHex(r.palette.Muted) + "[ ] " + r.restoreAnsi() + itemContent
			}
		}
		itemLines := strings.Split(itemContent, "\n")

		var itemSb strings.Builder
		for i, line := range itemLines {
			if i == 0 {
				itemSb.WriteString(indent + bulletStyled + fgAnsiHex(r.palette.Foreground) + line + "\x1b[0m")
			} else {
				// Hanging indent for wrapped lines or nested lists
				if strings.HasPrefix(strings.TrimLeft(line, " "), "• ") ||
					strings.HasPrefix(strings.TrimLeft(line, " "), "◦ ") ||
					strings.HasPrefix(strings.TrimLeft(line, " "), "▪ ") {
					itemSb.WriteString(line)
				} else {
					itemSb.WriteString(indent + strings.Repeat(" ", lipgloss.Width(bullet)) + fgAnsiHex(r.palette.Foreground) + line + "\x1b[0m")
				}
			}
			if i+1 < len(itemLines) {
				itemSb.WriteString("\n")
			}
		}
		renderedItems = append(renderedItems, itemSb.String())
	}
	return strings.Join(renderedItems, "\n")
}

func (r *MarkdownRenderer) renderListItem(li *ast.ListItem, availW int) string {
	var parts []string
	wrapStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(r.palette.Foreground)).
		Width(availW)

	for child := range li.Children() {
		switch c := child.(type) {
		case *ast.Paragraph:
			inlines := r.renderInlines(c)
			parts = append(parts, wrapStyle.Render(inlines))
		case *ast.List:
			parts = append(parts, r.renderList(c))
		default:
			parts = append(parts, r.renderBlock(c))
		}
	}
	return strings.Join(parts, "\n")
}

func (r *MarkdownRenderer) renderThematicBreak() string {
	rule := strings.Repeat("─", r.width)
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(r.palette.TableBorder)).
		Render(rule)
}

func (r *MarkdownRenderer) renderTable(t *extast.Table) string {
	var alignments []extast.Alignment
	var headers []string
	var rawRows [][]ast.Node

	reinjectCellStyle := func(text, bgHex, fgHex string, bold bool) string {
		reinject := "\x1b[0m" + bgAnsiHex(bgHex) + fgAnsiHex(fgHex)
		if bold {
			reinject += "\x1b[1m"
		}
		fixed := strings.ReplaceAll(text, "\x1b[0m", reinject)
		return strings.ReplaceAll(fixed, "\x1b[m", reinject)
	}

	collectRow := func(tr *extast.TableRow) {
		var rowNodes []ast.Node
		for cell := range tr.Children() {
			rowNodes = append(rowNodes, cell)
		}
		rawRows = append(rawRows, rowNodes)
	}

	collectHeaderCells := func(container ast.Node) {
		for cell := range container.Children() {
			if tc, ok := cell.(*extast.TableCell); ok {
				alignments = append(alignments, tc.Alignment)
			} else {
				alignments = append(alignments, extast.AlignNone)
			}
			headers = append(headers, reinjectCellStyle(r.renderInlines(cell), r.palette.TableHeaderBg, r.palette.TableHeaderFg, true))
		}
	}

	for child := range t.Children() {
		switch node := child.(type) {
		case *extast.TableHeader:
			r.activeBgHex = r.palette.TableHeaderBg
			r.activeFgHex = r.palette.TableHeaderFg
			hasRowChild := false
			for hChild := range node.Children() {
				if hr, ok := hChild.(*extast.TableRow); ok {
					hasRowChild = true
					collectHeaderCells(hr)
				}
			}
			if !hasRowChild {
				collectHeaderCells(node)
			}
			r.activeBgHex = ""
			r.activeFgHex = ""
		case *extast.TableBody:
			for bChild := range node.Children() {
				if tr, ok := bChild.(*extast.TableRow); ok {
					collectRow(tr)
				}
			}
		case *extast.TableRow:
			collectRow(node)
		}
	}

	numCols := len(headers)
	for _, rNodes := range rawRows {
		if len(rNodes) > numCols {
			numCols = len(rNodes)
		}
	}
	if numCols == 0 {
		return ""
	}
	for len(alignments) < numCols {
		alignments = append(alignments, extast.AlignNone)
	}

	// Render body rows with their respective stripe background active
	var rows [][]string
	for rowIdx, rNodes := range rawRows {
		rowBg := r.palette.TableOddBg // Marp CSS: tbody > tr:nth-child(odd) is 1st, 3rd, 5th row (rowIdx 0, 2, 4)
		if rowIdx%2 == 1 {
			rowBg = r.palette.TableEvenBg
		}
		r.activeBgHex = rowBg
		r.activeFgHex = r.palette.Foreground

		row := make([]string, numCols)
		for colIdx := 0; colIdx < numCols; colIdx++ {
			if colIdx < len(rNodes) {
				row[colIdx] = reinjectCellStyle(r.renderInlines(rNodes[colIdx]), rowBg, r.palette.Foreground, false)
			}
		}
		rows = append(rows, row)
	}
	r.activeBgHex = ""
	r.activeFgHex = ""

	tbl := table.New().
		Border(lipgloss.NormalBorder()).
		BorderStyle(lipgloss.NewStyle().Foreground(lipgloss.Color(r.palette.TableBorder))).
		BorderRow(false).
		Width(r.width).
		Wrap(true).
		StyleFunc(func(row, col int) lipgloss.Style {
			s := lipgloss.NewStyle().Padding(0, 1)
			if col >= 0 && col < len(alignments) {
				switch alignments[col] {
				case extast.AlignCenter:
					s = s.Align(lipgloss.Center)
				case extast.AlignRight:
					s = s.Align(lipgloss.Right)
				default:
					s = s.Align(lipgloss.Left)
				}
			}
			if row == table.HeaderRow {
				return s.
					Foreground(lipgloss.Color(r.palette.TableHeaderFg)).
					Background(lipgloss.Color(r.palette.TableHeaderBg)).
					Bold(true)
			}
			rowBg := r.palette.TableOddBg
			if row%2 == 1 {
				rowBg = r.palette.TableEvenBg
			}
			return s.
				Foreground(lipgloss.Color(r.palette.Foreground)).
				Background(lipgloss.Color(rowBg))
		})

	if len(headers) > 0 {
		for len(headers) < numCols {
			headers = append(headers, "")
		}
		tbl = tbl.Headers(headers...)
	}
	tbl = tbl.Rows(rows...)

	return tbl.Render()
}

func (r *MarkdownRenderer) renderInlines(node ast.Node) string {
	var sb strings.Builder
	for child := range node.Children() {
		sb.WriteString(r.renderInline(child))
	}
	return sb.String()
}

func (r *MarkdownRenderer) renderInline(node ast.Node) string {
	switch n := node.(type) {
	case *ast.Text:
		txt := sanitizeTerminalText(n.Value.Value(r.source))
		if r.supMode {
			txt = toSuperscript(txt)
		} else if r.subMode {
			txt = toSubscript(txt)
		} else if strings.Contains(txt, "$") {
			accent := r.palette.Primary
			if accent == "" {
				accent = r.baseFgHex()
			}
			txt = renderInlineMathInText(txt, fgAnsiHex(accent)+"\x1b[3m", r.restoreAnsi())
		}
		if n.HardLineBreak() || n.SoftLineBreak() {
			txt += "\n"
		}
		return txt

	case *ast.Strong:
		content := r.renderInlines(n)
		// Bold: in Marp, bold inside headings uses highlight color, while body bold uses foreground color
		boldColor := r.baseFgHex()
		if r.inHeading {
			boldColor = r.palette.Primary
		}
		return fgAnsiHex(boldColor) + "\x1b[1m" + content + r.restoreAnsi()

	case *ast.Emphasis:
		content := r.renderInlines(n)
		// Italic
		return "\x1b[3m" + content + r.restoreAnsi()

	case *ast.CodeSpan:
		codeStr := n.Value.Value(r.source)
		bgHex := r.palette.InlineCodeBg
		if bgHex == "" {
			bgHex = r.palette.CodeBg
		}
		fgHex := r.palette.InlineCodeFg
		if fgHex == "" {
			fgHex = r.palette.Secondary
		}
		return bgAnsiHex(bgHex) + fgAnsiHex(fgHex) + " " + codeStr + " " + r.restoreAnsi()

	case *ast.Link:
		text := r.renderInlines(n)
		url := n.Destination.Value(r.source)
		if text == "" {
			text = url
		}
		return fgAnsiHex(r.palette.Primary) + "\x1b[4m" + text + r.restoreAnsi()

	case *ast.AutoLink:
		url := n.Destination.Value(r.source)
		if url == "" {
			url = n.Label.Value(r.source)
		}
		return fgAnsiHex(r.palette.Primary) + "\x1b[4m" + url + r.restoreAnsi()

	case *ast.Image:
		return "\n" + r.renderImageBlock(n, false) + "\n"

	case *extast.Strikethrough:
		content := r.renderInlines(n)
		return "\x1b[9m" + content + r.restoreAnsi()

	case *ast.RawHTML:
		return r.renderRawHTMLTag(n.Value.Value(r.source))

	default:
		return r.renderInlines(node)
	}
}

func (r *MarkdownRenderer) renderHTMLBlock(n *ast.HTMLBlock) string {
	raw := strings.TrimSpace(n.Value.Str(r.source))
	if raw == "" {
		return ""
	}
	lower := strings.ToLower(raw)
	// Ignore <style> or <script> blocks entirely
	if strings.HasPrefix(lower, "<style") || strings.HasPrefix(lower, "<script") || strings.HasPrefix(lower, "<!--") {
		return ""
	}
	if lower == "<hr>" || lower == "<hr/>" || lower == "<hr />" {
		return r.renderThematicBreak()
	}

	// Detect explicit center alignment (e.g. <center> or style="text-align: center")
	centered := r.isLead || r.isUncover ||
		strings.Contains(lower, "<center") ||
		strings.Contains(lower, "text-align:center") ||
		strings.Contains(lower, "text-align: center")

	rendered := r.renderHTMLFragment(raw)
	if strings.TrimSpace(rendered) == "" {
		return ""
	}
	style := lipgloss.NewStyle().
		Foreground(lipgloss.Color(r.baseFgHex())).
		Width(r.width)
	if centered {
		style = style.Align(lipgloss.Center)
	}
	return style.Render(rendered)
}

// renderHTMLFragment processes a raw HTML snippet by converting supported inline tags to ANSI styles
// and rendering inner text/math cleanly.
func (r *MarkdownRenderer) renderHTMLFragment(raw string) string {
	var sb strings.Builder
	i := 0
	n := len(raw)
	for i < n {
		if raw[i] == '<' {
			end := strings.IndexByte(raw[i:], '>')
			if end != -1 {
				tag := raw[i : i+end+1]
				sb.WriteString(r.renderRawHTMLTag(tag))
				i += end + 1
				continue
			}
		}
		next := strings.IndexByte(raw[i:], '<')
		var seg string
		if next == -1 {
			seg = raw[i:]
			i = n
		} else {
			seg = raw[i : i+next]
			i += next
		}
		seg = sanitizeTerminalText(seg)
		if r.supMode {
			seg = toSuperscript(seg)
		} else if r.subMode {
			seg = toSubscript(seg)
		} else if strings.Contains(seg, "$") {
			accent := r.palette.Primary
			if accent == "" {
				accent = r.baseFgHex()
			}
			seg = renderInlineMathInText(seg, fgAnsiHex(accent)+"\x1b[3m", r.restoreAnsi())
		}
		sb.WriteString(seg)
	}
	return strings.TrimSpace(sb.String())
}

// renderRawHTMLTag converts common HTML tags used in Marp slides into ANSI escape sequences.
func (r *MarkdownRenderer) renderRawHTMLTag(rawTag string) string {
	tag := strings.TrimSpace(rawTag)
	if !strings.HasPrefix(tag, "<") || !strings.HasSuffix(tag, ">") {
		return ""
	}
	inner := strings.TrimSpace(tag[1 : len(tag)-1])
	if inner == "" || strings.HasPrefix(inner, "!--") {
		return ""
	}
	isClose := strings.HasPrefix(inner, "/")
	if isClose {
		inner = strings.TrimSpace(inner[1:])
	}
	inner = strings.TrimSuffix(inner, "/")
	inner = strings.TrimSpace(inner)

	name := inner
	attrs := ""
	if sp := strings.IndexAny(inner, " \t\r\n"); sp != -1 {
		name = inner[:sp]
		attrs = inner[sp+1:]
	}
	name = strings.ToLower(strings.TrimSpace(name))

	if isClose {
		switch name {
		case "sup":
			r.supMode = false
			return ""
		case "sub":
			r.subMode = false
			return ""
		case "b", "strong", "i", "em", "u", "ins", "s", "del", "strike", "mark", "code", "kbd", "span", "font":
			return r.restoreAnsi()
		case "p", "div", "li":
			return "\n"
		default:
			return ""
		}
	}

	switch name {
	case "br":
		return "\n"
	case "hr":
		return "\n" + r.renderThematicBreak() + "\n"
	case "b", "strong":
		return "\x1b[1m"
	case "i", "em":
		return "\x1b[3m"
	case "u", "ins":
		return "\x1b[4m"
	case "s", "del", "strike":
		return "\x1b[9m"
	case "sup":
		r.supMode = true
		return ""
	case "sub":
		r.subMode = true
		return ""
	case "mark":
		// High-contrast highlight badge
		if r.palette.IsDark {
			return bgAnsiHex("#FACC15") + fgAnsiHex("#111827")
		}
		return bgAnsiHex("#FEF08A") + fgAnsiHex("#1F2937")
	case "code", "kbd":
		bgHex := r.palette.InlineCodeBg
		if bgHex == "" {
			bgHex = r.palette.CodeBg
		}
		fgHex := r.palette.InlineCodeFg
		if fgHex == "" {
			fgHex = r.palette.Secondary
		}
		return bgAnsiHex(bgHex) + fgAnsiHex(fgHex)
	case "span", "font", "div", "p":
		return parseInlineHTMLStyleANSI(attrs)
	default:
		return ""
	}
}

var namedCSSColors = map[string]string{
	"black": "#000000", "white": "#FFFFFF", "red": "#EF4444", "green": "#22C55E",
	"blue": "#3B82F6", "yellow": "#EAB308", "orange": "#F97316", "purple": "#A855F7",
	"pink": "#EC4899", "cyan": "#06B6D4", "magenta": "#D946EF", "gray": "#6B7280",
	"grey": "#6B7280", "silver": "#CBD5E1", "gold": "#F59E0B", "coral": "#FF7F50",
	"tomato": "#FF6347", "teal": "#14B8A6", "indigo": "#6366F1", "crimson": "#DC143C",
	"lime": "#84CC16", "navy": "#1E3A8A", "maroon": "#800000", "olive": "#808000",
	"aqua": "#00FFFF", "skyblue": "#38BDF8", "violet": "#8B5CF6", "brown": "#A16207",
}

func resolveCSSColorHex(raw string) string {
	s := strings.TrimSpace(strings.Trim(raw, `"'`))
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "#") {
		h := s[1:]
		if len(h) == 3 {
			return fmt.Sprintf("#%c%c%c%c%c%c", h[0], h[0], h[1], h[1], h[2], h[2])
		}
		if len(h) == 6 {
			return "#" + h
		}
	}
	if hex, ok := namedCSSColors[strings.ToLower(s)]; ok {
		return hex
	}
	return ""
}

func parseInlineHTMLStyleANSI(attrs string) string {
	if strings.TrimSpace(attrs) == "" {
		return ""
	}
	var seq strings.Builder
	lower := strings.ToLower(attrs)

	// <font color="...">
	if idx := strings.Index(lower, "color="); idx != -1 {
		val := extractHTMLAttrValue(attrs[idx+len("color="):])
		if hex := resolveCSSColorHex(val); hex != "" {
			seq.WriteString(fgAnsiHex(hex))
		}
	}

	// style="color: ...; background-color: ...; font-weight: bold"
	if idx := strings.Index(lower, "style="); idx != -1 {
		styleVal := extractHTMLAttrValue(attrs[idx+len("style="):])
		for _, decl := range strings.Split(styleVal, ";") {
			colon := strings.IndexByte(decl, ':')
			if colon <= 0 {
				continue
			}
			prop := strings.ToLower(strings.TrimSpace(decl[:colon]))
			val := strings.TrimSpace(decl[colon+1:])
			switch prop {
			case "color":
				if hex := resolveCSSColorHex(val); hex != "" {
					seq.WriteString(fgAnsiHex(hex))
				}
			case "background", "background-color":
				if hex := resolveCSSColorHex(val); hex != "" {
					seq.WriteString(bgAnsiHex(hex))
				}
			case "font-weight":
				if strings.EqualFold(val, "bold") || val >= "600" {
					seq.WriteString("\x1b[1m")
				}
			case "font-style":
				if strings.EqualFold(val, "italic") {
					seq.WriteString("\x1b[3m")
				}
			case "text-decoration":
				vLower := strings.ToLower(val)
				if strings.Contains(vLower, "underline") {
					seq.WriteString("\x1b[4m")
				}
				if strings.Contains(vLower, "line-through") {
					seq.WriteString("\x1b[9m")
				}
			}
		}
	}

	return seq.String()
}

func extractHTMLAttrValue(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if s[0] == '"' || s[0] == '\'' {
		quote := s[0]
		if end := strings.IndexByte(s[1:], quote); end != -1 {
			return s[1 : 1+end]
		}
		return s[1:]
	}
	if sp := strings.IndexAny(s, " \t\r\n"); sp != -1 {
		return s[:sp]
	}
	return s
}

var inlineMDParser = goldmarkparser.New(
	goldmarkparser.WithExtensions(
		extension.NewGFMParser(),
		extension.NewTypographerParser(),
	),
)

// RenderInlineMarkdown renders a short single-line Markdown snippet (such as Marp header/footer)
// with inline formatting (**bold**, *italic*, `code`, ~~strike~~, links, inline math, HTML tags).
func RenderInlineMarkdown(text string, pal theme.Palette, baseFgHex string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	src := []byte(text)
	doc := inlineMDParser.Parse(src)
	r := NewMarkdownRenderer(pal, nil, 256, false)
	r.source = src
	r.activeFgHex = baseFgHex

	var parts []string
	for child := range doc.Children() {
		rendered := r.renderInlines(child)
		rendered = strings.ReplaceAll(rendered, "\n", " ")
		if strings.TrimSpace(rendered) != "" {
			parts = append(parts, rendered)
		}
	}
	if len(parts) == 0 {
		return fgAnsiHex(baseFgHex) + text + "\x1b[0m"
	}
	return fgAnsiHex(baseFgHex) + strings.Join(parts, " ") + "\x1b[0m"
}

func sanitizeTerminalText(s string) string {
	// Strip Unicode Variation Selectors (U+FE0E, U+FE0F) so that grapheme width
	// and terminal cell width always match 100%.
	s = strings.ReplaceAll(s, "\uFE0F", "")
	s = strings.ReplaceAll(s, "\uFE0E", "")
	return s
}
