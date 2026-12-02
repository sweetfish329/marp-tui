package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/sweetfish329/marp-tui/internal/image"
	"github.com/sweetfish329/marp-tui/internal/parser"
	"github.com/sweetfish329/marp-tui/internal/renderer"
	"github.com/sweetfish329/marp-tui/internal/theme"
	"github.com/sweetfish329/marp-tui/internal/watcher"
)

// Messages
type FileChangedMsg struct{}
type ClearReloadMsg struct{}

// FlushOverlayMsg triggers post-flush pixel-layer graphic rendering (Sixel, Kitty, iTerm2)
// once Bubble Tea's cell renderer has finished painting the slide background cells.
type FlushOverlayMsg struct {
	Gen uint64
}

// ViewMode represents the active screen mode of the application.
type ViewMode int

const (
	ModePresentation ViewMode = iota
	ModeFilePicker
	ModeFrontmatterWarning
)

// Model is the Bubble Tea v2 model for the Marp presentation viewer.
type Model struct {
	mode               ViewMode
	filePath           string
	pickerDir          string
	pickerEntries      []PickerEntry
	pickerIndex        int
	pickerErr          string
	hasMarpFrontmatter bool
	hasAnyFrontmatter  bool

	slides          []*parser.Slide
	currentIndex    int
	overviewIndex   int
	width           int
	height          int
	fullScreen      bool
	themeOverride   string
	showOverview    bool
	showHelp        bool
	reloadIndicator string

	parser        *parser.MarpParser
	imgRenderer   *image.ImageRenderer
	slideRenderer *renderer.SlideRenderer
	watcher       *watcher.FileWatcher
	watchCh       chan struct{}

	// Terminal pixel metrics & post-render graphic overlay synchronization
	cellPxW           int
	cellPxH           int
	hasExactCellSize  bool
	detectedAutoProto image.Protocol
	overlayGen        uint64
	pendingOverlays   []renderer.GraphicOverlay
}

// Config provides initial configuration options for the presentation.
type Config struct {
	FilePath      string
	ThemeOverride string
	FullScreen    bool
}

// NewModel creates an initialized presentation or file-picker model.
func NewModel(cfg Config) (*Model, error) {
	p := parser.NewMarpParser()
	target := strings.TrimSpace(cfg.FilePath)
	if target == "" {
		target = "."
	}

	info, err := os.Stat(target)
	if err != nil {
		return nil, fmt.Errorf("path not found %s: %w", target, err)
	}

	m := &Model{
		width:         80,
		height:        24,
		fullScreen:    cfg.FullScreen,
		themeOverride: cfg.ThemeOverride,
		parser:        p,
	}

	if info.IsDir() {
		if err := m.openPicker(target); err != nil {
			return nil, fmt.Errorf("could not read directory %s: %w", target, err)
		}
		return m, nil
	}

	if err := m.loadFile(target); err != nil {
		return nil, err
	}

	return m, nil
}

func (m *Model) openPicker(dir string) error {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		absDir = dir
	}
	entries, err := ScanMarkdownDirectory(absDir, m.parser)
	if err != nil {
		return err
	}
	m.mode = ModeFilePicker
	m.pickerDir = absDir
	m.pickerEntries = entries
	m.pickerIndex = 0
	m.pickerErr = ""
	return nil
}

