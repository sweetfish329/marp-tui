package renderer

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/sweetfish329/marp-tui/internal/parser"
	"github.com/yuin/goldmark/v2/ast"
)

// visibleRowWidth returns the terminal cell width of a rendered row while ignoring
// pixel-layer graphic escape sequences (Sixel DCS, Kitty APC, iTerm2 OSC 1337).
func visibleRowWidth(rawRow string) int {
	if !hasInlineGraphics(rawRow) {
		return lipgloss.Width(rawRow)
	}
	clean, _ := extractRowGraphics(rawRow, 0, 0)
	return lipgloss.Width(clean)
}

// RenderLayoutBlocks renders a slide composed of alternating standard Markdown blocks
// and multi-column/grid containers while preserving fragment step ordering across all cells.
func (r *MarkdownRenderer) RenderLayoutBlocks(blocks []parser.LayoutBlock) string {
	r.fragmentSeen = 0
	var out []string

	for _, blk := range blocks {
		var rendered string
		if blk.Kind == parser.LayoutBlockMarkdown {
			rendered = r.renderMarkdownChunk(blk.AST, blk.Source, blk.FitHeadings)
		} else {
			rendered = r.renderColumnsBlock(blk)
		}
		if strings.TrimSpace(rendered) != "" {
			out = append(out, strings.TrimRight(rendered, "\n"))
		}
	}

	return strings.Join(out, "\n\n")
}

func (r *MarkdownRenderer) renderMarkdownChunk(node ast.Node, source []byte, fitHeadings map[int]bool) string {
	if node == nil {
		return ""
	}
	r.source = source
	r.headingIdx = 0
	r.fitHeadings = fitHeadings
	r.subMode = false
	r.supMode = false

	var parts []string
	for child := range node.Children() {
		rendered := r.renderBlock(child)
		if strings.TrimSpace(rendered) != "" {
			parts = append(parts, strings.TrimRight(rendered, "\n"))
		}
	}
	return strings.Join(parts, "\n\n")
}

func (r *MarkdownRenderer) renderColumnsBlock(blk parser.LayoutBlock) string {
	if len(blk.Cells) == 0 {
		return ""
	}

	colsPerRow := len(blk.Cells)
	if blk.MaxCols >= 2 && blk.MaxCols < colsPerRow {
		colsPerRow = blk.MaxCols
	}
	if colsPerRow < 2 {
		return r.renderCellsStacked(blk.Cells)
	}

	sepColor := r.palette.TableBorder
	if sepColor == "" {
		sepColor = r.palette.Muted
	}
	gutter := fgAnsiHex(sepColor) + " │ " + "\x1b[0m"
	gutterW := 3
	if r.width < 60 {
		gutter = "  "
		gutterW = 2
	}

	colWidths := computeColumnWidths(r.width, colsPerRow, gutterW, blk.Weights)
	if colWidths == nil {
		// Terminal too narrow for side-by-side columns: stack gracefully
		return r.renderCellsStacked(blk.Cells)
	}

	var gridRowBlocks []string
	for rowStart := 0; rowStart < len(blk.Cells); rowStart += colsPerRow {
		rowEnd := min(len(blk.Cells), rowStart+colsPerRow)
		rowCells := blk.Cells[rowStart:rowEnd]

		renderedCols := make([][]string, len(rowCells))
		maxLines := 0
		for ci, cell := range rowCells {
			colW := colWidths[ci]
			cellH := r.height
			if len(blk.Cells) > colsPerRow && cellH > 0 {
				numGridRows := (len(blk.Cells) + colsPerRow - 1) / colsPerRow
				cellH = max(6, cellH/numGridRows)
			}

			sub := NewMarkdownRenderer(r.palette, r.imgRenderer, colW, false)
			sub.isUncover = false
			sub.SetHeight(cellH)
			sub.SetFragmentStep(r.fragmentStep)
			sub.fragmentSeen = r.fragmentSeen
			sub.SetMatchHeadingImageBox(r.matchHeadingImageBox)
			sub.SetPlaceholderImages(r.placeholderImages)
			sub.SetBlankHeadingImages(r.blankHeadingImages)

			cellOut := sub.renderMarkdownChunk(cell.AST, cell.Source, cell.FitHeadings)
			r.fragmentSeen = sub.fragmentSeen

			var lines []string
			if cellOut != "" {
				lines = strings.Split(cellOut, "\n")
			}
			renderedCols[ci] = lines
			if len(lines) > maxLines {
				maxLines = len(lines)
			}
		}

		if maxLines == 0 {
			continue
		}

		combined := make([]string, maxLines)
		for lineIdx := 0; lineIdx < maxLines; lineIdx++ {
			var sb strings.Builder
			for ci := range rowCells {
				if ci > 0 {
					sb.WriteString(gutter)
				}
				colW := colWidths[ci]
				line := ""
				if lineIdx < len(renderedCols[ci]) {
					line = renderedCols[ci][lineIdx]
				}
				sb.WriteString(line)
				if line != "" {
					sb.WriteString("\x1b[0m")
				}
				if pad := colW - visibleRowWidth(line); pad > 0 {
					sb.WriteString(strings.Repeat(" ", pad))
				}
			}
			combined[lineIdx] = sb.String()
		}
		gridRowBlocks = append(gridRowBlocks, strings.Join(combined, "\n"))
	}

	if len(gridRowBlocks) <= 1 {
		return strings.Join(gridRowBlocks, "\n")
	}

	// Separate grid rows (e.g. 2x2) with a subtle horizontal rule
	divider := fgAnsiHex(sepColor) + strings.Repeat("─", r.width) + "\x1b[0m"
	return strings.Join(gridRowBlocks, "\n"+divider+"\n")
}

func (r *MarkdownRenderer) renderCellsStacked(cells []parser.LayoutColumnCell) string {
	var parts []string
	for _, cell := range cells {
		out := r.renderMarkdownChunk(cell.AST, cell.Source, cell.FitHeadings)
		if strings.TrimSpace(out) != "" {
			parts = append(parts, strings.TrimRight(out, "\n"))
		}
	}
	return strings.Join(parts, "\n\n")
}

// computeColumnWidths distributes totalW across numCols columns using optional relative weights.
// Returns nil if columns would become narrower than minColW (triggering vertical stacking fallback).
func computeColumnWidths(totalW, numCols, gutterW int, weights []float64) []int {
	const minColW = 20
	availW := totalW - gutterW*(numCols-1)
	if numCols < 2 || availW < numCols*minColW {
		return nil
	}

	w := make([]float64, numCols)
	sum := 0.0
	for i := 0; i < numCols; i++ {
		if i < len(weights) && weights[i] > 0 {
			w[i] = weights[i]
		} else {
			w[i] = 1.0
		}
		sum += w[i]
	}

	widths := make([]int, numCols)
	used := 0
	for i := 0; i < numCols; i++ {
		var cw int
		if i == numCols-1 {
			cw = availW - used
		} else {
			cw = int(float64(availW)*(w[i]/sum) + 0.5)
		}
		if cw < minColW {
			return nil
		}
		widths[i] = cw
		used += cw
	}
	return widths
}
