package renderer

import (
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/quick"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/sweetfish329/marp-tui/internal/image"
	"github.com/sweetfish329/marp-tui/internal/theme"
	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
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
	var blocks []string

	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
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
	case *ast.FencedCodeBlock:
		return r.renderFencedCodeBlock(n)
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
	default:
		return r.renderInlines(node)
	}
}

func (r *MarkdownRenderer) extractHeadingSpans(node ast.Node, bold bool) []HeadingSpan {
	var spans []HeadingSpan
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		switch n := child.(type) {
		case *ast.Text:
			txt := sanitizeTerminalText(string(n.Segment.Value(r.source)))
			if n.SoftLineBreak() || n.HardLineBreak() {
				txt += " "
			}
			if txt != "" {
				spans = append(spans, HeadingSpan{Text: txt, Bold: bold})
			}
		case *ast.String:
			if txt := sanitizeTerminalText(string(n.Value)); txt != "" {
				spans = append(spans, HeadingSpan{Text: txt, Bold: bold})
			}
		case *ast.Emphasis:
			spans = append(spans, r.extractHeadingSpans(n, bold || n.Level == 2)...)
		case *ast.CodeSpan:
			var buf bytes.Buffer
			for c := n.FirstChild(); c != nil; c = c.NextSibling() {
				if t, ok := c.(*ast.Text); ok {
					buf.Write(t.Segment.Value(r.source))
				} else if s, ok := c.(*ast.String); ok {
					buf.Write(s.Value)
				}
			}
			if txt := sanitizeTerminalText(buf.String()); txt != "" {
				spans = append(spans, HeadingSpan{Text: txt, Bold: true})
			}
		default:
			spans = append(spans, r.extractHeadingSpans(child, bold)...)
		}
	}
	return spans
}

