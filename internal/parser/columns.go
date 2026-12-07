package parser

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/yuin/goldmark/v2/ast"
)

// LayoutBlockKind distinguishes standard vertical Markdown flow from multi-column/grid containers.
type LayoutBlockKind int

const (
	LayoutBlockMarkdown LayoutBlockKind = iota
	LayoutBlockColumns
)

// LayoutColumnCell represents a single cell inside a multi-column or grid layout block.
type LayoutColumnCell struct {
	Content     string
	AST         ast.Node
	Source      []byte
	FitHeadings map[int]bool
}

// LayoutBlock represents either a standard Markdown block or a multi-column/grid container.
type LayoutBlock struct {
	Kind LayoutBlockKind

	// Markdown block fields
	Content     string
	AST         ast.Node
	Source      []byte
	FitHeadings map[int]bool

	// Columns / Grid block fields
	MaxCols int                // 0 = single row for all cells; >=2 = wrap into grid rows of MaxCols
	Weights []float64          // optional relative width weights per column
	Cells   []LayoutColumnCell // 2+ cells
}

// IsLayoutComment reports whether the trimmed inner text of an HTML comment is a
// marp-tui layout marker (e.g. "columns", "column", "/columns", "grid", "cell", "/grid"),
// so it is not misclassified as a speaker note.
func IsLayoutComment(comment string) bool {
	kind, _, _ := parseLayoutCommentDirective(comment)
	return kind != layoutCommentNone
}

type layoutCommentKind int

const (
	layoutCommentNone layoutCommentKind = iota
	layoutCommentStartCols
	layoutCommentStartGrid
	layoutCommentSplit
	layoutCommentEnd
)

func parseLayoutCommentDirective(comment string) (layoutCommentKind, int, []float64) {
	s := strings.TrimSpace(comment)
	if s == "" {
		return layoutCommentNone, 0, nil
	}
	lower := strings.ToLower(s)

	switch lower {
	case "column", "col", "split", "cell", "next-column", "next-col":
		return layoutCommentSplit, 0, nil
	case "/columns", "/cols", "endcolumns", "end-columns", "endcols",
		"/grid", "endgrid", "end-grid":
		return layoutCommentEnd, 0, nil
	case "columns", "cols", "cols-equal", "two-col", "two-columns":
		return layoutCommentStartCols, 0, nil
	case "grid", "grid-2", "grid-2x2", "grid-cols-2":
		return layoutCommentStartGrid, 2, nil
	case "grid-3", "grid-cols-3":
		return layoutCommentStartGrid, 3, nil
	}

	// Parameterized forms:
	//   <!-- columns: 40% 60% --> / <!-- cols: 1:2 --> / <!-- columns: 3 -->
	//   <!-- grid: 2 --> / <!-- grid: 1fr 2fr -->
	if idx := strings.IndexByte(lower, ':'); idx > 0 {
		head := strings.TrimSpace(lower[:idx])
		arg := strings.TrimSpace(lower[idx+1:])
		switch head {
		case "columns", "cols":
			maxCols, weights := parseLayoutArgs(arg, false)
			return layoutCommentStartCols, maxCols, weights
		case "grid":
			maxCols, weights := parseLayoutArgs(arg, true)
			if maxCols == 0 {
				maxCols = 2
			}
			return layoutCommentStartGrid, maxCols, weights
		}
	}

	return layoutCommentNone, 0, nil
}

// parseLayoutArgs parses optional column count or ratio arguments like "40% 60%", "1:2", "1fr 2fr", "2", "2x2".
func parseLayoutArgs(arg string, isGrid bool) (maxCols int, weights []float64) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		if isGrid {
			return 2, nil
		}
		return 0, nil
	}

	// Handle "2x2", "3x2"
	if xIdx := strings.IndexByte(arg, 'x'); xIdx > 0 {
		if c, err := strconv.Atoi(strings.TrimSpace(arg[:xIdx])); err == nil && c >= 2 && c <= 4 {
			return c, nil
		}
	}

	// Handle colon ratio "1:2" or "40:60"
	if strings.Contains(arg, ":") && !strings.Contains(arg, " ") {
		parts := strings.Split(arg, ":")
		var w []float64
		for _, p := range parts {
			if v, ok := parseWeightToken(p); ok {
				w = append(w, v)
			}
		}
		if len(w) >= 2 {
			if isGrid {
				return len(w), w
			}
			return 0, w
		}
	}

	fields := strings.Fields(arg)
	if len(fields) == 1 {
		if n, err := strconv.Atoi(fields[0]); err == nil && n >= 2 && n <= 4 {
			return n, nil
		}
		return 0, nil
	}

	for _, f := range fields {
		if v, ok := parseWeightToken(f); ok {
			weights = append(weights, v)
		}
	}
	if len(weights) >= 2 {
		if isGrid {
			return len(weights), weights
		}
		return 0, weights
	}
	return 0, nil
}

