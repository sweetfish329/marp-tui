package renderer

import (
	"fmt"
	"image/color"
	"math"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"
	"github.com/sweetfish329/marp-tui/internal/image"
	"github.com/sweetfish329/marp-tui/internal/parser"
	"github.com/sweetfish329/marp-tui/internal/theme"
	"github.com/yuin/goldmark/v2/ast"
)

// SlideRenderer coordinates rendering a slide into the terminal window.
type SlideRenderer struct {
	imgRenderer          *image.ImageRenderer
	matchHeadingImageBox bool
	placeholderImages    bool
	blankHeadingImages   bool
}

// NewSlideRenderer creates a new SlideRenderer.
func NewSlideRenderer(imgRenderer *image.ImageRenderer) *SlideRenderer {
	return &SlideRenderer{
		imgRenderer: imgRenderer,
	}
}

// GraphicOverlay represents a pixel-layer graphic sequence (Sixel, Kitty, or iTerm2)
// extracted from the text grid to be painted at exact terminal coordinates after
// Bubble Tea's cell renderer finishes flushing background cells.
type GraphicOverlay struct {
	Col int    // 0-based terminal column
	Row int    // 0-based terminal row
	Seq string // Raw DCS / APC / OSC graphic escape sequence(s)
}

// SlideOverflowInfo reports vertical overflow and active scroll position for a rendered slide.
type SlideOverflowInfo struct {
	TotalLines   int
	VisibleLines int
	ScrollOffset int
	MaxScroll    int
}

// SlideRenderResult bundles the rendered slide cells, pixel-layer overlays, and overflow metrics.
type SlideRenderResult struct {
	Content  string
	Overlays []GraphicOverlay
	Overflow SlideOverflowInfo
}

// FormatOverlaySequence builds an atomic synchronized terminal escape stream that positions
// and renders extracted graphic overlays without disturbing Ultraviolet's cursor or cell state.
func FormatOverlaySequence(overlays []GraphicOverlay, proto image.Protocol) string {
	if len(overlays) == 0 {
		if proto == image.ProtocolKitty {
			// Ensure any lingering Kitty/Ghostty placements from a previous slide are cleared
			return "\x1b_Ga=d,d=a,q=2\x1b\\"
		}
		return ""
	}

	var sb strings.Builder
	sb.WriteString("\x1b[?2026h") // Begin Synchronized Update
	sb.WriteString("\x1b7")       // Save cursor (DECSC)
	if proto == image.ProtocolKitty {
		sb.WriteString("\x1b_Ga=d,d=a,q=2\x1b\\")
	}
	for _, ov := range overlays {
		row1 := max(1, ov.Row+1)
		col1 := max(1, ov.Col+1)
		sb.WriteString(fmt.Sprintf("\x1b[%d;%dH", row1, col1))
		sb.WriteString(ov.Seq)
	}
	sb.WriteString("\x1b8")       // Restore cursor (DECRC)
	sb.WriteString("\x1b[?2026l") // End Synchronized Update
	return sb.String()
}

// RenderSlide renders a single slide into the given terminal dimensions.
func (sr *SlideRenderer) RenderSlide(slide *parser.Slide, totalPages int, termW, termH int, fullScreen bool, themeOverride string) string {
	rendered, _ := sr.RenderSlideWithOverlays(slide, totalPages, termW, termH, fullScreen, themeOverride)
	return rendered
}

// RenderSlideWithOverlays renders the cell-accurate slide stage and extracts any pixel-layer
// graphic sequences (Sixel, Kitty, iTerm2) along with their exact terminal cell coordinates.
func (sr *SlideRenderer) RenderSlideWithOverlays(slide *parser.Slide, totalPages int, termW, termH int, fullScreen bool, themeOverride string) (string, []GraphicOverlay) {
	return sr.RenderSlideWithStep(slide, totalPages, termW, termH, fullScreen, themeOverride, -1)
}

// RenderSlideCellOnly renders the complete slide purely into terminal cells (crisp text headings
// vertically padded to match vector heading image height, plus blank layout-accurate space for
// pixel-layer images) so slide transitions animate cleanly without coarse HalfBlock flicker.
func (sr *SlideRenderer) RenderSlideCellOnly(slide *parser.Slide, totalPages int, termW, termH int, fullScreen bool, themeOverride string, fragmentStep int) string {
	if sr.imgRenderer != nil && sr.imgRenderer.IsOverlayProtocol() {
		cellSR := NewSlideRenderer(sr.imgRenderer)
		cellSR.matchHeadingImageBox = true
		cellSR.placeholderImages = true
		out, _ := cellSR.RenderSlideWithStep(slide, totalPages, termW, termH, fullScreen, themeOverride, fragmentStep)
		return out
	}
	out, _ := sr.RenderSlideWithStep(slide, totalPages, termW, termH, fullScreen, themeOverride, fragmentStep)
	return out
}

