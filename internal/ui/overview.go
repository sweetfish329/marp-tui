package ui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/sweetfish329/marp-tui/internal/parser"
	"github.com/sweetfish329/marp-tui/internal/theme"
	"github.com/yuin/goldmark/ast"
)

// ExtractSlideTitle extracts the first heading or first line of a slide.
func ExtractSlideTitle(slide *parser.Slide) string {
	if slide.AST != nil {
		for child := slide.AST.FirstChild(); child != nil; child = child.NextSibling() {
			if h, ok := child.(*ast.Heading); ok {
				var sb strings.Builder
				for c := h.FirstChild(); c != nil; c = c.NextSibling() {
					if t, ok := c.(*ast.Text); ok {
						sb.Write(t.Segment.Value(slide.Source))
					}
				}
				title := strings.TrimSpace(sb.String())
				if title != "" {
					return title
				}
			}
		}
	}
	// Fallback to first non-empty line
	lines := strings.Split(slide.CleanContent, "\n")
	for _, l := range lines {
		l = strings.TrimSpace(strings.TrimLeft(l, "#* "))
		if l != "" {
			if len(l) > 40 {
				return l[:40] + "..."
			}
			return l
		}
	}
	return fmt.Sprintf("Slide %d", slide.Index)
}

// RenderOverviewModal renders an overlay dialog listing all slides.
func RenderOverviewModal(slides []*parser.Slide, currentIdx int, selectedIdx int, width, height int, pal theme.Palette) string {
	modalW := min(width-8, 70)
	if modalW < 30 {
		modalW = 30
	}
	modalH := min(height-6, 20)
	if modalH < 8 {
		modalH = 8
	}

	modalBg := "#161922"
	modalFg := "#ECEFF4"

	headerStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(pal.Primary)).
		Background(lipgloss.Color("#1F2430")).
		Padding(0, 1).
		Width(modalW - 4).
		Align(lipgloss.Center)

	header := headerStyle.Render("SLIDES")

	// Visible slice
	maxItems := modalH - 4
	if maxItems < 1 {
		maxItems = 1
	}

	start := 0
	if selectedIdx >= maxItems {
		start = selectedIdx - maxItems + 1
	}
	end := min(start+maxItems, len(slides))

	var listSb strings.Builder
	for i := start; i < end; i++ {
		s := slides[i]
		title := ExtractSlideTitle(s)
		prefix := "  "
		if i == currentIdx {
			prefix = "● "
		}
		num := fmt.Sprintf("%2d: ", s.Index)
		itemText := prefix + num + title
		if len(itemText) > modalW-6 {
			itemText = itemText[:modalW-9] + "..."
		}

		itemStyle := lipgloss.NewStyle().Width(modalW - 4)
		if i == selectedIdx {
			itemStyle = itemStyle.
				Background(lipgloss.Color(pal.Primary)).
				Foreground(lipgloss.Color("#FFFFFF")).
				Bold(true)
		} else if i == currentIdx {
			itemStyle = itemStyle.
				Foreground(lipgloss.Color(pal.Primary)).
				Bold(true)
		} else {
			itemStyle = itemStyle.
				Foreground(lipgloss.Color(modalFg))
		}

		listSb.WriteString(itemStyle.Render(itemText))
		if i+1 < end {
			listSb.WriteString("\n")
		}
	}

	footer := lipgloss.NewStyle().
		Width(modalW - 4).
		Background(lipgloss.Color("#1F2430")).
		Foreground(lipgloss.Color("#8B95A5")).
		Align(lipgloss.Center).
		Render("↑/↓ select  enter jump  esc close")

	content := header + "\n\n" + listSb.String() + "\n\n" + footer

	modalStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(pal.Primary)).
		Background(lipgloss.Color(modalBg)).
		Padding(1, 1).
		Width(modalW).
		Height(modalH)

	box := modalStyle.Render(content)
	return solidifyModalBg(box)
}

// RenderHelpModal renders an overlay dialog with key shortcuts.
func RenderHelpModal(width, _ int, pal theme.Palette) string {
	modalW := min(width-8, 60)
	if modalW < 30 {
		modalW = 30
	}

	headerStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(pal.Primary)).
		Background(lipgloss.Color("#1F2430")).
		Padding(0, 1).
		Width(modalW - 4).
		Align(lipgloss.Center)

	header := headerStyle.Render("SHORTCUTS")

	var sb strings.Builder
	keyStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(pal.Secondary)).
		Background(lipgloss.Color("#161922")).
		Bold(true).
		Width(24)

	descStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#ECEFF4")).
		Background(lipgloss.Color("#161922"))

	for _, group := range DefaultPresentationKeyMap().FullHelp() {
		for _, b := range group {
			if !b.Enabled() {
				continue
			}
			h := b.Help()
			line := keyStyle.Render(h.Key) + " " + descStyle.Render(h.Desc)
			sb.WriteString(line + "\n")
		}
	}

	footer := lipgloss.NewStyle().
		Width(modalW - 4).
		Background(lipgloss.Color("#1F2430")).
		Foreground(lipgloss.Color("#8B95A5")).
		Align(lipgloss.Center).
		Render("press any key to close")

	content := header + "\n\n" + strings.TrimRight(sb.String(), "\n") + "\n\n" + footer

	modalStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(pal.Primary)).
		Background(lipgloss.Color("#161922")).
		Padding(1, 1).
		Width(modalW)

	return solidifyModalBg(modalStyle.Render(content))
}

func solidifyModalBg(box string) string {
	const modalBgAnsi = "\x1b[48;2;22;25;34m" // #161922
	const modalFgAnsi = "\x1b[38;2;236;239;244m"
	lines := strings.Split(box, "\n")
	for i, l := range lines {
		fixed := strings.ReplaceAll(l, "\x1b[m", "\x1b[0m"+modalBgAnsi+modalFgAnsi)
		fixed = strings.ReplaceAll(fixed, "\x1b[0m", "\x1b[0m"+modalBgAnsi+modalFgAnsi)
		lines[i] = modalBgAnsi + modalFgAnsi + fixed + "\x1b[0m"
	}
	return strings.Join(lines, "\n")
}
