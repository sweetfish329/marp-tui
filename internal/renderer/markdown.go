package renderer

import (
	"bytes"
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"
	"github.com/alecthomas/chroma/v2/quick"
	"github.com/sweetfish329/marp-tui/internal/image"
	"github.com/sweetfish329/marp-tui/internal/theme"
	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
)

// MarkdownRenderer converts a parsed Goldmark AST into styled Lip Gloss terminal output.
type MarkdownRenderer struct {
	palette       theme.Palette
	imgRenderer   *image.ImageRenderer
	width         int
	isLead        bool
	source        []byte
	listDepth     int
	orderedIdx    int
	inTableHeader bool
}

// NewMarkdownRenderer creates a new renderer with the given palette and content width.
func NewMarkdownRenderer(pal theme.Palette, imgRenderer *image.ImageRenderer, width int, isLead bool) *MarkdownRenderer {
	if width < 20 {
		width = 20
	}
	return &MarkdownRenderer{
		palette:     pal,
		imgRenderer: imgRenderer,
		width:       width,
		isLead:      isLead,
	}
}

// RenderNode renders an AST node and its children.
func (r *MarkdownRenderer) RenderNode(node ast.Node, source []byte) string {
	r.source = source
	var sb strings.Builder

	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		rendered := r.renderBlock(child)
		if strings.TrimSpace(rendered) != "" {
			sb.WriteString(rendered)
			sb.WriteString("\n\n")
		}
	}

	return strings.TrimRight(sb.String(), "\n")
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
		// Fallback for unknown block nodes: render children inline
		return r.renderInlines(node)
	}
}

func (r *MarkdownRenderer) renderHeading(h *ast.Heading) string {
	text := r.renderInlines(h)
	switch h.Level {
	case 1:
		if r.isLead {
			// Hero title for lead slide: centered, bold, double decorative rule
			rule := lipgloss.NewStyle().
				Foreground(lipgloss.Color(r.palette.Primary)).
				Render(strings.Repeat("━", min(r.width, 40)))
			titleStyle := lipgloss.NewStyle().
				Foreground(lipgloss.Color(r.palette.Primary)).
				Bold(true).
				Align(lipgloss.Center)
			content := titleStyle.Render(text)
			return lipgloss.JoinVertical(lipgloss.Center, rule, content, rule)
		}
		// Standard H1: Bold primary accent with underline bar
		titleStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color(r.palette.Primary)).
			Bold(true)
		barLen := min(r.width, max(len(text)+4, 24))
		underline := lipgloss.NewStyle().
			Foreground(lipgloss.Color(r.palette.Primary)).
			Render(strings.Repeat("━", barLen))
		return titleStyle.Render(text) + "\n" + underline

	case 2:
		// H2: Pillar bar + bold secondary accent
		bar := lipgloss.NewStyle().Foreground(lipgloss.Color(r.palette.Secondary)).Render("▎ ")
		titleStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color(r.palette.Secondary)).
			Bold(true)
		return bar + titleStyle.Render(text)

	case 3:
		return lipgloss.NewStyle().
			Foreground(lipgloss.Color(r.palette.Foreground)).
			Bold(true).
			Render(text)

	default:
		return lipgloss.NewStyle().
			Foreground(lipgloss.Color(r.palette.Muted)).
			Bold(true).
			Render(text)
	}
}

func (r *MarkdownRenderer) renderParagraph(p *ast.Paragraph) string {
	content := r.renderInlines(p)
	style := lipgloss.NewStyle().
		Foreground(lipgloss.Color(r.palette.Foreground)).
		Width(r.width)
	if r.isLead {
		style = style.Align(lipgloss.Center)
	}
	return style.Render(content)
}