func (r *MarkdownRenderer) renderHeading(h *ast.Heading) string {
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

	centered := r.isLead || r.isUncover

	// When a pixel-layer graphics protocol (Sixel, Kitty/Ghostty, iTerm2) is active,
	// automatically render enlarged vector font headings for slide titles (H1-H3)
	// with the same visual decorations as text headings (left accent bar, rules, lead bars, bold highlight).
	if r.imgRenderer != nil && r.imgRenderer.IsOverlayProtocol() && h.Level <= 3 {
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
		}
		if imgStr, boxCellsW, ok := RenderHeadingImageStyled(r.imgRenderer, opts); ok {
			return r.decorateHeading(h.Level, imgStr, boxCellsW, centered, accentColor, ruleColor)
		}
	}

	style := lipgloss.NewStyle().
		Foreground(lipgloss.Color(headingColor)).
		Bold(true)

	padHeadingBox := func(rendered string) string {
		if !r.matchHeadingImageBox || !IsHeadingImageEnabled() || h.Level > 3 {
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
		return r.decorateHeading(h.Level, padHeadingBox(rendered), visualWidth(text)+2, true, accentColor, ruleColor)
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

func (r *MarkdownRenderer) renderParagraph(p *ast.Paragraph) string {
	// Check whether the paragraph contains any inline image nodes.
	// Image escape sequences (Kitty/Sixel/iTerm2) and multi-row HalfBlock art must not be
	// passed through lipgloss Width() wrapping, which can corrupt escape streams or layout.
	hasImage := false
	for child := p.FirstChild(); child != nil; child = child.NextSibling() {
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

	for child := p.FirstChild(); child != nil; child = child.NextSibling() {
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

func (r *MarkdownRenderer) renderImageBlock(n *ast.Image, centerStandalone bool) string {
	url := string(n.Destination)
	alt := strings.TrimSpace(r.renderInlines(n))

	if r.imgRenderer != nil {
		maxW, maxH := parseMarpImageSize(alt, r.width, r.height)
		rendered, usedW, usedH, err := r.imgRenderer.RenderFitted(url, maxW, maxH, r.palette.Background)
		if err == nil && rendered != "" {
			leftCols := 0
			if (centerStandalone || r.isLead || r.isUncover || r.palette.CenterContent) && usedW > 0 && usedW < r.width {
				leftCols = (r.width - usedW) / 2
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

func (r *MarkdownRenderer) extractBlockLines(n ast.Node) string {
	var codeBuf bytes.Buffer
	l := n.Lines().Len()
	for i := 0; i < l; i++ {
		line := n.Lines().At(i)
		codeBuf.Write(line.Value(r.source))
	}
	return strings.ReplaceAll(codeBuf.String(), "\t", "    ")
}

func (r *MarkdownRenderer) renderFencedCodeBlock(n *ast.FencedCodeBlock) string {
	lang := strings.TrimSpace(string(n.Language(r.source)))
	return r.formatCodeBlock(r.extractBlockLines(n), lang)
}

func (r *MarkdownRenderer) renderCodeBlock(n *ast.CodeBlock) string {
	return r.formatCodeBlock(r.extractBlockLines(n), "")
}

// formatCodeBlock renders a flat, full-width Marp-authentic code block with solid background fill.
func (r *MarkdownRenderer) formatCodeBlock(code, lang string) string {
	code = strings.TrimRight(code, "\r\n")

	var highlighted bytes.Buffer
	chromaTheme := r.palette.ChromaTheme
	if chromaTheme == "" {
		chromaTheme = "monokai"
	}
	if lang != "" {
		_ = quick.Highlight(&highlighted, code, lang, "terminal16m", chromaTheme)
	}
	highlightedCode := strings.TrimRight(highlighted.String(), "\r\n")
	if highlightedCode == "" {
		highlightedCode = code
	}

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
	reinject := "\x1b[0m" + bgSeq + fgSeq

	rawLines := strings.Split(highlightedCode, "\n")
	var outLines []string

	// Top padding line (solid code block background)
	outLines = append(outLines, bgSeq+fgSeq+strings.Repeat(" ", blockW)+"\x1b[0m")

	for _, rawLine := range rawLines {
		rawLine = strings.TrimRight(rawLine, "\r")
		visW := lipgloss.Width(rawLine)
		padRight := blockW - 4 - visW
		if padRight < 0 {
			padRight = 0
		}

		// Ensure any Chroma resets inside the line immediately restore code block bg & fg
		fixed := strings.ReplaceAll(rawLine, "\x1b[0m", reinject)
		fixed = strings.ReplaceAll(fixed, "\x1b[m", reinject)
		fixed = strings.ReplaceAll(fixed, "\x1b[49m", bgSeq)
		fixed = strings.ReplaceAll(fixed, "\x1b[39m", fgSeq)

		lineStr := bgSeq + fgSeq + "  " + fixed + bgSeq + fgSeq + strings.Repeat(" ", padRight+2) + "\x1b[0m"
		outLines = append(outLines, lineStr)
	}

	// Bottom padding line (solid code block background)
	outLines = append(outLines, bgSeq+fgSeq+strings.Repeat(" ", blockW)+"\x1b[0m")

	return strings.Join(outLines, "\n")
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
	for child := b.FirstChild(); child != nil; child = child.NextSibling() {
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

	for child := l.FirstChild(); child != nil; child = child.NextSibling() {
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

	for child := li.FirstChild(); child != nil; child = child.NextSibling() {
		switch c := child.(type) {
		case *ast.Paragraph, *ast.TextBlock:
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

	for child := t.FirstChild(); child != nil; child = child.NextSibling() {
		if th, ok := child.(*extast.TableHeader); ok {
			r.activeBgHex = r.palette.TableHeaderBg
			r.activeFgHex = r.palette.TableHeaderFg
			for cell := th.FirstChild(); cell != nil; cell = cell.NextSibling() {
				if tc, ok := cell.(*extast.TableCell); ok {
					alignments = append(alignments, tc.Alignment)
				} else {
					alignments = append(alignments, extast.AlignNone)
				}
				headers = append(headers, reinjectCellStyle(r.renderInlines(cell), r.palette.TableHeaderBg, r.palette.TableHeaderFg, true))
			}
			r.activeBgHex = ""
			r.activeFgHex = ""
		} else if tr, ok := child.(*extast.TableRow); ok {
			var rowNodes []ast.Node
			for cell := tr.FirstChild(); cell != nil; cell = cell.NextSibling() {
				rowNodes = append(rowNodes, cell)
			}
			rawRows = append(rawRows, rowNodes)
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
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		sb.WriteString(r.renderInline(child))
	}
	return sb.String()
}

func (r *MarkdownRenderer) renderInline(node ast.Node) string {
	switch n := node.(type) {
	case *ast.Text:
		segment := n.Segment
		txt := sanitizeTerminalText(string(segment.Value(r.source)))
		if n.HardLineBreak() || n.SoftLineBreak() {
			txt += "\n"
		}
		return txt

	case *ast.String:
		return sanitizeTerminalText(string(n.Value))

	case *ast.Emphasis:
		content := r.renderInlines(n)
		if n.Level == 2 {
			// Bold: in Marp, bold inside headings uses highlight color, while body bold uses foreground color
			boldColor := r.baseFgHex()
			if r.inHeading {
				boldColor = r.palette.Primary
			}
			return fgAnsiHex(boldColor) + "\x1b[1m" + content + r.restoreAnsi()
		}
		// Italic
		return "\x1b[3m" + content + r.restoreAnsi()

	case *ast.CodeSpan:
		var codeBuf bytes.Buffer
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			if t, ok := c.(*ast.Text); ok {
				codeBuf.Write(t.Segment.Value(r.source))
			} else if s, ok := c.(*ast.String); ok {
				codeBuf.Write(s.Value)
			}
		}
		bgHex := r.palette.InlineCodeBg
		if bgHex == "" {
			bgHex = r.palette.CodeBg
		}
		fgHex := r.palette.InlineCodeFg
		if fgHex == "" {
			fgHex = r.palette.Secondary
		}
		return bgAnsiHex(bgHex) + fgAnsiHex(fgHex) + " " + codeBuf.String() + " " + r.restoreAnsi()

	case *ast.Link:
		text := r.renderInlines(n)
		url := string(n.Destination)
		if text == "" {
			text = url
		}
		return fgAnsiHex(r.palette.Primary) + "\x1b[4m" + text + r.restoreAnsi()

	case *ast.AutoLink:
		url := string(n.URL(r.source))
		return fgAnsiHex(r.palette.Primary) + "\x1b[4m" + url + r.restoreAnsi()

	case *ast.Image:
		return "\n" + r.renderImageBlock(n, false) + "\n"

	case *extast.TaskCheckBox:
		if n.IsChecked {
			return fgAnsiHex(r.baseFgHex()) + "[x] " + r.restoreAnsi()
		}
		return fgAnsiHex(r.palette.Muted) + "[ ] " + r.restoreAnsi()

	case *extast.Strikethrough:
		content := r.renderInlines(n)
		return "\x1b[9m" + content + r.restoreAnsi()

	default:
		return r.renderInlines(node)
	}
}

func sanitizeTerminalText(s string) string {
	// Strip Unicode Variation Selectors (U+FE0E, U+FE0F) so that grapheme width
	// and terminal cell width always match 100%.
	s = strings.ReplaceAll(s, "\uFE0F", "")
	s = strings.ReplaceAll(s, "\uFE0E", "")
	return s
}

// visualWidth returns the rendered cell width of s in modern terminals.
func visualWidth(s string) int {
	return lipgloss.Width(s)
}