func (m *Model) loadFile(filePath string) error {
	absPath, err := filepath.Abs(filePath)
	if err == nil {
		filePath = absPath
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("could not read file %s: %w", filePath, err)
	}

	content := string(data)
	fDir, _, fErr := parser.ParseFrontmatter(content)
	hasMarp := false
	hasFM := false
	if fErr == nil {
		hasMarp = fDir.Marp
		hasFM = fDir.HasFrontmatter
	}

	slides, err := m.parser.Parse(content)
	if err != nil {
		return fmt.Errorf("could not parse presentation: %w", err)
	}
	if len(slides) == 0 {
		return fmt.Errorf("presentation contains no slides")
	}

	if m.watcher != nil {
		_ = m.watcher.Close()
		m.watcher = nil
	}

	baseDir := filepath.Dir(filePath)
	imgR := image.NewImageRenderer(baseDir)
	if m.cellPxW > 0 && m.cellPxH > 0 {
		imgR.SetCellSize(m.cellPxW, m.cellPxH)
	}
	if m.detectedAutoProto != "" {
		imgR.UpgradeAutoProtocol(m.detectedAutoProto)
	}
	slideR := renderer.NewSlideRenderer(imgR)

	w, err := watcher.NewFileWatcher(filePath)
	if err != nil {
		w = nil
	}

	m.filePath = filePath
	m.pickerDir = baseDir
	m.slides = slides
	m.currentIndex = 0
	m.overviewIndex = 0
	m.hasMarpFrontmatter = hasMarp
	m.hasAnyFrontmatter = hasFM
	m.imgRenderer = imgR
	m.slideRenderer = slideR
	m.watcher = w

	if hasMarp {
		m.mode = ModePresentation
	} else {
		m.mode = ModeFrontmatterWarning
	}
	return nil
}

// Init initializes the model, probes terminal pixel/graphics capabilities, and starts the file watcher.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(
		m.startWatcherCmd(),
		probeTerminalCmd(),
		m.scheduleOverlayCmd(),
	)
}

// probeTerminalCmd queries cell pixel dimensions (CSI 16 t), window pixel dimensions (CSI 14 t),
// and Primary Device Attributes (CSI c, where attribute 4 indicates Sixel support).
func probeTerminalCmd() tea.Cmd {
	if image.IsInsideMultiplexer() {
		return nil
	}
	return tea.Raw("\x1b[16t\x1b[14t\x1b[c")
}

// scheduleOverlayCmd schedules a post-flush graphic overlay pass after Bubble Tea's 60fps
// cell renderer finishes painting the underlying slide background cells.
func (m *Model) scheduleOverlayCmd() tea.Cmd {
	m.overlayGen++
	gen := m.overlayGen
	return tea.Tick(28*time.Millisecond, func(time.Time) tea.Msg {
		return FlushOverlayMsg{Gen: gen}
	})
}

// refreshSlideCmd clears any stale pixel-layer graphics (Sixel/Kitty/iTerm2) and schedules
// a synchronized post-render overlay draw once the new slide cells are flushed.
func (m *Model) refreshSlideCmd() tea.Cmd {
	if m.imgRenderer != nil && m.imgRenderer.IsOverlayProtocol() {
		return tea.Batch(tea.ClearScreen, m.scheduleOverlayCmd())
	}
	return nil
}

// clearOverlayGraphicsCmd clears pixel-layer graphics when opening modals or switching away.
func (m *Model) clearOverlayGraphicsCmd() tea.Cmd {
	m.overlayGen++ // cancel any in-flight overlay ticks
	if m.imgRenderer == nil || !m.imgRenderer.IsOverlayProtocol() {
		return nil
	}
	if m.imgRenderer.GetProtocol() == image.ProtocolKitty {
		return tea.Batch(tea.ClearScreen, tea.Raw("\x1b_Ga=d,d=a,q=2\x1b\\"))
	}
	return tea.ClearScreen
}

func (m *Model) startWatcherCmd() tea.Cmd {
	if m.watcher != nil {
		m.watchCh = make(chan struct{}, 5)
		_ = m.watcher.Start(func() {
			select {
			case m.watchCh <- struct{}{}:
			default:
			}
		})
		return m.waitForFileChange()
	}
	return nil
}

func (m *Model) waitForFileChange() tea.Cmd {
	return func() tea.Msg {
		if m.watchCh == nil {
			return nil
		}
		<-m.watchCh
		return FileChangedMsg{}
	}
}