// SlideHasGraphicOverlays reports whether rendering slide under an overlay protocol
// will produce at least one pixel-layer graphic (heading image, background image, or inline image).
func SlideHasGraphicOverlays(slide *parser.Slide) bool {
	if slide == nil {
		return false
	}
	if len(slide.BgImages) > 0 {
		return true
	}
	headingImg := IsHeadingImageEnabled()
	astHasOverlay := func(root ast.Node, fitHeadings map[int]bool) bool {
		if root == nil {
			return false
		}
		headingIdx := 0
		found := false
		_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
			if !entering || found {
				return ast.WalkContinue, nil
			}
			switch node := n.(type) {
			case *ast.Image:
				found = true
				return ast.WalkStop, nil
			case *ast.Heading:
				isFit := fitHeadings != nil && fitHeadings[headingIdx]
				headingIdx++
				if headingImg && (node.Level <= 3 || isFit) {
					found = true
					return ast.WalkStop, nil
				}
			}
			return ast.WalkContinue, nil
		})
		return found
	}

	if len(slide.LayoutBlocks) > 0 {
		for _, blk := range slide.LayoutBlocks {
			if blk.Kind == parser.LayoutBlockMarkdown {
				if astHasOverlay(blk.AST, blk.FitHeadings) {
					return true
				}
			} else {
				for _, cell := range blk.Cells {
					if astHasOverlay(cell.AST, cell.FitHeadings) {
						return true
					}
				}
			}
		}
		return false
	}

	return astHasOverlay(slide.AST, slide.FitHeadings)
}

// RenderSlideFadeTarget renders the cell-only target frame for fade transitions:
// both pixel-layer images and vector heading images reserve exact blank space so the cell fade
// settles seamlessly into the overlay fade-in without a text->blank->image flash.
func (sr *SlideRenderer) RenderSlideFadeTarget(slide *parser.Slide, totalPages int, termW, termH int, fullScreen bool, themeOverride string, fragmentStep int) string {
	if sr.imgRenderer != nil && sr.imgRenderer.IsOverlayProtocol() {
		cellSR := NewSlideRenderer(sr.imgRenderer)
		cellSR.matchHeadingImageBox = true
		cellSR.placeholderImages = true
		cellSR.blankHeadingImages = true
		out, _ := cellSR.RenderSlideWithStep(slide, totalPages, termW, termH, fullScreen, themeOverride, fragmentStep)
		return out
	}
	out, _ := sr.RenderSlideWithStep(slide, totalPages, termW, termH, fullScreen, themeOverride, fragmentStep)
	return out
}

// RenderSlideWithStep renders a slide revealing up to fragmentStep fragmented list items
// (negative values reveal all items).
func (sr *SlideRenderer) RenderSlideWithStep(slide *parser.Slide, totalPages int, termW, termH int, fullScreen bool, themeOverride string, fragmentStep int) (string, []GraphicOverlay) {
	res := sr.RenderSlideFull(slide, totalPages, termW, termH, fullScreen, themeOverride, fragmentStep, 0)
	return res.Content, res.Overlays
}

