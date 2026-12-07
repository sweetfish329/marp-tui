package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/textinput"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/sweetfish329/marp-tui/internal/config"
	"github.com/sweetfish329/marp-tui/internal/renderer"
	"github.com/sweetfish329/marp-tui/internal/theme"
)

const (
	cfgRowTheme = iota
	cfgRowLayout
	cfgRowTransition
	cfgRowTransitionDuration
	cfgRowImageFade
	cfgRowProtocol
	cfgRowHeadingImage
	cfgRowHeadingFont
	cfgRowSave
	cfgRowCount
)

// ConfigModalState holds interactive state for the Settings / Font Picker modal.
type ConfigModalState struct {
	open          bool
	selectingFont bool
	selectedRow   int
	fonts         []renderer.FontOption
	filteredFonts []renderer.FontOption
	fontIndex     int
	fontInput     textinput.Model
	fontInputInit bool
	statusMsg     string
	statusIsErr   bool
	dirty         bool
	configPath    string
}

func (s *ConfigModalState) ensureFontInput() {
	if s.fontInputInit {
		return
	}
	ti := textinput.New()
	ti.Prompt = " / "
	ti.Placeholder = "filter fonts..."
	ti.CharLimit = 64
	ti.SetVirtualCursor(true)
	st := ti.Styles()
	barBg := lipgloss.Color("#1F2430")
	st.Focused.Prompt = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFD54F")).Background(barBg).Bold(true)
	st.Focused.Text = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFD54F")).Background(barBg)
	st.Focused.Placeholder = lipgloss.NewStyle().Foreground(lipgloss.Color("#6C7689")).Background(barBg)
	ti.SetStyles(st)
	s.fontInput = ti
	s.fontInputInit = true
}

func (s *ConfigModalState) openFontPicker(currentFontPath string) {
	s.ensureFontInput()
	s.fontInput.Reset()
	_ = s.fontInput.Focus()
	s.ensureFontsLoaded(currentFontPath)
	s.selectingFont = true
}

func (s *ConfigModalState) closeFontPicker() {
	s.selectingFont = false
	if s.fontInputInit {
		s.fontInput.Blur()
		s.fontInput.Reset()
	}
}

func (s *ConfigModalState) ensureFontsLoaded(currentFontPath string) {
	if len(s.fonts) == 0 {
		s.fonts = renderer.ListInstalledFonts()
	}
	s.applyFontFilter(currentFontPath)
}

func (s *ConfigModalState) applyFontFilter(selectPath string) {
	query := ""
	if s.fontInputInit {
		query = s.fontInput.Value()
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		s.filteredFonts = s.fonts
	} else {
		filtered := make([]renderer.FontOption, 0, len(s.fonts))
		for _, f := range s.fonts {
			if strings.Contains(strings.ToLower(f.Name), q) || strings.Contains(strings.ToLower(f.Path), q) {
				filtered = append(filtered, f)
			}
		}
		s.filteredFonts = filtered
	}

	if selectPath != "" {
		for i, f := range s.filteredFonts {
			if strings.EqualFold(f.Path, selectPath) {
				s.fontIndex = i
				return
			}
		}
	}
	if s.fontIndex >= len(s.filteredFonts) {
		s.fontIndex = max(0, len(s.filteredFonts)-1)
	}
}

func fontDisplayName(fontPath string) string {
	if strings.TrimSpace(fontPath) == "" {
		return "Auto (OS Default)"
	}
	return filepath.Base(fontPath)
}

// RenderConfigModal renders either the main settings modal or the OS font picker subview.
func RenderConfigModal(state ConfigModalState, cfg config.AppConfig, width, height int, pal theme.Palette) string {
	if state.selectingFont {
		return renderFontPickerModal(state, cfg, width, height, pal)
	}
	return renderMainConfigModal(state, cfg, width, height, pal)
}