func parseWeightToken(tok string) (float64, bool) {
	s := strings.ToLower(strings.TrimSpace(tok))
	s = strings.TrimSuffix(s, "%")
	s = strings.TrimSuffix(s, "fr")
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}

var (
	singleLineHTMLCommentRe = regexp.MustCompile(`^\s*<!--(.*?)-->\s*$`)
	divOpenTagRe            = regexp.MustCompile(`(?i)^\s*<div(\s[^>]*)?>\s*$`)
	htmlAttrClassRe         = regexp.MustCompile(`(?i)\bclass\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	htmlAttrStyleRe         = regexp.MustCompile(`(?i)\bstyle\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	cssGridRepeatRe         = regexp.MustCompile(`(?i)repeat\(\s*(\d+)\s*,`)
	cssGridColsPropRe       = regexp.MustCompile(`(?i)grid-template-columns\s*:\s*([^;]+)`)
	openTagRe               = regexp.MustCompile(`(?i)<(div|section|article)(?:\s[^>]*)?>`)
	closeTagRe              = regexp.MustCompile(`(?i)</(div|section|article)\s*>`)
)

// ParseLayoutBlocks splits slide markdown (outside code fences) into alternating
// standard Markdown blocks and multi-column/grid layout blocks.
// Returns nil when the slide contains no multi-column/grid containers.
func ParseLayoutBlocks(markdown string) []LayoutBlock {
	lines := strings.Split(markdown, "\n")
	var blocks []LayoutBlock
	var mdBuf []string
	hasColumns := false

	flushMarkdown := func() {
		if len(mdBuf) == 0 {
			return
		}
		txt := strings.TrimSpace(strings.Join(mdBuf, "\n"))
		mdBuf = nil
		if txt != "" {
			blocks = append(blocks, LayoutBlock{
				Kind:    LayoutBlockMarkdown,
				Content: txt,
			})
		}
	}

	inFence := false
	fenceChar := byte(0)
	fenceLen := 0

	for i := 0; i < len(lines); {
		line := lines[i]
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
			mdBuf = append(mdBuf, line)
			i++
			continue
		}
		if inFence {
			mdBuf = append(mdBuf, line)
			i++
			continue
		}

		// 1. Check shorthand HTML comment container: <!-- columns --> / <!-- grid -->
		if m := singleLineHTMLCommentRe.FindStringSubmatch(line); len(m) == 2 {
			kind, maxCols, weights := parseLayoutCommentDirective(m[1])
			if kind == layoutCommentStartCols || kind == layoutCommentStartGrid {
				if blk, nextIdx, ok := consumeCommentColumns(lines, i, maxCols, weights); ok {
					flushMarkdown()
					blocks = append(blocks, blk)
					hasColumns = true
					i = nextIdx
					continue
				}
			}
		}

		// 2. Check HTML <div class="columns|cols-equal|grid-2x2|..."> or <div style="display: flex|grid">
		if isContainer, maxCols, weights := matchLayoutDivOpenLine(line); isContainer {
			if blk, nextIdx, ok := consumeHTMLColumns(lines, i, maxCols, weights); ok {
				flushMarkdown()
				blocks = append(blocks, blk)
				hasColumns = true
				i = nextIdx
				continue
			}
		}

		mdBuf = append(mdBuf, line)
		i++
	}

	if !hasColumns {
		return nil
	}
	flushMarkdown()
	return blocks
}

func consumeCommentColumns(lines []string, startIdx int, maxCols int, weights []float64) (LayoutBlock, int, bool) {
	var rawCells [][]string
	var cur []string
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	foundEnd := false
	endIdx := startIdx + 1

	for i := startIdx + 1; i < len(lines); i++ {
		line := lines[i]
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
			cur = append(cur, line)
			continue
		}
		if !inFence {
			if m := singleLineHTMLCommentRe.FindStringSubmatch(line); len(m) == 2 {
				kind, _, _ := parseLayoutCommentDirective(m[1])
				if kind == layoutCommentSplit {
					rawCells = append(rawCells, cur)
					cur = nil
					continue
				}
				if kind == layoutCommentEnd {
					rawCells = append(rawCells, cur)
					foundEnd = true
					endIdx = i + 1
					break
				}
			}
		}
		cur = append(cur, line)
	}

	if !foundEnd {
		return LayoutBlock{}, startIdx, false
	}

	var cells []LayoutColumnCell
	for _, rc := range rawCells {
		content := strings.TrimSpace(dedentLines(rc))
		if content != "" {
			cells = append(cells, LayoutColumnCell{Content: content})
		}
	}
	if len(cells) < 2 {
		return LayoutBlock{}, startIdx, false
	}

	return LayoutBlock{
		Kind:    LayoutBlockColumns,
		MaxCols: maxCols,
		Weights: weights,
		Cells:   cells,
	}, endIdx, true
}

