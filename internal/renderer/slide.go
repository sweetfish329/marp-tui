package renderer

import (
	"fmt"
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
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
	isUncover := strings.EqualFold(slide.Directives.Theme, "uncover")

	bgRGBA, err := theme.ParseHexColor(pal.Background)
	if err != nil {
		bgRGBA = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	}
	fgRGBA, err := theme.ParseHexColor(pal.Foreground)
	if err != nil {
		fgRGBA = color.RGBA{R: 36, G: 41, B: 47, A: 255}
	}

	slideBgAnsi := fmt.Sprintf("\x1b[48;2;%d;%d;%dm", bgRGBA.R, bgRGBA.G, bgRGBA.B)
	slideFgAnsi := fmt.Sprintf("\x1b[38;2;%d;%d;%dm", fgRGBA.R, fgRGBA.G, fgRGBA.B)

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

	// Initialize slide lines
	slideRows := make([]string, slideH)

	padX := 6
	if slideW < 70 {
		padX = 3
	}

	// Top row: subtle accent bar if not fullscreen
	if !fullScreen {
		slideRows[0] = lipgloss.NewStyle().
			Foreground(lipgloss.Color(pal.Primary)).
			Render(strings.Repeat("▀", slideW))
	} else {
		slideRows[0] = ""
	}

	// Header row at row 1
	if slide.Directives.Header != "" && !isLead {
		headerText := lipgloss.NewStyle().
			Foreground(lipgloss.Color(pal.Muted)).
			Render(slide.Directives.Header)
		slideRows[1] = strings.Repeat(" ", padX) + headerText
	} else {
		slideRows[1] = ""
	}

	// Footer row at row slideH - 2
	footerLeft := ""
	if slide.Directives.Footer != "" && !isLead {
		footerLeft = lipgloss.NewStyle().
			Foreground(lipgloss.Color(pal.Muted)).
			Render(slide.Directives.Footer)
	}

	footerRight := ""
	if slide.Directives.Paginate && !isLead {
		pageTxt := fmt.Sprintf("%d / %d", slide.Index, totalPages)
		footerRight = lipgloss.NewStyle().
			Foreground(lipgloss.Color(pal.Muted)).
			Bold(true).
			Render(pageTxt)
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
	} else {
		slideRows[slideH-2] = ""
	}

	// Main body area: from row 2 to slideH - 3
	contentStartRow := 2
	contentEndRow := slideH - 2
	contentH := contentEndRow - contentStartRow
	if contentH < 1 {
		contentH = 1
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
		textW := slideW - imgW - padX - 2
		if textW < 20 {
			textW = 20
		}

		// Render cover image
		var imgStr string
		if splitImg.Fit {
			imgStr, _ = sr.imgRenderer.Render(splitImg.URL, imgW, contentH, pal.Background)
		} else {
			imgStr, _ = sr.imgRenderer.RenderCover(splitImg.URL, imgW, contentH, pal.Background)
		}
		imgLines := strings.Split(imgStr, "\n")

		// Render text body
		mdRenderer := NewMarkdownRenderer(pal, sr.imgRenderer, textW, isLead)
		bodyText := mdRenderer.RenderNode(slide.AST, slide.Source)
		bodyLines := strings.Split(bodyText, "\n")

		for r := 0; r < contentH; r++ {
			var tLine string
			if r < len(bodyLines) {
				tLine = bodyLines[r]
			}
			tLen := lipgloss.Width(tLine)
			tPad := textW - tLen
			if tPad < 0 {
				tPad = 0
			}

			var iLine string
			if r < len(imgLines) {
				iLine = imgLines[r]
			}
			iLen := lipgloss.Width(iLine)
			iPad := imgW - iLen
			if iPad < 0 {
				iPad = 0
			}

			if splitImg.Position == parser.BgPositionRight {
				// Text on left, image on right
				rowContent := strings.Repeat(" ", padX) + tLine + strings.Repeat(" ", tPad+2) + iLine + strings.Repeat(" ", iPad)
				slideRows[contentStartRow+r] = rowContent
			} else {
				// Image on left, text on right
				rowContent := iLine + strings.Repeat(" ", iPad+2) + tLine + strings.Repeat(" ", tPad)
				slideRows[contentStartRow+r] = rowContent
			}
		}
	} else {
		// No split image: normal text flow
		textW := slideW - (padX * 2)
		if textW < 20 {
			textW = 20
		}
		mdRenderer := NewMarkdownRenderer(pal, sr.imgRenderer, textW, isLead)
		bodyText := mdRenderer.RenderNode(slide.AST, slide.Source)
		bodyLines := strings.Split(bodyText, "\n")

		// Vertical centering for lead / uncover
		startR := 0
		if isLead || isUncover {
			if len(bodyLines) < contentH {
				startR = (contentH - len(bodyLines)) / 2
			}
		} else if len(bodyLines) < contentH-3 {
			startR = (contentH - len(bodyLines)) / 4
		}

		for i := 0; i < len(bodyLines) && (startR+i) < contentH; i++ {
			line := bodyLines[i]
			if isLead || isUncover {
				lineW := lipgloss.Width(line)
				leftMargin := (slideW - lineW) / 2
				if leftMargin < 0 {
					leftMargin = 0
				}
				slideRows[contentStartRow+startR+i] = strings.Repeat(" ", leftMargin) + line
			} else {
				slideRows[contentStartRow+startR+i] = strings.Repeat(" ", padX) + line
			}
		}
	}

	// Guarantee every row has exact slideW length and 100% solid background color
	const ansiReset = "\x1b[0m"
	for i := 0; i < slideH; i++ {
		row := slideRows[i]
		curW := lipgloss.Width(row)
		if curW < slideW {
			row = row + strings.Repeat(" ", slideW-curW)
		}
		// Re-inject slide background color after every reset
		fixedRow := strings.ReplaceAll(row, ansiReset, ansiReset+slideBgAnsi)
		slideRows[i] = slideBgAnsi + slideFgAnsi + fixedRow + ansiReset
	}

	if fullScreen {
		return strings.Join(slideRows, "\n")
	}

	// Theater Stage with Soft Drop Shadow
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

	stageBgAnsi := "\x1b[48;2;15;17;23m" // #0F1117
	shadowFgAnsi := "\x1b[38;2;6;8;11m"  // Soft drop shadow

	for y := 0; y < stageH; y++ {
		if y < startY || y > startY+slideH {
			// Pure stage row
			stageRows[y] = stageBgAnsi + strings.Repeat(" ", termW) + ansiReset
		} else if y >= startY && y < startY+slideH {
			// Row containing slide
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
			rightPad := strings.Repeat(" ", remainingW)

			stageRows[y] = stageBgAnsi + leftPad + ansiReset + slideRow + rightShadow + stageBgAnsi + rightPad + ansiReset
		} else if y == startY+slideH {
			// Bottom shadow row
			leftPad := strings.Repeat(" ", startX+1)
			botShadow := shadowFgAnsi + stageBgAnsi + strings.Repeat("▄", slideW) + ansiReset
			corner := ""
			remainingW := termW - startX - 1 - slideW
			if remainingW > 0 {
				corner = shadowFgAnsi + stageBgAnsi + "▖" + ansiReset
				remainingW--
			}
			rightPad := strings.Repeat(" ", remainingW)
			stageRows[y] = stageBgAnsi + leftPad + botShadow + corner + rightPad + ansiReset
		}
	}

	return strings.Join(stageRows, "\n")
}