// Update handles incoming messages and events.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if !image.IsInsideMultiplexer() {
			return m, tea.Batch(tea.Raw("\x1b[16t\x1b[14t"), m.refreshSlideCmd())
		}
		return m, m.refreshSlideCmd()

	case uv.CellSizeEvent:
		if msg.Width > 0 && msg.Height > 0 {
			m.cellPxW = msg.Width
			m.cellPxH = msg.Height
			m.hasExactCellSize = true
			if m.imgRenderer != nil && m.imgRenderer.SetCellSize(msg.Width, msg.Height) {
				return m, m.refreshSlideCmd()
			}
		}
		return m, nil

	case uv.PixelSizeEvent:
		if !m.hasExactCellSize && msg.Width > 0 && msg.Height > 0 && m.width > 0 && m.height > 0 {
			pxW := msg.Width / m.width
			pxH := msg.Height / m.height
			if pxW > 0 && pxH > 0 {
				m.cellPxW = pxW
				m.cellPxH = pxH
				if m.imgRenderer != nil && m.imgRenderer.SetCellSize(pxW, pxH) {
					return m, m.refreshSlideCmd()
				}
			}
		}
		return m, nil

	case uv.PrimaryDeviceAttributesEvent:
		for _, attr := range msg {
			if attr == 4 { // DEC Sixel Graphics capability
				m.detectedAutoProto = image.ProtocolSixel
				if m.imgRenderer != nil && m.imgRenderer.UpgradeAutoProtocol(image.ProtocolSixel) {
					return m, m.refreshSlideCmd()
				}
				break
			}
		}
		return m, nil

	case FlushOverlayMsg:
		if msg.Gen != m.overlayGen {
			return m, nil
		}
		if m.mode != ModePresentation || m.showHelp || m.showOverview || m.imgRenderer == nil || !m.imgRenderer.IsOverlayProtocol() {
			return m, nil
		}
		seq := renderer.FormatOverlaySequence(m.pendingOverlays, m.imgRenderer.GetProtocol())
		if seq == "" {
			return m, nil
		}
		return m, tea.Raw(seq)

	case FileChangedMsg:
		m.reloadFile()
		m.reloadIndicator = "⚡ RELOADED"
		clearCmd := tea.Tick(2*time.Second, func(t time.Time) tea.Msg {
			return ClearReloadMsg{}
		})
		return m, tea.Batch(m.refreshSlideCmd(), m.waitForFileChange(), clearCmd)

	case ClearReloadMsg:
		m.reloadIndicator = ""
		return m, nil

	case tea.MouseClickMsg:
		if m.mode != ModePresentation {
			return m, nil
		}
		prev := m.currentIndex
		if msg.Button == tea.MouseLeft {
			m.nextSlide()
		} else if msg.Button == tea.MouseRight {
			m.prevSlide()
		}
		if m.currentIndex != prev {
			return m, m.refreshSlideCmd()
		}
		return m, nil

	case tea.KeyPressMsg:
		key := msg.String()

		// Handle File Picker Mode
		if m.mode == ModeFilePicker {
			switch key {
			case "q", "esc", "ctrl+c":
				if m.watcher != nil {
					_ = m.watcher.Close()
				}
				return m, tea.Quit
			case "up", "k":
				if m.pickerIndex > 0 {
					m.pickerIndex--
				}
			case "down", "j":
				if m.pickerIndex < len(m.pickerEntries)-1 {
					m.pickerIndex++
				}
			case "g", "home":
				m.pickerIndex = 0
			case "G", "end":
				if len(m.pickerEntries) > 0 {
					m.pickerIndex = len(m.pickerEntries) - 1
				}
			case "backspace", "left", "h":
				parent := filepath.Dir(m.pickerDir)
				if parent != "" && parent != m.pickerDir {
					if err := m.openPicker(parent); err != nil {
						m.pickerErr = err.Error()
					}
				}
			case "r":
				if err := m.openPicker(m.pickerDir); err != nil {
					m.pickerErr = err.Error()
				}
			case "enter", "space", "right", "l":
				if m.pickerIndex >= 0 && m.pickerIndex < len(m.pickerEntries) {
					selected := m.pickerEntries[m.pickerIndex]
					if selected.IsDir {
						if err := m.openPicker(selected.FullPath); err != nil {
							m.pickerErr = err.Error()
						}
						return m, nil
					}
					if err := m.loadFile(selected.FullPath); err != nil {
						m.pickerErr = err.Error()
						return m, nil
					}
					return m, tea.Batch(tea.ClearScreen, m.startWatcherCmd(), m.scheduleOverlayCmd())
				}
			}
			return m, nil
		}

		// Handle Missing Marp Frontmatter Warning Mode
		if m.mode == ModeFrontmatterWarning {
			switch key {
			case "q", "esc", "ctrl+c":
				if m.watcher != nil {
					_ = m.watcher.Close()
				}
				return m, tea.Quit
			case "enter", "space":
				m.mode = ModePresentation
				return m, m.refreshSlideCmd()
			case "b":
				dir := m.pickerDir
				if dir == "" && m.filePath != "" {
					dir = filepath.Dir(m.filePath)
				}
				if dir == "" {
					dir = "."
				}
				_ = m.openPicker(dir)
				return m, m.clearOverlayGraphicsCmd()
			}
			return m, nil
		}

		// If help modal is open, any key or ? closes it
		if m.showHelp {
			m.showHelp = false
			return m, m.refreshSlideCmd()
		}

		// If overview modal is open
		if m.showOverview {
			switch key {
			case "esc", "o", "tab", "q":
				m.showOverview = false
				return m, m.refreshSlideCmd()
			case "up", "k":
				if m.overviewIndex > 0 {
					m.overviewIndex--
				}
			case "down", "j":
				if m.overviewIndex < len(m.slides)-1 {
					m.overviewIndex++
				}
			case "enter", "space":
				m.currentIndex = m.overviewIndex
				m.showOverview = false
				return m, m.refreshSlideCmd()
			}
			return m, nil
		}

		// Standard navigation
		switch key {
		case "q", "ctrl+c":
			if m.watcher != nil {
				_ = m.watcher.Close()
			}
			if m.imgRenderer != nil && m.imgRenderer.GetProtocol() == image.ProtocolKitty {
				return m, tea.Sequence(tea.Raw("\x1b_Ga=d,d=a,q=2\x1b\\"), tea.Quit)
			}
			return m, tea.Quit

		case "right", "down", "l", "j", "space", "enter", "pgdown":
			prev := m.currentIndex
			m.nextSlide()
			if m.currentIndex != prev {
				return m, m.refreshSlideCmd()
			}

		case "left", "up", "h", "k", "backspace", "pgup":
			prev := m.currentIndex
			m.prevSlide()
			if m.currentIndex != prev {
				return m, m.refreshSlideCmd()
			}

		case "g", "home":
			if m.currentIndex != 0 {
				m.currentIndex = 0
				return m, m.refreshSlideCmd()
			}

		case "G", "end":
			last := len(m.slides) - 1
			if m.currentIndex != last {
				m.currentIndex = last
				return m, m.refreshSlideCmd()
			}

		case "o", "tab":
			m.overviewIndex = m.currentIndex
			m.showOverview = true
			return m, m.clearOverlayGraphicsCmd()

		case "?":
			m.showHelp = true
			return m, m.clearOverlayGraphicsCmd()

		case "f":
			m.fullScreen = !m.fullScreen
			return m, tea.Batch(tea.ClearScreen, m.scheduleOverlayCmd())

		case "t":
			// Cycle theme: auto -> default -> gaia -> uncover -> auto
			switch m.themeOverride {
			case "":
				m.themeOverride = "default"
			case "default":
				m.themeOverride = "gaia"
			case "gaia":
				m.themeOverride = "uncover"
			default:
				m.themeOverride = ""
			}
			return m, tea.Batch(tea.ClearScreen, m.scheduleOverlayCmd())

		case "r":
			m.reloadFile()
			m.reloadIndicator = "⚡ RELOADED"
			clearIndicatorCmd := tea.Tick(2*time.Second, func(t time.Time) tea.Msg {
				return ClearReloadMsg{}
			})
			return m, tea.Batch(tea.ClearScreen, clearIndicatorCmd, m.scheduleOverlayCmd())

		case "b":
			dir := m.pickerDir
			if dir == "" && m.filePath != "" {
				dir = filepath.Dir(m.filePath)
			}
			if dir == "" {
				dir = "."
			}
			_ = m.openPicker(dir)
			return m, m.clearOverlayGraphicsCmd()
		}
	}

	return m, nil
}