func matchLayoutDivOpenLine(line string) (bool, int, []float64) {
	m := divOpenTagRe.FindStringSubmatch(line)
	if len(m) < 2 {
		return false, 0, nil
	}
	attrs := m[1]
	if strings.TrimSpace(attrs) == "" {
		return false, 0, nil
	}

	matched := false
	maxCols := 0
	var weights []float64

	// Inspect class="..."
	if cm := htmlAttrClassRe.FindStringSubmatch(attrs); len(cm) >= 4 {
		classVal := cm[1]
		if classVal == "" {
			classVal = cm[2]
		}
		if classVal == "" {
			classVal = cm[3]
		}
		for _, tok := range strings.Fields(strings.ToLower(classVal)) {
			switch {
			case tok == "grid-2x2" || tok == "grid-2" || tok == "grid-cols-2":
				matched = true
				maxCols = 2
			case tok == "grid-3" || tok == "grid-cols-3":
				matched = true
				maxCols = 3
			case tok == "grid-4" || tok == "grid-cols-4":
				matched = true
				maxCols = 4
			case tok == "grid":
				matched = true
				if maxCols == 0 {
					maxCols = 2
				}
			case tok == "columns" || tok == "cols" || tok == "cols-equal" ||
				tok == "two-col" || tok == "two-columns" || tok == "multi-col" ||
				tok == "flex" || tok == "row" ||
				strings.HasPrefix(tok, "cols-") || strings.HasPrefix(tok, "columns-"):
				matched = true
				if strings.HasPrefix(tok, "cols-") {
					if n, err := strconv.Atoi(strings.TrimPrefix(tok, "cols-")); err == nil && n >= 2 && n <= 4 {
						maxCols = n
					}
				} else if strings.HasPrefix(tok, "columns-") {
					if n, err := strconv.Atoi(strings.TrimPrefix(tok, "columns-")); err == nil && n >= 2 && n <= 4 {
						maxCols = n
					}
				}
			}
		}
	}

	// Inspect style="..."
	if sm := htmlAttrStyleRe.FindStringSubmatch(attrs); len(sm) >= 3 {
		styleVal := sm[1]
		if styleVal == "" {
			styleVal = sm[2]
		}
		lowerStyle := strings.ToLower(styleVal)
		compactStyle := strings.ReplaceAll(lowerStyle, " ", "")
		if strings.Contains(compactStyle, "display:flex") {
			matched = true
		}
		if strings.Contains(compactStyle, "display:grid") {
			matched = true
			if maxCols == 0 {
				maxCols = 2
			}
		}
		if gm := cssGridColsPropRe.FindStringSubmatch(lowerStyle); len(gm) == 2 {
			matched = true
			gridExpr := strings.TrimSpace(gm[1])
			if rm := cssGridRepeatRe.FindStringSubmatch(gridExpr); len(rm) == 2 {
				if n, err := strconv.Atoi(rm[1]); err == nil && n >= 2 && n <= 4 {
					maxCols = n
				}
			} else {
				var w []float64
				for _, f := range strings.Fields(gridExpr) {
					if v, ok := parseWeightToken(f); ok {
						w = append(w, v)
					}
				}
				if len(w) >= 2 {
					weights = w
					maxCols = len(w)
				}
			}
		}
	}

	return matched, maxCols, weights
}

// consumeHTMLColumns extracts the full outer <div ...>...</div> block and splits its direct child
// container tags (<div>, <section>, <article>) into LayoutColumnCell entries.
func consumeHTMLColumns(lines []string, startIdx int, maxCols int, weights []float64) (LayoutBlock, int, bool) {
	depth := 1
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	endIdx := -1

	for i := startIdx + 1; i < len(lines); i++ {
		line := lines[i]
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
		opens, closes := countContainerDivDelta(line)
		depth += opens - closes
		if depth <= 0 {
			endIdx = i + 1
			break
		}
	}

	if endIdx == -1 {
		return LayoutBlock{}, startIdx, false
	}

	innerLines := lines[startIdx+1 : endIdx-1]
	rawCells := extractDirectHTMLChildCells(innerLines)
	if len(rawCells) < 2 {
		return LayoutBlock{}, startIdx, false
	}

	cells := make([]LayoutColumnCell, 0, len(rawCells))
	for _, rc := range rawCells {
		content := strings.TrimSpace(dedentLines(rc))
		if content != "" {
			cells = append(cells, LayoutColumnCell{Content: content})
		}
	}
	if len(cells) < 2 {
		return LayoutBlock{}, startIdx, false
	}

	return LayoutBlock{
		Kind:    LayoutBlockColumns,
		MaxCols: maxCols,
		Weights: weights,
		Cells:   cells,
	}, endIdx, true
}