// RenderSlideFull renders a slide with optional fragment step and vertical scroll offset,
// returning rendered cell output, pixel-layer overlays, and vertical overflow metadata.
func (sr *SlideRenderer) RenderSlideFull(slide *parser.Slide, totalPages int, termW, termH int, fullScreen bool, themeOverride string, fragmentStep int, scrollOffset int) SlideRenderResult {
	if termW < 40 {
		termW = 40
	}
	if termH < 15 {
		termH = 15
	}

	pal := theme.ResolvePalette(slide.Directives, themeOverride)
	isLead := slide.Directives.HasClass("lead")
	isUncover := strings.HasPrefix(strings.ToLower(pal.Name), "uncover")

	bgRGBA, err := theme.ParseHexColor(pal.Background)
	if err != nil {
		bgRGBA = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	}
	fgRGBA, err := theme.ParseHexColor(pal.Foreground)
	if err != nil {
		fgRGBA = color.RGBA{R: 36, G: 41, B: 47, A: 255}
	}

	var surfaceRGBA color.RGBA
	hasSurface := false
	if pal.SurfaceBg != "" {
		if sc, err := theme.ParseHexColor(pal.SurfaceBg); err == nil {
			surfaceRGBA = sc
			hasSurface = true
		}
	}

	// Calculate slide dimensions
	var slideW, slideH int
	if fullScreen {
		slideW = termW
		slideH = termH - 1 // reserve 1 line for bottom status bar
	} else {
		// Aspect ratio in character cells (characters ~1:2 ratio => ~3.5 for 16:9, ~2.65 for 4:3)
		availW := termW - 8
		availH := termH - 4
		if availW < 40 {
			availW = 40
		}
		if availH < 12 {
			availH = 12
		}

		aspectRatio := 3.5
		if strings.TrimSpace(slide.Directives.Size) == "4:3" {
			aspectRatio = 2.65
		}
		targetH := availH
		targetW := int(float64(targetH) * aspectRatio)
		if targetW > availW {
			targetW = availW
			targetH = int(float64(targetW) / aspectRatio)
		}
		slideW = targetW
		slideH = targetH
		if slideW < 40 {
			slideW = 40
		}
		if slideH < 12 {
			slideH = 12
		}
	}

	slideRows := make([]string, slideH)

	padX := 6
	if slideW < 70 {
		padX = 3
	}

	// Collect Split Background Images (e.g. ![bg right:40%], multiple ![bg left], ![bg right vertical])
	// and full-slide background images (![bg]).
	var splitImgs []parser.BgImage
	var splitPos parser.BgPosition
	var fullBgImgs []parser.BgImage
	for _, bg := range slide.BgImages {
		if bg.Position == parser.BgPositionRight || bg.Position == parser.BgPositionLeft {
			if splitPos == "" {
				splitPos = bg.Position
			}
			if bg.Position == splitPos {
				splitImgs = append(splitImgs, bg)
			}
		} else {
			fullBgImgs = append(fullBgImgs, bg)
		}
	}

	var overflowInfo SlideOverflowInfo

	if len(splitImgs) > 0 {
		pct := splitImgs[0].SplitPct
		if pct <= 0 || pct >= 100 {
			pct = 50
		}
		imgW := (slideW * pct) / 100
		paneW := slideW - imgW
		if paneW < 24 {
			paneW = 24
			imgW = max(10, slideW-paneW)
		}

		panePadX := padX
		if paneW < 65 {
			panePadX = 4
		}
		if paneW < 45 {
			panePadX = 2
		}
		textW := paneW - (panePadX * 2)
		if textW < 16 {
			textW = 16
		}

		// Render full-height split background image pane (supports 1 or multiple images, horizontal or vertical)
		imgLines := sr.renderBgImagePane(splitImgs, imgW, slideH, pal.Background)

		// Prepare text pane rows (height slideH)
		paneRows := make([]string, slideH)

		// Body content in text pane: rows 2 .. slideH - 3
		contentStartRow := 2
		contentEndRow := slideH - 2
		contentH := max(1, contentEndRow-contentStartRow)

		bodyLines := renderSlideBodyLines(pal, sr.imgRenderer, slide, textW, contentH, isLead, fragmentStep, sr.matchHeadingImageBox, sr.placeholderImages, sr.blankHeadingImages)
		overflowInfo = layoutBodyWithOverflow(paneRows, bodyLines, contentStartRow, contentH, panePadX, paneW, textW, scrollOffset, isLead, isUncover, pal)

		// Header on row 1 of text pane (plus top scroll indicator if scrolled)
		paneRows[1] = formatSlideHeaderRow(slide.Directives.Header, pal, panePadX, textW, overflowInfo)

		// Footer & Paginate on row slideH - 2 of text pane (plus bottom overflow indicator)
		paneRows[slideH-2] = formatSlideFooterRow(slide, pal, panePadX, textW, overflowInfo)

		// Combine text pane and image pane across all slideH rows
		for r := 0; r < slideH; r++ {
			tLine := paneRows[r]
			tLen := visibleRowWidth(tLine)
			tPad := max(0, paneW-tLen)
			paddedText := tLine + strings.Repeat(" ", tPad)

			var iLine string
			if r < len(imgLines) {
				iLine = imgLines[r]
			}
			iLen := visibleRowWidth(iLine)
			iPad := max(0, imgW-iLen)
			paddedImg := iLine + strings.Repeat(" ", iPad)

			if splitPos == parser.BgPositionRight {
				slideRows[r] = paddedText + paddedImg
			} else {
				slideRows[r] = paddedImg + paddedText
			}
		}
	} else if len(fullBgImgs) > 0 && strings.TrimSpace(slide.CleanContent) == "" {
		// Full-slide background image gallery (image-only slide with ![bg](...))
		imgLines := sr.renderBgImagePane(fullBgImgs, slideW, slideH, pal.Background)
		for r := 0; r < slideH && r < len(imgLines); r++ {
			slideRows[r] = imgLines[r]
		}
	} else {
		// Standard full-width slide layout
		// Main body area: from row 2 to slideH - 3
		contentStartRow := 2
		contentEndRow := slideH - 2
		contentH := max(1, contentEndRow-contentStartRow)

		textW := slideW - (padX * 2)
		if textW < 20 {
			textW = 20
		}
		bodyLines := renderSlideBodyLines(pal, sr.imgRenderer, slide, textW, contentH, isLead, fragmentStep, sr.matchHeadingImageBox, sr.placeholderImages, sr.blankHeadingImages)
		overflowInfo = layoutBodyWithOverflow(slideRows, bodyLines, contentStartRow, contentH, padX, slideW, textW, scrollOffset, isLead, isUncover, pal)

		// Header at row 1 (shown on all slides including lead, matching official Marp)
		slideRows[1] = formatSlideHeaderRow(slide.Directives.Header, pal, padX, textW, overflowInfo)

		// Footer & Paginate at row slideH - 2 (shown on all slides including lead, matching official Marp)
		slideRows[slideH-2] = formatSlideFooterRow(slide, pal, padX, textW, overflowInfo)
	}

	stageH := termH - 1
	startX := 0
	startY := 0
	if !fullScreen {
		startX = max(0, (termW-slideW)/2)
		startY = max(0, (stageH-slideH)/2)
	}

	// Extract pixel-layer graphic sequences (Sixel, Kitty, iTerm2) with their exact
	// terminal coordinates BEFORE cell composition, so compositeSlideRow paints the full
	// slide background cleanly underneath without black bars or cell-erase collisions.
	var overlays []GraphicOverlay
	for y := 0; y < slideH; y++ {
		cleanRow, rowOverlays := extractRowGraphics(slideRows[y], startX, startY+y)
		if len(rowOverlays) > 0 {
			overlays = append(overlays, rowOverlays...)
		}
		slideRows[y] = compositeSlideRow(cleanRow, y, slideH, slideW, bgRGBA, surfaceRGBA, hasSurface, fgRGBA)
	}

	if fullScreen {
		return SlideRenderResult{
			Content:  strings.Join(slideRows, "\n"),
			Overlays: overlays,
			Overflow: overflowInfo,
		}
	}

	// Theater Stage with Soft Drop Shadow
	const ansiReset = "\x1b[0m"
	stageRows := make([]string, stageH)

	stageBgAnsi := "\x1b[48;2;11;13;18m" // Deep theater backdrop (#0B0D12)
	shadowFgAnsi := "\x1b[38;2;4;5;8m"   // Crisp drop shadow

	for y := 0; y < stageH; y++ {
		if y < startY || y > startY+slideH {
			stageRows[y] = stageBgAnsi + strings.Repeat(" ", termW) + ansiReset
		} else if y >= startY && y < startY+slideH {
			slideIdx := y - startY
			leftPad := strings.Repeat(" ", startX)
			slideRow := slideRows[slideIdx]

			rightShadow := ""
			remainingW := termW - startX - slideW
			if remainingW > 0 {
				if slideIdx > 0 {
					rightShadow = shadowFgAnsi + stageBgAnsi + "▌" + ansiReset
					remainingW--
				}
			}
			if remainingW < 0 {
				remainingW = 0
			}
			rightPad := strings.Repeat(" ", remainingW)

			stageRows[y] = stageBgAnsi + leftPad + ansiReset + slideRow + rightShadow + stageBgAnsi + rightPad + ansiReset
		} else if y == startY+slideH {
			leftPad := strings.Repeat(" ", startX+1)
			botShadow := shadowFgAnsi + stageBgAnsi + strings.Repeat("▀", slideW) + ansiReset
			remainingW := termW - startX - 1 - slideW
			if remainingW < 0 {
				remainingW = 0
			}
			rightPad := strings.Repeat(" ", remainingW)
			stageRows[y] = stageBgAnsi + leftPad + botShadow + stageBgAnsi + rightPad + ansiReset
		}
	}

	return SlideRenderResult{
		Content:  strings.Join(stageRows, "\n"),
		Overlays: overlays,
		Overflow: overflowInfo,
	}
}

