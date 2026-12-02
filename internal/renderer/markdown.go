package renderer

import (
	"bytes"
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/quick"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/charmbracelet/x/ansi"
	"github.com/sweetfish329/marp-tui/internal/image"
	"github.com/sweetfish329/marp-tui/internal/theme"
	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
)

func init() {
	// Register authentic Marp highlight.js (Sunburst / Gaia) syntax style matching VSCode Marp HTML output
	styles.Register(chroma.MustNewStyle("marp-hljs", chroma.StyleEntries{
		chroma.Text:                "#f8f8f8",
		chroma.Comment:             "italic #aeaeae",
		chroma.CommentSingle:       "italic #aeaeae",
		chroma.CommentMultiline:    "italic #aeaeae",
		chroma.Keyword:             "#e28964",
		chroma.KeywordDeclaration:  "#e28964",
		chroma.KeywordNamespace:    "#e28964",
		chroma.KeywordType:         "#e28964",
		chroma.Operator:            "#f8f8f8",
		chroma.Punctuation:         "#f8f8f8",
		chroma.Name:                "#f8f8f8",
		chroma.NameFunction:        "#89bdff",
		chroma.NameClass:           "#89bdff",
		chroma.NameBuiltin:         "#89bdff",
		chroma.NameVariable:        "#3e87e3",
		chroma.NameTag:             "#89bdff",
		chroma.NameAttribute:       "#cda869",
		chroma.LiteralString:         "#65b042",
		chroma.LiteralStringInterpol: "#daefa3",
		chroma.LiteralNumber:         "#3387cc",
		chroma.GenericInserted:     "#65b042",
		chroma.GenericDeleted:      "#e28964",
	}))
}

// MarkdownRenderer converts a parsed Goldmark AST into styled terminal output matching Marp Core.
type MarkdownRenderer struct {
	palette     theme.Palette
	imgRenderer *image.ImageRenderer
	width       int
	isLead      bool
	isUncover   bool
	inHeading   bool
	activeBgHex string
	activeFgHex string
	source      []byte
	listDepth   int
}

// NewMarkdownRenderer creates a new renderer with the given palette and content width.
func NewMarkdownRenderer(pal theme.Palette, imgRenderer *image.ImageRenderer, width int, isLead bool) *MarkdownRenderer {
	if width < 20 {
		width = 20
	}
	isUncover := strings.HasPrefix(strings.ToLower(pal.Name), "uncover")
	return &MarkdownRenderer{
		palette:     pal,
		imgRenderer: imgRenderer,
		width:       width,
		isLead:      isLead,
		isUncover:   isUncover,
	}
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

	// When a pixel-layer graphics protocol (Sixel, Kitty/Ghostty, iTerm2) is active,
	// automatically render enlarged vector font headings for slide titles (H1 and H2).
	// On character-cell terminals (HalfBlock), fall back cleanly to crisp Lip Gloss text.
	if r.imgRenderer != nil && r.imgRenderer.IsOverlayProtocol() && h.Level <= 2 {
		centered := r.isLead || r.isUncover
		if imgStr, ok := RenderHeadingImage(r.imgRenderer, text, h.Level, r.width, headingColor, r.palette.Background, centered); ok {
			if !centered && h.Level == 2 {
				rule := lipgloss.NewStyle().
					Foreground(lipgloss.Color(ruleColor)).
					Render(strings.Repeat("─", r.width))
				return imgStr + "\n" + rule
			}
			return imgStr
		}
	}

	style := lipgloss.NewStyle().
		Foreground(lipgloss.Color(headingColor)).
		Bold(true)

	if r.isLead || r.isUncover {
		centeredStyle := style.Width(r.width).Align(lipgloss.Center)
		rendered := centeredStyle.Render(text)
		if h.Level == 1 {
			textW := visualWidth(text)
			barW := min(r.width, max(textW+10, 20))
			bar := lipgloss.NewStyle().
				Foreground(lipgloss.Color(accentColor)).
				Width(r.width).
				Align(lipgloss.Center).
				Render(strings.Repeat("━", barW))
			return bar + "\n" + rendered + "\n" + bar
		}
		return rendered
	}

	switch h.Level {
	case 1:
		prefix := lipgloss.NewStyle().
			Foreground(lipgloss.Color(accentColor)).
			Bold(true).
			Render("██ ")
		rendered := prefix + style.Render(text)
		rule := lipgloss.NewStyle().
			Foreground(lipgloss.Color(accentColor)).
			Render(strings.Repeat("━", r.width))
		return rendered + "\n" + rule
	case 2:
		prefix := lipgloss.NewStyle().
			Foreground(lipgloss.Color(accentColor)).
			Bold(true).
			Render("▌ ")
		rendered := prefix + style.Render(text)
		rule := lipgloss.NewStyle().
			Foreground(lipgloss.Color(ruleColor)).
			Render(strings.Repeat("─", r.width))
		return rendered + "\n" + rule
	default:
		prefix := lipgloss.NewStyle().
			Foreground(lipgloss.Color(accentColor)).
			Bold(true).
			Render("▍ ")
		return prefix + style.Render(text)
	}
}