func (r *MarkdownRenderer) renderFencedCodeBlock(n *ast.FencedCodeBlock) string {
	lang := string(n.Language(r.source))
	var codeBuf bytes.Buffer
	l := n.Lines().Len()
	for i := 0; i < l; i++ {
		line := n.Lines().At(i)
		codeBuf.Write(line.Value(r.source))
	}
	code := codeBuf.String()

	// Syntax highlight with chroma
	var highlighted bytes.Buffer
	chromaTheme := r.palette.ChromaTheme
	if chromaTheme == "" {
		chromaTheme = "dracula"
	}
	err := quick.Highlight(&highlighted, code, lang, "terminal16m", chromaTheme)
	highlightedCode := highlighted.String()
	if err != nil || highlightedCode == "" {
		highlightedCode = code
	}

	// Code block card with badge & header dots
	langBadge := ""
	if lang != "" {
		langBadge = lipgloss.NewStyle().
			Foreground(lipgloss.Color(r.palette.Secondary)).
			Bold(true).
			Render(fmt.Sprintf("%s", strings.ToLower(lang)))
	}
	headerDots := lipgloss.NewStyle().Foreground(lipgloss.Color(r.palette.Muted)).Render("● ● ●  ")
	headerBar := headerDots + langBadge

	blockWidth := min(r.width-2, 90)
	if blockWidth < 20 {
		blockWidth = 20
	}

	cardStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(r.palette.CodeBorder)).
		Background(lipgloss.Color(r.palette.CodeBg)).
		Padding(0, 1).
		Width(blockWidth)

	return cardStyle.Render(headerBar + "\n" + strings.TrimRight(highlightedCode, "\n"))
}

func (r *MarkdownRenderer) renderCodeBlock(n *ast.CodeBlock) string {
	var codeBuf bytes.Buffer
	l := n.Lines().Len()
	for i := 0; i < l; i++ {
		line := n.Lines().At(i)
		codeBuf.Write(line.Value(r.source))
	}
	cardStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(r.palette.CodeBorder)).
		Background(lipgloss.Color(r.palette.CodeBg)).
		Padding(0, 1).
		Width(min(r.width-2, 80))
	return cardStyle.Render(strings.TrimRight(codeBuf.String(), "\n"))
}

func (r *MarkdownRenderer) renderBlockquote(b *ast.Blockquote) string {
	inner := strings.Builder{}
	for child := b.FirstChild(); child != nil; child = child.NextSibling() {
		rendered := r.renderBlock(child)
		if strings.TrimSpace(rendered) != "" {
			inner.WriteString(rendered)
			inner.WriteString("\n")
		}
	}
	content := strings.TrimRight(inner.String(), "\n")

	quoteStyle := lipgloss.NewStyle().
		Border(lipgloss.Border{Left: "▎ "}, false, false, false, true).
		BorderForeground(lipgloss.Color(r.palette.BlockquoteBorder)).
		Background(lipgloss.Color(r.palette.BlockquoteBg)).
		Foreground(lipgloss.Color(r.palette.Foreground)).
		Italic(true).
		Padding(0, 1).
		Width(r.width - 2)

	return quoteStyle.Render(content)
}

func (r *MarkdownRenderer) renderList(l *ast.List) string {
	r.listDepth++
	defer func() { r.listDepth-- }()

	var sb strings.Builder
	idx := 1
	for child := l.FirstChild(); child != nil; child = child.NextSibling() {
		if li, ok := child.(*ast.ListItem); ok {
			bullet := "• "
			if l.IsOrdered() {
				bullet = fmt.Sprintf("%d. ", idx)
				idx++
			} else {
				if r.listDepth == 2 {
					bullet = "– "
				} else if r.listDepth >= 3 {
					bullet = "· "
				}
			}

			bulletStyle := lipgloss.NewStyle().
				Foreground(lipgloss.Color(r.palette.Primary)).
				Bold(true).
				Render(bullet)

			itemContent := r.renderListItem(li)
			indent := strings.Repeat("  ", r.listDepth-1)
			sb.WriteString(indent + bulletStyle + itemContent)
			if child.NextSibling() != nil {
				sb.WriteString("\n")
			}
		}
	}
	return sb.String()
}

