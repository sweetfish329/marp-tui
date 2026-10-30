package renderer

import (
	"fmt"
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/rivo/uniseg"
	"github.com/sweetfish329/marp-tui/internal/image"
	"github.com/sweetfish329/marp-tui/internal/parser"
	"github.com/sweetfish329/marp-tui/internal/theme"
)

// SlideRenderer coordinates rendering a slide into the terminal window.
type SlideRenderer struct {
	imgRenderer *image.ImageRenderer
}

// NewSlideRenderer creates a new SlideRenderer.
func NewSlideRenderer(imgRenderer *image.ImageRenderer) *SlideRenderer {
	return &SlideRenderer{
		imgRenderer: imgRenderer,
	}
}

// RenderSlide renders a single slide into the given terminal dimensions.
func (sr *SlideRenderer) RenderSlide(slide *parser.Slide, totalPages int, termW, termH int, fullScreen bool, themeOverride string) string {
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
		// 16:9 aspect ratio in character cells (characters ~1:2 ratio => ~3.2 cell ratio)
		availW := termW - 8
		availH := termH - 4
		if availW < 40 {
			availW = 40
		}
		if availH < 12 {
			availH = 12
		}

		targetH := availH
		targetW := int(float64(targetH) * 3.2)
		if targetW > availW {
			targetW = availW
			targetH = int(float64(targetW) / 3.2)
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

	// Check for Split Background Image (e.g. ![bg right:40%])
	var splitImg *parser.BgImage
	for i := range slide.BgImages {
		if slide.BgImages[i].Position == parser.BgPositionRight || slide.BgImages[i].Position == parser.BgPositionLeft {
			splitImg = &slide.BgImages[i]
			break
		}
	}

	if splitImg != nil {
		pct := splitImg.SplitPct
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

		// Render full-height split background image (rows 0 .. slideH-1) just like official Marp
		var imgStr string
		if splitImg.Fit {
			imgStr, _ = sr.imgRenderer.Render(splitImg.URL, imgW, slideH, pal.Background)
		} else {
			imgStr, _ = sr.imgRenderer.RenderCover(splitImg.URL, imgW, slideH, pal.Background)
		}
		imgLines := strings.Split(imgStr, "\n")

		// Prepare text pane rows (height slideH)
		paneRows := make([]string, slideH)

		// Header on row 1 of text pane
		if slide.Directives.Header != "" {
			hdr := truncateText(slide.Directives.Header, textW)
			headerText := fgAnsiHex(pal.Muted) + hdr + "\x1b[0m"
			paneRows[1] = strings.Repeat(" ", panePadX) + headerText
		}

		// Footer & Paginate on row slideH - 2 of text pane
		footerLeft := ""
		if slide.Directives.Footer != "" {
			ftr := truncateText(slide.Directives.Footer, textW-6)
			footerLeft = fgAnsiHex(pal.Muted) + ftr + "\x1b[0m"
		}
		footerRight := ""
		if slide.Directives.Paginate {
			pageTxt := fmt.Sprintf("%d", slide.Index)
			footerRight = fgAnsiHex(pal.Muted) + "\x1b[1m" + pageTxt + "\x1b[0m"
		}
		if footerLeft != "" || footerRight != "" {
			flw := lipgloss.Width(footerLeft)
			frw := lipgloss.Width(footerRight)
			gap := max(1, textW-flw-frw)
			paneRows[slideH-2] = strings.Repeat(" ", panePadX) + footerLeft + strings.Repeat(" ", gap) + footerRight
		}

		// Body content in text pane: rows 2 .. slideH - 3
		contentStartRow := 2
		contentEndRow := slideH - 2
		contentH := max(1, contentEndRow-contentStartRow)

		bodyLines := renderSlideBodyLines(pal, sr.imgRenderer, slide, textW, contentH, isLead)

		startR := computeVerticalStart(len(bodyLines), contentH, isLead, isUncover, pal.CenterContent)
		for i := 0; i < len(bodyLines) && (startR+i) < contentH; i++ {
			paneRows[contentStartRow+startR+i] = strings.Repeat(" ", panePadX) + bodyLines[i]
		}

		// Combine text pane and image pane across all slideH rows
		for r := 0; r < slideH; r++ {
			tLine := paneRows[r]
			tLen := visualWidth(tLine)
			tPad := max(0, paneW-tLen)
			paddedText := tLine + strings.Repeat(" ", tPad)

			var iLine string
			if r < len(imgLines) {
				iLine = imgLines[r]
			}
			iLen := visualWidth(iLine)
			iPad := max(0, imgW-iLen)
			paddedImg := iLine + strings.Repeat(" ", iPad)

			if splitImg.Position == parser.BgPositionRight {
				slideRows[r] = paddedText + paddedImg
			} else {
				slideRows[r] = paddedImg + paddedText
			}
		}
	} else {
		// Standard full-width slide layout
		// Header at row 1 (shown on all slides including lead, matching official Marp)
		if slide.Directives.Header != "" {
			hdr := truncateText(slide.Directives.Header, slideW-(padX*2))
			headerText := fgAnsiHex(pal.Muted) + hdr + "\x1b[0m"
			slideRows[1] = strings.Repeat(" ", padX) + headerText
		}

		// Footer & Paginate at row slideH - 2 (shown on all slides including lead, matching official Marp)
		footerLeft := ""
		if slide.Directives.Footer != "" {
			footerLeft = fgAnsiHex(pal.Muted) + slide.Directives.Footer + "\x1b[0m"
		}

		footerRight := ""
		if slide.Directives.Paginate {
			pageTxt := fmt.Sprintf("%d", slide.Index)
			footerRight = fgAnsiHex(pal.Muted) + "\x1b[1m" + pageTxt + "\x1b[0m"
		}

		if footerLeft != "" || footerRight != "" {
			flw := lipgloss.Width(footerLeft)
			frw := lipgloss.Width(footerRight)
			availableFooterW := slideW - (padX * 2)
			gap := availableFooterW - flw - frw
			if gap < 1 {
				gap = 1
			}
			slideRows[slideH-2] = strings.Repeat(" ", padX) + footerLeft + strings.Repeat(" ", gap) + footerRight
		}

		// Main body area: from row 2 to slideH - 3
		contentStartRow := 2
		contentEndRow := slideH - 2
		contentH := max(1, contentEndRow-contentStartRow)

		textW := slideW - (padX * 2)
		if textW < 20 {
			textW = 20
		}
		bodyLines := renderSlideBodyLines(pal, sr.imgRenderer, slide, textW, contentH, isLead)

		startR := computeVerticalStart(len(bodyLines), contentH, isLead, isUncover, pal.CenterContent)

		for i := 0; i < len(bodyLines) && (startR+i) < contentH; i++ {
			slideRows[contentStartRow+startR+i] = strings.Repeat(" ", padX) + bodyLines[i]
		}
	}

	// Composite every row with cell-accurate background & foreground state machine
	for y := 0; y < slideH; y++ {
		slideRows[y] = compositeSlideRow(slideRows[y], y, slideH, slideW, bgRGBA, surfaceRGBA, hasSurface, fgRGBA)
	}

	if fullScreen {
		return strings.Join(slideRows, "\n")
	}

	// Theater Stage with Soft Drop Shadow
	const ansiReset = "\x1b[0m"
	stageH := termH - 1
	stageRows := make([]string, stageH)

	startX := (termW - slideW) / 2
	startY := (stageH - slideH) / 2
	if startX < 0 {
		startX = 0
	}
	if startY < 0 {
		startY = 0
	}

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

	return strings.Join(stageRows, "\n")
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
		return s[:maxW]
	}
	var sb strings.Builder
	w := 0
	gr := uniseg.NewGraphemes(s)
	for gr.Next() {
		cluster := gr.Str()
		cw := lipgloss.Width(cluster)
		if w+cw > maxW-3 {
			break
		}
		sb.WriteString(cluster)
		w += cw
	}
	sb.WriteString("...")
	return sb.String()
}