func renderMainConfigModal(state ConfigModalState, cfg config.AppConfig, width, height int, pal theme.Palette) string {
	modalW := min(width-6, 76)
	if modalW < 44 {
		modalW = 44
	}
	innerW := modalW - 4

	modalBg := "#161922"
	modalFg := "#ECEFF4"

	headerStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(pal.Primary)).
		Background(lipgloss.Color("#1F2430")).
		Padding(0, 1).
		Width(innerW).
		Align(lipgloss.Center)

	header := headerStyle.Render("SETTINGS")

	themeVal := cfg.Theme
	if themeVal == "" {
		themeVal = "auto"
	}
	layoutVal := "16:9 Card"
	if cfg.FullScreen {
		layoutVal = "Fullscreen"
	}
	normCfg := cfg.Normalized()
	transitionVal := normCfg.Transition
	durationVal := fmt.Sprintf("%dms", normCfg.TransitionDurationMs)
	imageFadeVal := "off"
	if fadeMs := normCfg.ImageFadeMs(); fadeMs > 0 {
		imageFadeVal = fmt.Sprintf("%dms", fadeMs)
	}
	protoVal := cfg.Protocol
	if protoVal == "" {
		protoVal = "auto"
	}
	headingImgVal := "ON"
	if !cfg.HeadingImageEnabled() {
		headingImgVal = "OFF"
	}
	fontVal := fontDisplayName(cfg.FontPath)

	type settingRow struct {
		label string
		value string
		hint  string
	}
	rows := []settingRow{
		{label: "Theme", value: "< " + themeVal + " >", hint: "auto / default / gaia / uncover"},
		{label: "Layout", value: "< " + layoutVal + " >", hint: "16:9 card or fullscreen"},
		{label: "Transition", value: "< " + transitionVal + " >", hint: "none / fade / slide / slide-vertical"},
		{label: "Duration", value: "< " + durationVal + " >", hint: "150 / 250 / 350 / 500 / 700 / 1000 ms"},
		{label: "Image Fade", value: "< " + imageFadeVal + " >", hint: "off / 80 / 110 / 150 / 200 / 300 ms"},
		{label: "Protocol", value: "< " + protoVal + " >", hint: "auto / sixel / kitty / iterm2 / halfblock"},
		{label: "Heading Image", value: "< " + headingImgVal + " >", hint: "Render H1-H3 headings with vector font"},
		{label: "Heading Font", value: fontVal + "  >", hint: "Press Enter to select an OS font"},
		{label: "Save Config", value: "[ Save ]", hint: "Write settings to config.yaml"},
	}

	var listSb strings.Builder
	for i, row := range rows {
		labelW := 18
		lineText := fmt.Sprintf(" %-*s %s", labelW, row.label, row.value)
		if lipgloss.Width(lineText) > innerW-1 {
			lineText = truncateUI(lineText, innerW-1)
		}

		rowStyle := lipgloss.NewStyle().Width(innerW)
		if i == state.selectedRow {
			rowStyle = rowStyle.
				Background(lipgloss.Color(pal.Primary)).
				Foreground(lipgloss.Color("#FFFFFF")).
				Bold(true)
		} else {
			fg := modalFg
			if i == cfgRowSave {
				fg = "#81C784"
			}
			rowStyle = rowStyle.
				Background(lipgloss.Color(modalBg)).
				Foreground(lipgloss.Color(fg))
		}
		listSb.WriteString(rowStyle.Render(lineText))
		if i+1 < len(rows) {
			listSb.WriteString("\n")
		}
	}

	hintText := ""
	if state.selectedRow >= 0 && state.selectedRow < len(rows) {
		hintText = " " + rows[state.selectedRow].hint
	}
	hintLine := lipgloss.NewStyle().
		Width(innerW).
		Background(lipgloss.Color(modalBg)).
		Foreground(lipgloss.Color("#8B95A5")).
		Render(hintText)

	statusText := " " + state.configPath
	statusFg := "#6C7689"
	if state.statusMsg != "" {
		statusText = " " + state.statusMsg
		if state.statusIsErr {
			statusFg = "#FF6B6B"
		} else {
			statusFg = "#81C784"
		}
	} else if state.dirty {
		statusText = " Unsaved changes"
		statusFg = "#FFD54F"
	}
	statusLine := lipgloss.NewStyle().
		Width(innerW).
		Background(lipgloss.Color(modalBg)).
		Foreground(lipgloss.Color(statusFg)).
		Render(truncateUI(statusText, innerW))

	footerHelp := lipgloss.NewStyle().
		Width(innerW).
		Background(lipgloss.Color("#1F2430")).
		Foreground(lipgloss.Color("#8B95A5")).
		Align(lipgloss.Center).
		Render("↑/↓ move  ←/→ change  enter save  esc close")

	content := header + "\n\n" + listSb.String() + "\n\n" + hintLine + "\n" + statusLine + "\n" + footerHelp

	modalStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(pal.Primary)).
		BorderBackground(lipgloss.Color(modalBg)).
		Background(lipgloss.Color(modalBg)).
		Foreground(lipgloss.Color(modalFg)).
		Padding(1, 1)

	return solidifyModalBg(modalStyle.Render(content))
}

