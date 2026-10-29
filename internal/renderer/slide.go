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

		// Calculate 16:9 staging box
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

	// Inner padding & available space
	innerW := slideW - 4
	innerH := slideH - 2
	if innerW < 20 {
		innerW = 20
	}
	if innerH < 8 {
		innerH = 8
	}

	// Check for Split Background Image (e.g. ![bg right:40%])
	var splitImg *parser.BgImage
	for i := range slide.BgImages {
		if slide.BgImages[i].Position == parser.BgPositionRight || slide.BgImages[i].Position == parser.BgPositionLeft {
			splitImg = &slide.BgImages[i]
			break
		}
	}

	var textW int
	var imgW int
	if splitImg != nil {
		pct := splitImg.SplitPct
		if pct <= 0 || pct >= 100 {
			pct = 50
		}
		imgW = (innerW * pct) / 100
		textW = innerW - imgW - 2
	} else {
		textW = innerW
	}

	// Render Markdown Body
	mdRenderer := NewMarkdownRenderer(pal, sr.imgRenderer, textW, isLead)
	bodyText := mdRenderer.RenderNode(slide.AST, slide.Source)

	// Combine body with split background image if present
	var mainContent string
	if splitImg != nil {
		imgHeight := innerH - 2
		if imgHeight < 4 {
			imgHeight = 4
		}
		renderedImg, _ := sr.imgRenderer.Render(splitImg.URL, imgW, imgHeight, pal.Background)
		imgBlock := lipgloss.NewStyle().
			Width(imgW).
			Height(imgHeight).
			Align(lipgloss.Center, lipgloss.Center).
			Render(renderedImg)

		textBlock := lipgloss.NewStyle().
			Width(textW).
			Render(bodyText)

		if splitImg.Position == parser.BgPositionLeft {
			mainContent = lipgloss.JoinHorizontal(lipgloss.Center, imgBlock, "  ", textBlock)
		} else {
			mainContent = lipgloss.JoinHorizontal(lipgloss.Center, textBlock, "  ", imgBlock)
		}
	} else {
		mainContent = bodyText
	}

	// Header bar
	headerStr := ""
	if slide.Directives.Header != "" && !isLead {
		headerStr = lipgloss.NewStyle().
			Foreground(lipgloss.Color(pal.Muted)).
			Render(slide.Directives.Header)
	}

	// Footer bar & page number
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

	footerBar := ""
	if footerLeft != "" || footerRight != "" {
		gap := innerW - lipgloss.Width(footerLeft) - lipgloss.Width(footerRight)
		if gap < 1 {
			gap = 1
		}
		footerBar = footerLeft + strings.Repeat(" ", gap) + footerRight
	}

	// Assemble slide vertical elements
	vAlign := lipgloss.Top
	hAlign := lipgloss.Left
	if isLead || isUncover {
		vAlign = lipgloss.Center
		hAlign = lipgloss.Center
	}

	var contentWithHeaderFooter string
	if isLead {
		// Lead slide: pure hero content centered
		contentWithHeaderFooter = mainContent
	} else {
		// Top header, middle body, bottom footer
		headerSpace := ""
		if headerStr != "" {
			headerSpace = headerStr + "\n"
		}
		contentWithHeaderFooter = headerSpace + mainContent
		if footerBar != "" {
			contentWithHeaderFooter += "\n\n" + footerBar
		}
	}

	// Fill slide canvas with exact background color
	bgWhitespaceStyle := lipgloss.NewStyle().
		Background(lipgloss.Color(pal.Background)).
		Foreground(lipgloss.Color(pal.Foreground))

	canvas := lipgloss.Place(
		slideW,
		slideH,
		hAlign,
		vAlign,
		contentWithHeaderFooter,
		lipgloss.WithWhitespaceStyle(bgWhitespaceStyle),
	)

	if fullScreen {
		return canvas
	}

	// 16:9 Theatrical card presentation with gradient border & shadow
	borderColors := pal.BorderGradient
	if len(borderColors) < 2 {
		borderColors = []string{pal.Primary, pal.Secondary, pal.Primary}
	}

	var colorList []color.Color
	for _, c := range borderColors {
		colorList = append(colorList, lipgloss.Color(c))
	}

	cardStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForegroundBlend(colorList...).
		Background(lipgloss.Color(pal.Background))

	card := cardStyle.Render(canvas)

	// Add subtle terminal drop shadow (1 cell right & bottom)
	cardWithShadow := addDropShadow(card)

	// Center card in the theater stage
	theaterStage := lipgloss.Place(
		termW,
		termH-1,
		lipgloss.Center,
		lipgloss.Center,
		cardWithShadow,
	)

	return theaterStage
}

// addDropShadow adds a 1-cell subtle shadow to the right and bottom of a box.
func addDropShadow(box string) string {
	lines := strings.Split(box, "\n")
	if len(lines) == 0 {
		return box
	}
	shadowChar := lipgloss.NewStyle().Foreground(lipgloss.Color("#161920")).Render("░")
	w := lipgloss.Width(lines[0])

	var sb strings.Builder
	for _, line := range lines {
		sb.WriteString(line)
		sb.WriteString(shadowChar)
		sb.WriteString("\n")
	}
	// Bottom shadow row
	bottomShadow := strings.Repeat("░", w+1)
	sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("#161920")).Render(" " + bottomShadow))

	return sb.String()
}