// extractRowGraphics scans a slide row for DCS (Sixel), APC (Kitty/Ghostty), or OSC 1337 (iTerm2)
// graphic escape sequences, records their 0-based terminal column/row coordinates, and returns
// the stripped text row so underlying background cells are painted cleanly across the entire row.
func extractRowGraphics(rawRow string, baseCol, absRow int) (string, []GraphicOverlay) {
	if !hasInlineGraphics(rawRow) {
		return rawRow, nil
	}

	var clean strings.Builder
	var overlays []GraphicOverlay
	col := 0
	i := 0
	n := len(rawRow)

	findStringTerminator := func(start int) int {
		j := start
		for j < n {
			if rawRow[j] == 0x07 || rawRow[j] == 0x9c {
				return j + 1
			}
			if rawRow[j] == '\x1b' && j+1 < n && rawRow[j+1] == '\\' {
				return j + 2
			}
			j++
		}
		return n
	}

	for i < n {
		if rawRow[i] == '\x1b' {
			if i+1 >= n {
				clean.WriteByte('\x1b')
				i++
				continue
			}
			second := rawRow[i+1]
			switch second {
			case 'P': // Sixel DCS
				end := findStringTerminator(i + 2)
				overlays = append(overlays, GraphicOverlay{
					Col: baseCol + col,
					Row: absRow,
					Seq: rawRow[i:end],
				})
				i = end
				continue

			case '_': // Kitty / Ghostty APC (coalesce consecutive chunks)
				if i+2 < n && rawRow[i+2] == 'G' {
					start := i
					end := findStringTerminator(i + 3)
					for end+2 < n && rawRow[end] == '\x1b' && rawRow[end+1] == '_' && rawRow[end+2] == 'G' {
						end = findStringTerminator(end + 3)
					}
					overlays = append(overlays, GraphicOverlay{
						Col: baseCol + col,
						Row: absRow,
						Seq: rawRow[start:end],
					})
					i = end
					continue
				}
				end := findStringTerminator(i + 2)
				clean.WriteString(rawRow[i:end])
				i = end
				continue

			case ']': // iTerm2 OSC 1337
				end := findStringTerminator(i + 2)
				if strings.HasPrefix(rawRow[i+2:], "1337;") {
					overlays = append(overlays, GraphicOverlay{
						Col: baseCol + col,
						Row: absRow,
						Seq: rawRow[i:end],
					})
				} else {
					clean.WriteString(rawRow[i:end])
				}
				i = end
				continue

			case '[': // CSI sequence (SGR etc.): keep in clean row, zero width
				j := i + 2
				for j < n && !(rawRow[j] >= 0x40 && rawRow[j] <= 0x7E) {
					j++
				}
				if j < n {
					j++
				}
				clean.WriteString(rawRow[i:j])
				i = j
				continue

			default:
				end := min(n, i+2)
				clean.WriteString(rawRow[i:end])
				i = end
				continue
			}
		}

		nextEsc := strings.IndexByte(rawRow[i:], '\x1b')
		var seg string
		if nextEsc == -1 {
			seg = rawRow[i:]
			i = n
		} else {
			seg = rawRow[i : i+nextEsc]
			i += nextEsc
		}
		clean.WriteString(seg)
		gr := uniseg.NewGraphemes(seg)
		for gr.Next() {
			col += lipgloss.Width(gr.Str())
		}
	}

	return clean.String(), overlays
}

func computeVerticalStart(bodyLineCount, contentH int, isLead, isUncover, centerContent bool) int {
	if bodyLineCount >= contentH {
		return 0
	}
	if isLead || isUncover || centerContent {
		return (contentH - bodyLineCount) / 2
	}
	// Top-aligned themes (e.g. Gaia): balanced upper-third placement matching Marp's large typography visual weight
	margin := (contentH - bodyLineCount) / 3
	if margin < 1 {
		margin = 1
	}
	if margin > 4 {
		margin = 4
	}
	return margin
}