func (m *Model) nextSlide() {
	if m.currentIndex < len(m.slides)-1 {
		m.currentIndex++
	}
}

func (m *Model) prevSlide() {
	if m.currentIndex > 0 {
		m.currentIndex--
	}
}

func (m *Model) reloadFile() {
	data, err := os.ReadFile(m.filePath)
	if err != nil {
		return
	}
	content := string(data)
	fDir, _, fErr := parser.ParseFrontmatter(content)
	if fErr == nil {
		m.hasMarpFrontmatter = fDir.Marp
		m.hasAnyFrontmatter = fDir.HasFrontmatter
		if m.mode == ModeFrontmatterWarning && m.hasMarpFrontmatter {
			m.mode = ModePresentation
		}
	}
	slides, err := m.parser.Parse(content)
	if err != nil || len(slides) == 0 {
		return
	}
	m.slides = slides
	if m.currentIndex >= len(m.slides) {
		m.currentIndex = len(m.slides) - 1
	}
}

// View renders the TUI screen using Bubble Tea v2's tea.View.
func (m *Model) View() tea.View {
	if m.mode == ModeFilePicker {
		m.pendingOverlays = nil
		v := tea.NewView(RenderFilePicker(m.pickerDir, m.pickerEntries, m.pickerIndex, m.width, m.height, m.pickerErr))
		v.AltScreen = true
		return v
	}

	if m.mode == ModeFrontmatterWarning {
		m.pendingOverlays = nil
		v := tea.NewView(RenderFrontmatterWarning(m.filePath, m.hasAnyFrontmatter, m.width, m.height))
		v.AltScreen = true
		return v
	}

	if len(m.slides) == 0 {
		m.pendingOverlays = nil
		v := tea.NewView("No slides available.")
		v.AltScreen = true
		return v
	}

	currentSlide := m.slides[m.currentIndex]
	pal := theme.ResolvePalette(currentSlide.Directives, m.themeOverride)

	// Render main slide and extract any pixel-layer graphic overlays (Sixel, Kitty/Ghostty, iTerm2)
	slideOutput, overlays := m.slideRenderer.RenderSlideWithOverlays(
		currentSlide,
		len(m.slides),
		m.width,
		m.height-1, // 1 line for status bar
		m.fullScreen,
		m.themeOverride,
	)

	// Overlays (Overview or Help modal)
	if m.showOverview {
		m.pendingOverlays = nil
		modal := RenderOverviewModal(m.slides, m.currentIndex, m.overviewIndex, m.width, m.height, pal)
		slideOutput = overlayCenter(m.width, m.height-1, slideOutput, modal)
	} else if m.showHelp {
		m.pendingOverlays = nil
		modal := RenderHelpModal(m.width, m.height, pal)
		slideOutput = overlayCenter(m.width, m.height-1, slideOutput, modal)
	} else {
		m.pendingOverlays = overlays
	}

	// Bottom Status Bar
	statusBar := m.renderStatusBar(pal)

	fullView := lipgloss.JoinVertical(lipgloss.Left, slideOutput, statusBar)

	v := tea.NewView(fullView)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

func (m *Model) renderStatusBar(pal theme.Palette) string {
	baseName := filepath.Base(m.filePath)
	themeName := pal.Name
	if m.themeOverride != "" {
		themeName += " [override]"
	}

	barBg := "\x1b[48;2;18;21;28m" // #12151C
	mutedFg := lipgloss.NewStyle().Foreground(lipgloss.Color(pal.Muted)).Background(lipgloss.Color("#12151C"))

	slideTitle := ExtractSlideTitle(m.slides[m.currentIndex])
	if len(slideTitle) > 24 {
		slideTitle = slideTitle[:21] + "..."
	}
	marpWarn := ""
	if !m.hasMarpFrontmatter {
		marpWarn = " [⚠ No marp:true]"
	}
	fileInfo := mutedFg.Render(fmt.Sprintf(" %s (%s)%s · %s", baseName, themeName, marpWarn, slideTitle))

	// Center indicator: live badge or reloaded
	centerText := "● LIVE"
	centerStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#4CAF50")).Background(lipgloss.Color("#12151C"))
	if m.reloadIndicator != "" {
		centerText = m.reloadIndicator
		centerStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFD54F")).Background(lipgloss.Color("#12151C")).Bold(true)
	}

	// Dot progress indicator e.g. "● ● ○ ○"
	dots := ""
	total := len(m.slides)
	if total <= 15 {
		var dotArr []string
		for i := 0; i < total; i++ {
			if i == m.currentIndex {
				dotArr = append(dotArr, "●")
			} else {
				dotArr = append(dotArr, "○")
			}
		}
		dots = "   " + strings.Join(dotArr, " ")
	}

	centerBadge := centerStyle.Render(centerText) + mutedFg.Render(dots)

	// Right indicator: slide numbers and percentage
	pct := int(float64(m.currentIndex+1) / float64(len(m.slides)) * 100)
	pageInfo := lipgloss.NewStyle().
		Foreground(lipgloss.Color(pal.Primary)).
		Background(lipgloss.Color("#12151C")).
		Bold(true).
		Render(fmt.Sprintf("%d/%d (%d%%) [?] Help ", m.currentIndex+1, len(m.slides), pct))

	// Layout status bar across terminal width
	leftW := lipgloss.Width(fileInfo)
	centerW := lipgloss.Width(centerBadge)
	rightW := lipgloss.Width(pageInfo)

	gap1 := (m.width - centerW) / 2 - leftW
	if gap1 < 1 {
		gap1 = 1
	}
	gap2 := m.width - (leftW + gap1 + centerW + rightW)
	if gap2 < 1 {
		gap2 = 1
	}

	barContent := barBg + fileInfo + barBg + strings.Repeat(" ", gap1) + centerBadge + barBg + strings.Repeat(" ", gap2) + pageInfo + "\x1b[0m"
	barContent = strings.ReplaceAll(barContent, "\x1b[m", "\x1b[0m"+barBg)
	return barContent
}

func overlayCenter(screenW, screenH int, background, modal string) string {
	bgLines := strings.Split(background, "\n")
	modalLines := strings.Split(modal, "\n")
	if len(modalLines) == 0 {
		return background
	}

	modalH := len(modalLines)
	modalW := lipgloss.Width(modalLines[0])
	startY := (screenH - modalH) / 2
	startX := (screenW - modalW) / 2
	if startY < 0 {
		startY = 0
	}
	if startX < 0 {
		startX = 0
	}

	out := make([]string, len(bgLines))
	stageBg := "\x1b[48;2;15;17;23m"
	reset := "\x1b[0m"

	for y := 0; y < len(bgLines); y++ {
		if y >= startY && y < startY+modalH {
			mLine := modalLines[y-startY]
			left := ""
			if startX > 0 {
				left = strings.Repeat(" ", startX)
			}
			rightW := screenW - startX - modalW
			right := ""
			if rightW > 0 {
				right = strings.Repeat(" ", rightW)
			}
			out[y] = stageBg + left + reset + mLine + stageBg + right + reset
		} else {
			out[y] = bgLines[y]
		}
	}
	return strings.Join(out, "\n")
}