// compositeSlideRow parses SGR sequences across a slide row, guaranteeing that:
// 1. Any bare reset (\x1b[m or \x1b[0m) or default color restore (\x1b[39m / \x1b[49m) seamlessly falls back
//    to the slide's background and foreground color instead of leaking terminal black.
// 2. Custom backgrounds (code blocks, inline code badges, table cells, half-block images) are preserved intact.
// 3. Themes with a 135deg diagonal background (like Marp Gaia) render an authentic diagonal two-tone split.
// 4. Every row is padded to exact slideW visual width.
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
		// Check for ANSI CSI sequence \x1b[...
		if rawRow[i] == '\x1b' && i+1 < n && rawRow[i+1] == '[' {
			j := i + 2
			for j < n && !((rawRow[j] >= 'A' && rawRow[j] <= 'Z') || (rawRow[j] >= 'a' && rawRow[j] <= 'z')) {
				j++
			}
			if j < n {
				cmd := rawRow[j]
				params := rawRow[i+2 : j]
				if cmd == 'm' {
					applySGRParams(params, &curFg, &curBg, &curStyle)
				}
				i = j + 1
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
			cw := visualWidth(cluster)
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

	// Pad remaining cells to exact slideW
	actualW := visualWidth(rawRow)
	rem := slideW - actualW
	for p := 0; p < rem; p++ {
		targetBg := slideBgAt(col)
		emitState(targetBg, defaultFgSeq, "")
		out.WriteByte(' ')
		col++
	}

	out.WriteString("\x1b[0m")
	return out.String()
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

func renderSlideBodyLines(pal theme.Palette, imgR *image.ImageRenderer, slide *parser.Slide, textW, contentH int, isLead bool) []string {
	mdRenderer := NewMarkdownRenderer(pal, imgR, textW, isLead)
	bodyText := mdRenderer.RenderNode(slide.AST, slide.Source)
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