func truncateText(s string, maxW int) string {
	if maxW <= 0 || lipgloss.Width(s) <= maxW {
		return s
	}
	if maxW <= 3 {
		return ansi.Truncate(s, maxW, "")
	}
	return ansi.Truncate(s, maxW, "...")
}

// compositeSlideRow parses SGR sequences across a slide row, guaranteeing that:
//  1. Any bare reset (\x1b[m or \x1b[0m) or default color restore (\x1b[39m / \x1b[49m) seamlessly falls back
//     to the slide's background and foreground color instead of leaking terminal black.
//  2. Custom backgrounds (code blocks, inline code badges, table cells, half-block images) are preserved intact.
//  3. Themes with a 135deg diagonal background (like Marp Gaia) render an authentic diagonal two-tone split.
//  4. Every row is padded to exact slideW visual width.
func compositeSlideRow(rawRow string, y, slideH, slideW int, bgMain, bgSurface color.RGBA, hasSurface bool, fgDefault color.RGBA) string {
	mainBgSeq := fmt.Sprintf("\x1b[48;2;%d;%d;%dm", bgMain.R, bgMain.G, bgMain.B)
	surfaceBgSeq := mainBgSeq
	if hasSurface {
		surfaceBgSeq = fmt.Sprintf("\x1b[48;2;%d;%d;%dm", bgSurface.R, bgSurface.G, bgSurface.B)
	}
	defaultFgSeq := fmt.Sprintf("\x1b[38;2;%d;%d;%dm", fgDefault.R, fgDefault.G, fgDefault.B)

	slideBgAt := func(col int) string {
		if hasSurface && slideW > 0 && slideH > 0 {
			// 135deg diagonal split at 50%: upper-left triangle uses surfaceBgSeq, lower-right uses mainBgSeq
			if col*slideH+y*slideW < slideW*slideH {
				return surfaceBgSeq
			}
		}
		return mainBgSeq
	}

	var out strings.Builder
	var curFg, curBg, curStyle string
	var emittedBg, emittedFg, emittedStyle string
	initialized := false

	emitState := func(targetBg, targetFg, targetStyle string) {
		if !initialized || targetBg != emittedBg || targetFg != emittedFg || targetStyle != emittedStyle {
			out.WriteString("\x1b[0m")
			out.WriteString(targetBg)
			out.WriteString(targetFg)
			out.WriteString(targetStyle)
			emittedBg = targetBg
			emittedFg = targetFg
			emittedStyle = targetStyle
			initialized = true
		}
	}

	col := 0
	i := 0
	n := len(rawRow)

	for i < n {
		if rawRow[i] == '\x1b' {
			if i+1 >= n {
				out.WriteByte('\x1b')
				i++
				continue
			}

			second := rawRow[i+1]
			switch second {
			case '[':
				// CSI sequence: ESC [ ... FinalByte (0x40-0x7E / '@'-'~')
				j := i + 2
				for j < n && !(rawRow[j] >= 0x40 && rawRow[j] <= 0x7E) {
					j++
				}
				if j < n {
					cmd := rawRow[j]
					params := rawRow[i+2 : j]
					if cmd == 'm' {
						applySGRParams(params, &curFg, &curBg, &curStyle)
					}
					i = j + 1
				} else {
					i = n
				}
				continue

			case 'P', '_', '^':
				// DCS (ESC P - Sixel etc), APC (ESC _ - Kitty etc), PM (ESC ^)
				// Terminated by ST (ESC \ or 0x9c) or BEL (\x07)
				j := i + 2
				foundST := false
				for j < n {
					if rawRow[j] == 0x07 || rawRow[j] == 0x9c {
						j++
						foundST = true
						break
					}
					if rawRow[j] == '\x1b' && j+1 < n && rawRow[j+1] == '\\' {
						j += 2
						foundST = true
						break
					}
					j++
				}
				if !foundST {
					j = n
				}
				// Pass through graphic escape sequence directly
				out.WriteString(rawRow[i:j])
				i = j
				continue

			case ']':
				// OSC sequence: ESC ] ... (BEL \x07 or ST ESC \)
				j := i + 2
				foundEnd := false
				for j < n {
					if rawRow[j] == 0x07 || rawRow[j] == 0x9c {
						j++
						foundEnd = true
						break
					}
					if rawRow[j] == '\x1b' && j+1 < n && rawRow[j+1] == '\\' {
						j += 2
						foundEnd = true
						break
					}
					j++
				}
				if !foundEnd {
					j = n
				}
				out.WriteString(rawRow[i:j])
				i = j
				continue

			default:
				// Other 2-byte escape sequences (ESC Fe, ESC Fs, etc.)
				out.WriteString(rawRow[i : i+2])
				i += 2
				continue
			}
		}

		// Find next ANSI escape to extract plain text segment
		nextEsc := strings.IndexByte(rawRow[i:], '\x1b')
		var segment string
		if nextEsc == -1 {
			segment = rawRow[i:]
			i = n
		} else {
			segment = rawRow[i : i+nextEsc]
			i += nextEsc
		}

		// Iterate grapheme clusters in segment
		gr := uniseg.NewGraphemes(segment)
		for gr.Next() {
			cluster := gr.Str()
			cw := lipgloss.Width(cluster)
			targetBg := curBg
			if targetBg == "" {
				targetBg = slideBgAt(col)
			}
			targetFg := curFg
			if targetFg == "" {
				targetFg = defaultFgSeq
			}
			emitState(targetBg, targetFg, curStyle)
			out.WriteString(cluster)
			col += cw
		}
	}

	// Pad remaining cells to exact slideW.
	// If the row contains inline graphics protocols (Sixel, Kitty, iTerm2),
	// do not append blank space padding that could overwrite/erase the graphical raster.
	if !hasInlineGraphics(rawRow) {
		actualW := lipgloss.Width(rawRow)
		rem := slideW - actualW
		for p := 0; p < rem; p++ {
			targetBg := slideBgAt(col)
			emitState(targetBg, defaultFgSeq, "")
			out.WriteByte(' ')
			col++
		}
	}

	out.WriteString("\x1b[0m")
	return out.String()
}