func (r *MarkdownRenderer) renderListItem(li *ast.ListItem) string {
	var parts []string
	for child := li.FirstChild(); child != nil; child = child.NextSibling() {
		if p, ok := child.(*ast.Paragraph); ok {
			parts = append(parts, r.renderInlines(p))
		} else {
			parts = append(parts, r.renderBlock(child))
		}
	}
	return strings.Join(parts, "\n")
}

func (r *MarkdownRenderer) renderThematicBreak() string {
	rule := strings.Repeat("─", min(r.width, 40))
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(r.palette.Muted)).
		Render(rule)
}

func (r *MarkdownRenderer) renderTable(t *extast.Table) string {
	tbl := table.New().
		Border(lipgloss.RoundedBorder()).
		BorderStyle(lipgloss.NewStyle().Foreground(lipgloss.Color(r.palette.TableBorder))).
		Width(min(r.width, 95))

	var headers []string
	var rows [][]string

	for child := t.FirstChild(); child != nil; child = child.NextSibling() {
		if th, ok := child.(*extast.TableHeader); ok {
			for cell := th.FirstChild(); cell != nil; cell = cell.NextSibling() {
				headers = append(headers, r.renderInlines(cell))
			}
		} else if tr, ok := child.(*extast.TableRow); ok {
			var row []string
			for cell := tr.FirstChild(); cell != nil; cell = cell.NextSibling() {
				row = append(row, r.renderInlines(cell))
			}
			rows = append(rows, row)
		}
	}

	if len(headers) > 0 {
		tbl.Headers(headers...)
	}
	if len(rows) > 0 {
		tbl.Rows(rows...)
	}

	tbl.StyleFunc(func(row, col int) lipgloss.Style {
		if row == table.HeaderRow {
			return lipgloss.NewStyle().
				Foreground(lipgloss.Color(r.palette.TableHeaderFg)).
				Background(lipgloss.Color(r.palette.TableHeaderBg)).
				Bold(true).
				Padding(0, 1)
		}
		bg := r.palette.TableEvenBg
		if row%2 == 1 {
			bg = r.palette.TableOddBg
		}
		return lipgloss.NewStyle().
			Foreground(lipgloss.Color(r.palette.Foreground)).
			Background(lipgloss.Color(bg)).
			Padding(0, 1)
	})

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
		txt := string(segment.Value(r.source))
		if n.HardLineBreak() || n.SoftLineBreak() {
			txt += "\n"
		}
		return txt

	case *ast.String:
		return string(n.Value)

	case *ast.Emphasis:
		content := r.renderInlines(n)
		if n.Level == 2 {
			// Bold
			return lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color(r.palette.Primary)).
				Render(content)
		}
		// Italic
		return lipgloss.NewStyle().
			Italic(true).
			Render(content)

	case *ast.CodeSpan:
		var codeBuf bytes.Buffer
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			if t, ok := c.(*ast.Text); ok {
				codeBuf.Write(t.Segment.Value(r.source))
			}
		}
		return lipgloss.NewStyle().
			Background(lipgloss.Color(r.palette.CodeBg)).
			Foreground(lipgloss.Color(r.palette.Secondary)).
			Padding(0, 1).
			Render(codeBuf.String())

	case *ast.Link:
		text := r.renderInlines(n)
		url := string(n.Destination)
		if text == "" {
			text = url
		}
		return lipgloss.NewStyle().
			Foreground(lipgloss.Color(r.palette.Primary)).
			Underline(true).
			Render(text)

	case *ast.AutoLink:
		url := string(n.URL(r.source))
		return lipgloss.NewStyle().
			Foreground(lipgloss.Color(r.palette.Primary)).
			Underline(true).
			Render(url)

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
			return lipgloss.NewStyle().Foreground(lipgloss.Color("#4CAF50")).Bold(true).Render("☑ ")
		}
		return lipgloss.NewStyle().Foreground(lipgloss.Color(r.palette.Muted)).Render("☐ ")

	case *extast.Strikethrough:
		content := r.renderInlines(n)
		return lipgloss.NewStyle().Strikethrough(true).Render(content)

	default:
		return r.renderInlines(node)
	}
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