func renderFontPickerModal(state ConfigModalState, cfg config.AppConfig, width, height int, pal theme.Palette) string {
	modalW := min(width-6, 82)
	if modalW < 48 {
		modalW = 48
	}
	innerW := modalW - 4
	maxItems := min(max(6, height-12), 16)

	modalBg := "#161922"
	modalFg := "#ECEFF4"

	headerStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(pal.Primary)).
		Background(lipgloss.Color("#1F2430")).
		Padding(0, 1).
		Width(innerW).
		Align(lipgloss.Center)

	header := headerStyle.Render("SELECT FONT")

	countStr := fmt.Sprintf("(%d/%d) ", len(state.filteredFonts), len(state.fonts))
	inputView := " / "
	if state.fontInputInit {
		ti := state.fontInput
		ti.SetWidth(max(8, innerW-lipgloss.Width(countStr)-4))
		inputView = ti.View()
	}
	gapW := max(1, innerW-lipgloss.Width(inputView)-lipgloss.Width(countStr))
	filterLine := lipgloss.NewStyle().
		Width(innerW).
		Background(lipgloss.Color("#1F2430")).
		Foreground(lipgloss.Color("#8B95A5")).
		Render(inputView + strings.Repeat(" ", gapW) + countStr)

	var listSb strings.Builder
	if len(state.filteredFonts) == 0 {
		emptyLine := lipgloss.NewStyle().
			Width(innerW).
			Background(lipgloss.Color(modalBg)).
			Foreground(lipgloss.Color("#8B95A5")).
			Render("  No matching fonts")
		listSb.WriteString(emptyLine)
	} else {
		start := 0
		if state.fontIndex >= maxItems {
			start = state.fontIndex - maxItems + 1
		}
		end := min(start+maxItems, len(state.filteredFonts))

		for i := start; i < end; i++ {
			opt := state.filteredFonts[i]
			marker := "  "
			if strings.EqualFold(opt.Path, cfg.FontPath) {
				marker = "* "
			}
			ext := ""
			if opt.Path != "" {
				ext = "  [" + strings.TrimPrefix(strings.ToLower(filepath.Ext(opt.Path)), ".") + "]"
			}
			lineText := " " + marker + opt.Name + ext
			lineText = truncateUI(lineText, innerW-1)

			rowStyle := lipgloss.NewStyle().Width(innerW)
			if i == state.fontIndex {
				rowStyle = rowStyle.
					Background(lipgloss.Color(pal.Primary)).
					Foreground(lipgloss.Color("#FFFFFF")).
					Bold(true)
			} else {
				rowStyle = rowStyle.
					Background(lipgloss.Color(modalBg)).
					Foreground(lipgloss.Color(modalFg))
			}
			listSb.WriteString(rowStyle.Render(lineText))
			if i+1 < end {
				listSb.WriteString("\n")
			}
		}
	}

	selectedPath := "Auto-detect OS default font"
	if state.fontIndex >= 0 && state.fontIndex < len(state.filteredFonts) && state.filteredFonts[state.fontIndex].Path != "" {
		selectedPath = state.filteredFonts[state.fontIndex].Path
	}
	pathLine := lipgloss.NewStyle().
		Width(innerW).
		Background(lipgloss.Color(modalBg)).
		Foreground(lipgloss.Color("#6C7689")).
		Render(truncateUI(" "+selectedPath, innerW))

	footerHelp := lipgloss.NewStyle().
		Width(innerW).
		Background(lipgloss.Color("#1F2430")).
		Foreground(lipgloss.Color("#8B95A5")).
		Align(lipgloss.Center).
		Render("type filter  ↑/↓ move  enter apply  esc back")

	content := header + "\n" + filterLine + "\n\n" + listSb.String() + "\n\n" + pathLine + "\n" + footerHelp

	modalStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(pal.Primary)).
		BorderBackground(lipgloss.Color(modalBg)).
		Background(lipgloss.Color(modalBg)).
		Foreground(lipgloss.Color(modalFg)).
		Padding(1, 1)

	return solidifyModalBg(modalStyle.Render(content))
}

func truncateUI(s string, maxW int) string {
	if maxW <= 3 || lipgloss.Width(s) <= maxW {
		return s
	}
	return ansi.Truncate(s, maxW, "...")
}