// hasInlineGraphics checks whether a row contains Sixel, Kitty, or iTerm2 graphic escape sequences.
func hasInlineGraphics(s string) bool {
	return strings.Contains(s, "\x1bP") || strings.Contains(s, "\x1b_G") || strings.Contains(s, "\x1b]1337")
}

func applySGRParams(params string, curFg, curBg, curStyle *string) {
	if params == "" || params == "0" {
		*curFg = ""
		*curBg = ""
		*curStyle = ""
		return
	}

	parts := strings.Split(params, ";")
	for k := 0; k < len(parts); k++ {
		p := parts[k]
		switch p {
		case "", "0":
			*curFg = ""
			*curBg = ""
			*curStyle = ""
		case "1", "2", "3", "4", "9":
			token := "\x1b[" + p + "m"
			if !strings.Contains(*curStyle, token) {
				*curStyle += token
			}
		case "22":
			*curStyle = strings.ReplaceAll(*curStyle, "\x1b[1m", "")
			*curStyle = strings.ReplaceAll(*curStyle, "\x1b[2m", "")
		case "23":
			*curStyle = strings.ReplaceAll(*curStyle, "\x1b[3m", "")
		case "24":
			*curStyle = strings.ReplaceAll(*curStyle, "\x1b[4m", "")
		case "29":
			*curStyle = strings.ReplaceAll(*curStyle, "\x1b[9m", "")
		case "39":
			*curFg = ""
		case "49":
			*curBg = ""
		case "38":
			if k+1 < len(parts) && parts[k+1] == "2" && k+4 < len(parts) {
				*curFg = fmt.Sprintf("\x1b[38;2;%s;%s;%sm", parts[k+2], parts[k+3], parts[k+4])
				k += 4
			} else if k+1 < len(parts) && parts[k+1] == "5" && k+2 < len(parts) {
				*curFg = fmt.Sprintf("\x1b[38;5;%sm", parts[k+2])
				k += 2
			}
		case "48":
			if k+1 < len(parts) && parts[k+1] == "2" && k+4 < len(parts) {
				*curBg = fmt.Sprintf("\x1b[48;2;%s;%s;%sm", parts[k+2], parts[k+3], parts[k+4])
				k += 4
			} else if k+1 < len(parts) && parts[k+1] == "5" && k+2 < len(parts) {
				*curBg = fmt.Sprintf("\x1b[48;5;%sm", parts[k+2])
				k += 2
			}
		}
	}
}

func bgImageFilter(bg parser.BgImage) image.ImageFilter {
	return image.ImageFilter{
		Opacity:    bg.Opacity,
		Brightness: bg.Brightness,
		Blur:       bg.Blur,
		Contrast:   bg.Contrast,
		Grayscale:  bg.Grayscale,
		Sepia:      bg.Sepia,
		Invert:     bg.Invert,
		Saturate:   bg.Saturate,
		HueRotate:  bg.HueRotate,
	}
}

func shouldShowPaginate(slide *parser.Slide) bool {
	if slide == nil {
		return false
	}
	if slide.PageTotal > 0 {
		return slide.ShowPaginate
	}
	return slide.Directives.Paginate
}

func effectivePageNumber(slide *parser.Slide) int {
	if slide == nil {
		return 1
	}
	if slide.PageTotal > 0 && slide.PageNumber > 0 {
		return slide.PageNumber
	}
	return slide.Index
}