func countContainerDivDelta(line string) (opens, closes int) {
	_ = replaceOutsideInlineCode(line, func(seg string) string {
		opens += len(divOnlyOpenRe.FindAllStringIndex(seg, -1))
		closes += len(divOnlyCloseRe.FindAllStringIndex(seg, -1))
		return seg
	})
	return opens, closes
}

var (
	divOnlyOpenRe  = regexp.MustCompile(`(?i)<div(?:\s[^>]*)?>`)
	divOnlyCloseRe = regexp.MustCompile(`(?i)</div\s*>`)
)

func extractDirectHTMLChildCells(innerLines []string) [][]string {
	var cells [][]string
	var cur []string
	depth := 0
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0

	// First try splitting by direct child <div>/<section>/<article> elements
	for _, line := range innerLines {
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
			if depth > 0 {
				cur = append(cur, line)
			}
			continue
		}
		if inFence {
			if depth > 0 {
				cur = append(cur, line)
			}
			continue
		}

		// Scan open and close container tags in order on this line
		pos := 0
		n := len(line)
		for pos < n {
			oLoc := openTagRe.FindStringIndex(line[pos:])
			cLoc := closeTagRe.FindStringIndex(line[pos:])
			if oLoc == nil && cLoc == nil {
				if depth > 0 {
					rem := line[pos:]
					if pos == 0 || strings.TrimSpace(rem) != "" {
						cur = append(cur, rem)
					}
				}
				break
			}

			isOpen := false
			var loc []int
			if oLoc != nil && (cLoc == nil || oLoc[0] < cLoc[0]) {
				isOpen = true
				loc = oLoc
			} else {
				loc = cLoc
			}

			before := line[pos : pos+loc[0]]
			if depth > 0 && strings.TrimSpace(before) != "" {
				cur = append(cur, before)
			}

			if isOpen {
				if depth == 0 {
					cur = nil
				} else {
					cur = append(cur, line[pos+loc[0]:pos+loc[1]])
				}
				depth++
			} else {
				depth--
				if depth == 0 {
					cells = append(cells, cur)
					cur = nil
				} else if depth > 0 {
					cur = append(cur, line[pos+loc[0]:pos+loc[1]])
				} else {
					depth = 0
				}
			}

			pos += loc[1]
		}
		// Preserve intentional blank lines inside an open cell
		if depth > 0 && strings.TrimSpace(line) == "" {
			cur = append(cur, "")
		}
	}

	if len(cells) >= 2 {
		return cells
	}

	// Fallback: if author wrote <!-- split --> / <!-- column --> inside <div class="columns">
	var splitCells [][]string
	cur = nil
	inFence = false
	for _, line := range innerLines {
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
			cur = append(cur, line)
			continue
		}
		if !inFence {
			if m := singleLineHTMLCommentRe.FindStringSubmatch(line); len(m) == 2 {
				if kind, _, _ := parseLayoutCommentDirective(m[1]); kind == layoutCommentSplit {
					splitCells = append(splitCells, cur)
					cur = nil
					continue
				}
			}
		}
		cur = append(cur, line)
	}
	if len(splitCells) > 0 {
		splitCells = append(splitCells, cur)
		return splitCells
	}
	return nil
}

// dedentLines strips the common leading space/tab indentation shared by all non-empty lines
// so indented Markdown inside HTML <div> blocks is parsed as Markdown rather than code blocks.
func dedentLines(lines []string) string {
	minIndent := -1
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		indent := 0
		for indent < len(l) && (l[indent] == ' ' || l[indent] == '\t') {
			indent++
		}
		if minIndent == -1 || indent < minIndent {
			minIndent = indent
		}
	}
	if minIndent <= 0 {
		return strings.Join(lines, "\n")
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		if len(l) >= minIndent && strings.TrimSpace(l[:minIndent]) == "" {
			out[i] = l[minIndent:]
		} else {
			out[i] = l
		}
	}
	return strings.Join(out, "\n")
}