func (r *MarkdownRenderer) renderParagraph(p *ast.Paragraph) string {
	content := r.renderInlines(p)
	style := lipgloss.NewStyle().
		Foreground(lipgloss.Color(r.baseFgHex())).
		Width(r.width)
	if r.isLead || r.isUncover {
		style = style.Align(lipgloss.Center)
	}
	return style.Render(content)
}

func (r *MarkdownRenderer) renderFencedCodeBlock(n *ast.FencedCodeBlock) string {
	lang := strings.TrimSpace(string(n.Language(r.source)))
	var codeBuf bytes.Buffer
	l := n.Lines().Len()
	for i := 0; i < l; i++ {
		line := n.Lines().At(i)
		codeBuf.Write(line.Value(r.source))
	}
	code := strings.ReplaceAll(codeBuf.String(), "\t", "    ")
	return r.formatCodeBlock(code, lang)
}

func (r *MarkdownRenderer) renderCodeBlock(n *ast.CodeBlock) string {
	var codeBuf bytes.Buffer
	l := n.Lines().Len()
	for i := 0; i < l; i++ {
		line := n.Lines().At(i)
		codeBuf.Write(line.Value(r.source))
	}
	code := strings.ReplaceAll(codeBuf.String(), "\t", "    ")
	return r.formatCodeBlock(code, "")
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

	var sb strings.Builder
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

		indent := strings.Repeat("  ", r.listDepth)
		bulletStyled := fgAnsiHex(r.palette.Foreground) + "\x1b[1m" + bullet + "\x1b[0m"
		prefixW := lipgloss.Width(indent) + lipgloss.Width(bullet)

		itemContent := r.renderListItem(li, max(16, r.width-prefixW))
		itemLines := strings.Split(itemContent, "\n")

		for i, line := range itemLines {
			if i == 0 {
				sb.WriteString(indent + bulletStyled + fgAnsiHex(r.palette.Foreground) + line + "\x1b[0m")
			} else {
				// Hanging indent for wrapped lines or nested lists
				if strings.HasPrefix( strings.TrimLeft(line, " "), "• ") ||
					strings.HasPrefix(strings.TrimLeft(line, " "), "◦ ") ||
					strings.HasPrefix(strings.TrimLeft(line, " "), "▪ ") {
					sb.WriteString(line)
				} else {
					sb.WriteString(indent + strings.Repeat(" ", lipgloss.Width(bullet)) + fgAnsiHex(r.palette.Foreground) + line + "\x1b[0m")
				}
			}
			if i+1 < len(itemLines) {
				sb.WriteString("\n")
			}
		}

		if child.NextSibling() != nil {
			sb.WriteString("\n")
		}
	}
	return sb.String()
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
				headers = append(headers, r.renderInlines(cell))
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

		var row []string
		for colIdx := 0; colIdx < numCols; colIdx++ {
			if colIdx < len(rNodes) {
				row = append(row, r.renderInlines(rNodes[colIdx]))
			} else {
				row = append(row, "")
			}
		}
		rows = append(rows, row)
	}
	r.activeBgHex = ""
	r.activeFgHex = ""

	// Calculate natural column widths
	naturalW := make([]int, numCols)
	for c := 0; c < numCols; c++ {
		if c < len(headers) {
			if w := lipgloss.Width(headers[c]); w > naturalW[c] {
				naturalW[c] = w
			}
		}
		for _, row := range rows {
			if c < len(row) {
				if w := lipgloss.Width(row[c]); w > naturalW[c] {
					naturalW[c] = w
				}
			}
		}
		if naturalW[c] < 4 {
			naturalW[c] = 4
		}
	}

	// Each column has 1 space left & right padding (+2), plus numCols+1 vertical borders
	overhead := (numCols * 2) + (numCols + 1)
	availContentW := r.width - overhead
	if availContentW < numCols*4 {
		availContentW = numCols * 4
	}

	sumNatural := 0
	for _, w := range naturalW {
		sumNatural += w
	}

	colW := make([]int, numCols)
	if sumNatural <= availContentW {
		// Expand columns proportionally to fill the slide width like Marp
		extra := availContentW - sumNatural
		used := 0
		for c := 0; c < numCols; c++ {
			add := (extra * naturalW[c]) / max(1, sumNatural)
			if c == numCols-1 {
				add = extra - used
			}
			colW[c] = naturalW[c] + add
			used += add
		}
	} else {
		// Shrink widest columns iteratively (water-filling) so total width equals availContentW exactly
		copy(colW, naturalW)
		curSum := sumNatural
		minColW := max(2, min(4, availContentW/max(1, numCols)))
		for curSum > availContentW {
			maxIdx := -1
			maxVal := minColW
			for c := 0; c < numCols; c++ {
				if colW[c] > maxVal {
					maxVal = colW[c]
					maxIdx = c
				}
			}
			if maxIdx == -1 {
				break
			}
			colW[maxIdx]--
			curSum--
		}
	}

	borderFg := fgAnsiHex(r.palette.TableBorder)
	var out []string

	drawHorizBorder := func(left, mid, right, fill string) string {
		var sb strings.Builder
		sb.WriteString(borderFg + left)
		for c := 0; c < numCols; c++ {
			sb.WriteString(strings.Repeat(fill, colW[c]+2))
			if c+1 < numCols {
				sb.WriteString(mid)
			}
		}
		sb.WriteString(right + "\x1b[0m")
		return sb.String()
	}

	wrapCellLines := func(text string, width int) []string {
		if width <= 0 {
			return []string{""}
		}
		if lipgloss.Width(text) <= width {
			return []string{text}
		}
		wrapped := strings.Split(ansi.Wordwrap(text, width, " /"), "\n")
		maxLinesPerCell := 2
		if r.width < 64 {
			maxLinesPerCell = 1
		}
		if len(wrapped) > maxLinesPerCell {
			tail := strings.Join(wrapped[maxLinesPerCell-1:], " ")
			wrapped = append(wrapped[:maxLinesPerCell-1], tail)
		}
		for i, line := range wrapped {
			line = strings.TrimSpace(line)
			if lipgloss.Width(line) > width {
				dots := ".."
				if width <= 2 {
					dots = ""
				}
				line = ansi.Truncate(line, width, dots)
			}
			wrapped[i] = line
		}
		return wrapped
	}

	formatCellLine := func(text string, width int, align extast.Alignment, bgHex, fgHex string, bold bool) string {
		bgSeq := bgAnsiHex(bgHex)
		fgSeq := fgAnsiHex(fgHex)
		boldSeq := ""
		if bold {
			boldSeq = "\x1b[1m"
		}
		reinject := "\x1b[0m" + bgSeq + fgSeq + boldSeq

		if lipgloss.Width(text) > width {
			dots := ".."
			if width <= 2 {
				dots = ""
			}
			text = ansi.Truncate(text, width, dots)
		}

		visW := lipgloss.Width(text)
		padTotal := max(0, width-visW)

		leftPad := 0
		rightPad := padTotal
		switch align {
		case extast.AlignCenter:
			leftPad = padTotal / 2
			rightPad = padTotal - leftPad
		case extast.AlignRight:
			leftPad = padTotal
			rightPad = 0
		}

		fixed := strings.ReplaceAll(text, "\x1b[0m", reinject)
		fixed = strings.ReplaceAll(fixed, "\x1b[m", reinject)

		return bgSeq + fgSeq + boldSeq +
			" " + strings.Repeat(" ", leftPad) + fixed + bgSeq + fgSeq + boldSeq + strings.Repeat(" ", rightPad) + " " +
			"\x1b[0m"
	}

	renderRowCells := func(cells []string, bgHex, fgHex string, bold bool, isHeader bool) []string {
		colLines := make([][]string, numCols)
		rowHeight := 1
		for c := 0; c < numCols; c++ {
			cellTxt := ""
			if c < len(cells) {
				cellTxt = cells[c]
			}
			lines := wrapCellLines(cellTxt, colW[c])
			colLines[c] = lines
			if len(lines) > rowHeight {
				rowHeight = len(lines)
			}
		}

		borderCellBg := bgAnsiHex(bgHex)
		renderedLines := make([]string, 0, rowHeight)
		for lineIdx := 0; lineIdx < rowHeight; lineIdx++ {
			var sb strings.Builder
			sb.WriteString(borderCellBg + borderFg + "│\x1b[0m")
			for c := 0; c < numCols; c++ {
				seg := ""
				if lineIdx < len(colLines[c]) {
					seg = colLines[c][lineIdx]
				}
				align := alignments[c]
				if isHeader && align == extast.AlignNone {
					align = extast.AlignLeft
				}
				sb.WriteString(formatCellLine(seg, colW[c], align, bgHex, fgHex, bold))
				sb.WriteString(borderCellBg + borderFg + "│\x1b[0m")
			}
			renderedLines = append(renderedLines, sb.String())
		}
		return renderedLines
	}

	// Top border
	out = append(out, drawHorizBorder("┌", "┬", "┐", "─"))

	// Header row
	if len(headers) > 0 {
		out = append(out, renderRowCells(headers, r.palette.TableHeaderBg, r.palette.TableHeaderFg, true, true)...)
		out = append(out, drawHorizBorder("├", "┼", "┤", "─"))
	}

	// Body rows (clean Marp zebra stripes without heavy horizontal row dividers between every single data row)
	for rowIdx, row := range rows {
		rowBg := r.palette.TableOddBg
		if rowIdx%2 == 1 {
			rowBg = r.palette.TableEvenBg
		}
		out = append(out, renderRowCells(row, rowBg, r.palette.Foreground, false, false)...)
	}

	// Bottom border
	out = append(out, drawHorizBorder("└", "┴", "┘", "─"))

	return strings.Join(out, "\n")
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
		url := string(n.Destination)
		if r.imgRenderer != nil {
			rendered, err := r.imgRenderer.Render(url, 20, 10, r.palette.Background)
			if err == nil && rendered != "" {
				return "\n" + rendered + "\n"
			}
		}
		alt := r.renderInlines(n)
		if alt == "" {
			alt = url
		}
		return fmt.Sprintf("[ 🖼 %s ]", alt)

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

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