// renderBgImagePane renders one or more Marp background images into paneW x paneH rows.
// Multiple images are arranged horizontally by default, or vertically when any image has Vertical set.
func (sr *SlideRenderer) renderBgImagePane(imgs []parser.BgImage, paneW, paneH int, bgHex string) []string {
	rows := make([]string, paneH)
	if sr.placeholderImages || sr.imgRenderer == nil || len(imgs) == 0 || paneW <= 0 || paneH <= 0 {
		return rows
	}

	renderOne := func(bg parser.BgImage, w, h int) []string {
		res := make([]string, max(0, h))
		if w <= 0 || h <= 0 {
			return res
		}
		flt := bgImageFilter(bg)
		if bg.Fit {
			out, usedW, usedH, err := sr.imgRenderer.RenderContainWithFilter(bg.URL, w, h, bgHex, flt)
			if out == "" {
				return res
			}
			topPad := max(0, (h-usedH)/2)
			leftPad := max(0, (w-usedW)/2)
			padStr := ""
			if leftPad > 0 {
				padStr = strings.Repeat(" ", leftPad)
			}
			if err == nil && sr.imgRenderer.IsOverlayProtocol() {
				if topPad < h {
					res[topPad] = padStr + out
				}
				return res
			}
			lines := strings.Split(out, "\n")
			for i := 0; i < len(lines) && topPad+i < h; i++ {
				res[topPad+i] = padStr + lines[i]
			}
			return res
		}

		out, _ := sr.imgRenderer.RenderCoverWithFilter(bg.URL, w, h, bgHex, flt)
		lines := strings.Split(out, "\n")
		for i := 0; i < h && i < len(lines); i++ {
			res[i] = lines[i]
		}
		return res
	}

	if len(imgs) == 1 {
		return renderOne(imgs[0], paneW, paneH)
	}

	vertical := false
	for _, bg := range imgs {
		if bg.Vertical {
			vertical = true
			break
		}
	}

	if vertical {
		rowCursor := 0
		for idx, bg := range imgs {
			rem := paneH - rowCursor
			if rem <= 0 {
				break
			}
			slotH := paneH / len(imgs)
			if idx == len(imgs)-1 {
				slotH = rem
			}
			if slotH <= 0 {
				continue
			}
			subLines := renderOne(bg, paneW, slotH)
			for i := 0; i < slotH && rowCursor+i < paneH; i++ {
				rows[rowCursor+i] = subLines[i]
			}
			rowCursor += slotH
		}
		return rows
	}

	// Horizontal tiling across paneW
	colParts := make([][]string, len(imgs))
	colWidths := make([]int, len(imgs))
	usedW := 0
	for idx, bg := range imgs {
		rem := paneW - usedW
		if rem <= 0 {
			break
		}
		slotW := paneW / len(imgs)
		if idx == len(imgs)-1 {
			slotW = rem
		}
		colWidths[idx] = slotW
		colParts[idx] = renderOne(bg, slotW, paneH)
		usedW += slotW
	}

	for r := 0; r < paneH; r++ {
		var sb strings.Builder
		for idx := range imgs {
			slotW := colWidths[idx]
			if slotW <= 0 {
				continue
			}
			line := ""
			if r < len(colParts[idx]) {
				line = colParts[idx][r]
			}
			sb.WriteString(line)
			if pad := slotW - visibleRowWidth(line); pad > 0 {
				sb.WriteString(strings.Repeat(" ", pad))
			}
		}
		rows[r] = sb.String()
	}
	return rows
}

func renderSlideBodyLines(pal theme.Palette, imgR *image.ImageRenderer, slide *parser.Slide, textW, contentH int, isLead bool, fragmentStep int, matchHeadingImageBox, placeholderImages, blankHeadingImages bool) []string {
	mdRenderer := NewMarkdownRenderer(pal, imgR, textW, isLead)
	mdRenderer.SetHeight(contentH)
	mdRenderer.SetFragmentStep(fragmentStep)
	mdRenderer.SetMatchHeadingImageBox(matchHeadingImageBox)
	mdRenderer.SetPlaceholderImages(placeholderImages)
	mdRenderer.SetBlankHeadingImages(blankHeadingImages)
	mdRenderer.SetFitHeadings(slide.FitHeadings)
	var bodyText string
	if len(slide.LayoutBlocks) > 0 {
		bodyText = mdRenderer.RenderLayoutBlocks(slide.LayoutBlocks)
	} else {
		bodyText = mdRenderer.RenderNode(slide.AST, slide.Source)
	}
	lines := strings.Split(bodyText, "\n")
	if len(lines) <= contentH {
		return lines
	}
	return compactBlankLines(lines, contentH)
}

func compactBlankLines(lines []string, targetH int) []string {
	excess := len(lines) - targetH
	if excess <= 0 {
		return lines
	}
	drop := make([]bool, len(lines))
	// Prefer dropping blank lines near the bottom (e.g., around padded code blocks) first
	for i := len(lines) - 1; i >= 4 && excess > 0; i-- {
		if strings.TrimSpace(lines[i]) == "" {
			drop[i] = true
			excess--
		}
	}
	out := make([]string, 0, len(lines))
	for i, l := range lines {
		if !drop[i] {
			out = append(out, l)
		}
	}
	return out
}

func overflowAccentHex(pal theme.Palette) string {
	if pal.IsDark {
		return "#FBBF24"
	}
	return "#D97706"
}

// layoutBodyWithOverflow places bodyLines into targetRows[contentStartRow : contentStartRow+contentH],
// applying vertical scrolling when bodyLines exceeds contentH, guarding clipped pixel-layer overlays,
// and drawing a subtle vertical scrollbar in the right margin whenever overflow occurs.
func layoutBodyWithOverflow(
	targetRows []string,
	bodyLines []string,
	contentStartRow, contentH, padX, paneW, textW, scrollOffset int,
	isLead, isUncover bool,
	pal theme.Palette,
) SlideOverflowInfo {
	totalLines := len(bodyLines)
	maxScroll := max(0, totalLines-contentH)
	clamped := max(0, min(scrollOffset, maxScroll))
	visibleEnd := min(totalLines, clamped+contentH)
	visible := bodyLines[clamped:visibleEnd]

	info := SlideOverflowInfo{
		TotalLines:   totalLines,
		VisibleLines: contentH,
		ScrollOffset: clamped,
		MaxScroll:    maxScroll,
	}

	startR := computeVerticalStart(len(visible), contentH, isLead, isUncover, pal.CenterContent)
	warnHex := overflowAccentHex(pal)
	leftPad := strings.Repeat(" ", padX)

	for i := 0; i < len(visible) && (startR+i) < contentH; i++ {
		line := visible[i]
		// Guard against pixel-layer graphics whose bottom rows extend past the clipped viewport:
		// replace with a clean notice so graphics do not bleed over the footer or status bar.
		if maxScroll > 0 && hasInlineGraphics(line) {
			span := 1
			for k := clamped + i + 1; k < totalLines && bodyLines[k] == "\x1b[0m"; k++ {
				span++
			}
			if clamped+i+span > visibleEnd && span <= contentH {
				notice := "▼ [image clipped — press J / Shift+↓ to scroll]"
				if textW < lipgloss.Width(notice) {
					notice = "▼ [image clipped — J/Shift+↓]"
				}
				line = fgAnsiHex(warnHex) + "\x1b[1m" + truncateText(notice, textW) + "\x1b[0m"
			}
		}
		targetRows[contentStartRow+startR+i] = leftPad + line
	}

	// Draw subtle vertical scrollbar in right margin when overflowing
	if maxScroll > 0 && padX >= 2 && paneW > 4 {
		barCol := paneW - 2
		thumbH := max(1, int(math.Round(float64(contentH)*float64(contentH)/float64(totalLines))))
		if thumbH > contentH {
			thumbH = contentH
		}
		thumbStart := 0
		if contentH > thumbH {
			thumbStart = int(math.Round(float64(clamped) / float64(maxScroll) * float64(contentH-thumbH)))
		}
		trackColor := pal.TableBorder
		if trackColor == "" {
			trackColor = pal.Muted
		}
		trackGlyph := fgAnsiHex(trackColor) + "│" + "\x1b[0m"
		thumbGlyph := fgAnsiHex(warnHex) + "┃" + "\x1b[0m"

		for i := 0; i < contentH; i++ {
			rowIdx := contentStartRow + i
			row := targetRows[rowIdx]
			w := visibleRowWidth(row)
			if w >= barCol {
				continue
			}
			glyph := trackGlyph
			if i >= thumbStart && i < thumbStart+thumbH {
				glyph = thumbGlyph
			}
			targetRows[rowIdx] = row + strings.Repeat(" ", barCol-w) + glyph
		}
	}

	return info
}

func formatSlideHeaderRow(header string, pal theme.Palette, padX, textW int, ov SlideOverflowInfo) string {
	topBadge := ""
	if ov.MaxScroll > 0 && ov.ScrollOffset > 0 {
		label := fmt.Sprintf("▲ +%d lines", ov.ScrollOffset)
		if textW < 34 {
			label = fmt.Sprintf("▲ +%d", ov.ScrollOffset)
		}
		topBadge = fgAnsiHex(overflowAccentHex(pal)) + "\x1b[1m" + label + "\x1b[0m"
	}

	headerLeft := ""
	if header != "" {
		maxHeaderW := textW
		if topBadge != "" {
			maxHeaderW = max(8, textW-lipgloss.Width(topBadge)-2)
		}
		headerLeft = truncateText(RenderInlineMarkdown(header, pal, pal.Muted), maxHeaderW)
	}

	if headerLeft == "" && topBadge == "" {
		return ""
	}
	if topBadge == "" {
		return strings.Repeat(" ", padX) + headerLeft
	}
	hlw := lipgloss.Width(headerLeft)
	tbw := lipgloss.Width(topBadge)
	gap := max(1, textW-hlw-tbw)
	return strings.Repeat(" ", padX) + headerLeft + strings.Repeat(" ", gap) + topBadge
}

func formatSlideFooterRow(slide *parser.Slide, pal theme.Palette, padX, textW int, ov SlideOverflowInfo) string {
	footerRight := ""
	if shouldShowPaginate(slide) {
		pageTxt := fmt.Sprintf("%d", effectivePageNumber(slide))
		footerRight = fgAnsiHex(pal.Muted) + "\x1b[1m" + pageTxt + "\x1b[0m"
	}

	overflowBadge := ""
	if ov.MaxScroll > 0 {
		below := ov.MaxScroll - ov.ScrollOffset
		var label string
		if below > 0 {
			switch {
			case textW >= 54:
				label = fmt.Sprintf("▼ +%d lines (J/Shift+↓)", below)
			case textW >= 32:
				label = fmt.Sprintf("▼ +%d lines", below)
			default:
				label = fmt.Sprintf("▼ +%d", below)
			}
		} else {
			if textW >= 40 {
				label = "▲ end (K/Shift+↑)"
			} else {
				label = "▲ end"
			}
		}
		overflowBadge = fgAnsiHex(overflowAccentHex(pal)) + "\x1b[1m" + label + "\x1b[0m"
	}

	rightPart := footerRight
	if overflowBadge != "" {
		if footerRight != "" {
			rightPart = overflowBadge + "  " + footerRight
		} else {
			rightPart = overflowBadge
		}
	}

	footerLeft := ""
	if slide.Directives.Footer != "" {
		rw := lipgloss.Width(rightPart)
		maxLeftW := max(8, textW-rw-2)
		if rw == 0 {
			maxLeftW = max(8, textW-6)
		}
		footerLeft = truncateText(RenderInlineMarkdown(slide.Directives.Footer, pal, pal.Muted), maxLeftW)
	}

	if footerLeft == "" && rightPart == "" {
		return ""
	}
	flw := lipgloss.Width(footerLeft)
	frw := lipgloss.Width(rightPart)
	gap := max(1, textW-flw-frw)
	return strings.Repeat(" ", padX) + footerLeft + strings.Repeat(" ", gap) + rightPart
}
