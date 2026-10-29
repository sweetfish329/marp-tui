package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/sweetfish329/marp-tui/internal/image"
	"github.com/sweetfish329/marp-tui/internal/parser"
	"github.com/sweetfish329/marp-tui/internal/renderer"
	"github.com/sweetfish329/marp-tui/internal/theme"
	"github.com/sweetfish329/marp-tui/internal/watcher"
)

// Messages
type FileChangedMsg struct{}
type ClearReloadMsg struct{}

// Model is the Bubble Tea v2 model for the Marp presentation viewer.
type Model struct {
	filePath        string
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
}

// Config provides initial configuration options for the presentation.
type Config struct {
	FilePath      string
	ThemeOverride string
	FullScreen    bool
	ImageProtocol image.Protocol
}

// NewModel creates an initialized presentation model.
func NewModel(cfg Config) (*Model, error) {
	data, err := os.ReadFile(cfg.FilePath)
	if err != nil {
		return nil, fmt.Errorf("could not read file %s: %w", cfg.FilePath, err)
	}

	p := parser.NewMarpParser()
	slides, err := p.Parse(string(data))
	if err != nil {
		return nil, fmt.Errorf("could not parse presentation: %w", err)
	}
	if len(slides) == 0 {
		return nil, fmt.Errorf("presentation contains no slides")
	}

	baseDir := filepath.Dir(cfg.FilePath)
	imgR := image.NewImageRenderer(baseDir, cfg.ImageProtocol)
	slideR := renderer.NewSlideRenderer(imgR)

	w, err := watcher.NewFileWatcher(cfg.FilePath)
	if err != nil {
		// Non-fatal: continue without watcher if fsnotify fails
		w = nil
	}

	m := &Model{
		filePath:      cfg.FilePath,
		slides:        slides,
		currentIndex:  0,
		overviewIndex: 0,
		width:         80,
		height:        24,
		fullScreen:    cfg.FullScreen,
		themeOverride: cfg.ThemeOverride,
		parser:        p,
		imgRenderer:   imgR,
		slideRenderer: slideR,
		watcher:       w,
	}

	return m, nil
}

// Init initializes the model and starts the file watcher.
func (m *Model) Init() tea.Cmd {
	if m.watcher != nil {
		// Forward watcher events to Bubble Tea via a channel
		return func() tea.Msg {
			events := make(chan struct{}, 1)
			_ = m.watcher.Start(func() {
				select {
				case events <- struct{}{}:
				default:
				}
			})
			<-events
			return FileChangedMsg{}
		}
	}
	return nil
}

// Update handles incoming messages and events.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case FileChangedMsg:
		m.reloadFile()
		m.reloadIndicator = "⚡ RELOADED"
		// Continue listening for subsequent file changes
		listenNext := func() tea.Msg {
			time.Sleep(200 * time.Millisecond)
			return nil
		}
		clearCmd := tea.Tick(2*time.Second, func(t time.Time) tea.Msg {
			return ClearReloadMsg{}
		})
		return m, tea.Batch(listenNext, clearCmd)

	case ClearReloadMsg:
		m.reloadIndicator = ""
		return m, nil

	case tea.MouseClickMsg:
		if msg.Button == tea.MouseLeft {
			m.nextSlide()
		} else if msg.Button == tea.MouseRight {
			m.prevSlide()
		}
		return m, nil

	case tea.KeyPressMsg:
		key := msg.String()

		// If help modal is open, any key or ? closes it
		if m.showHelp {
			m.showHelp = false
			return m, nil
		}

		// If overview modal is open
		if m.showOverview {
			switch key {
			case "esc", "o", "tab", "q":
				m.showOverview = false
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
			}
			return m, nil
		}

		// Standard navigation
		switch key {
		case "q", "ctrl+c":
			if m.watcher != nil {
				_ = m.watcher.Close()
			}
			return m, tea.Quit

		case "right", "down", "l", "j", "space", "enter", "pgdown":
			m.nextSlide()

		case "left", "up", "h", "k", "backspace", "pgup":
			m.prevSlide()

		case "g", "home":
			m.currentIndex = 0

		case "G", "end":
			m.currentIndex = len(m.slides) - 1

		case "o", "tab":
			m.overviewIndex = m.currentIndex
			m.showOverview = true

		case "?":
			m.showHelp = true

		case "f":
			m.fullScreen = !m.fullScreen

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

		case "i":
			// Cycle image protocol
			curr := m.imgRenderer.GetProtocol()
			switch curr {
			case image.ProtocolHalfBlock:
				m.imgRenderer.SetProtocol(image.ProtocolKitty)
			case image.ProtocolKitty:
				m.imgRenderer.SetProtocol(image.ProtocolITerm2)
			case image.ProtocolITerm2:
				m.imgRenderer.SetProtocol(image.ProtocolSixel)
			default:
				m.imgRenderer.SetProtocol(image.ProtocolHalfBlock)
			}

		case "r":
			m.reloadFile()
			m.reloadIndicator = "⚡ RELOADED"
			return m, tea.Tick(2*time.Second, func(t time.Time) tea.Msg {
				return ClearReloadMsg{}
			})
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
	slides, err := m.parser.Parse(string(data))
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
	if len(m.slides) == 0 {
		v := tea.NewView("No slides available.")
		v.AltScreen = true
		return v
	}

	currentSlide := m.slides[m.currentIndex]
	pal := theme.ResolvePalette(currentSlide.Directives, m.themeOverride)

	// Render main slide
	slideOutput := m.slideRenderer.RenderSlide(
		currentSlide,
		len(m.slides),
		m.width,
		m.height-1, // 1 line for status bar
		m.fullScreen,
		m.themeOverride,
	)

	// Overlays (Overview or Help modal)
	if m.showOverview {
		modal := RenderOverviewModal(m.slides, m.currentIndex, m.overviewIndex, m.width, m.height, pal)
		slideOutput = overlayCenter(m.width, m.height-1, slideOutput, modal)
	} else if m.showHelp {
		modal := RenderHelpModal(m.width, m.height, pal)
		slideOutput = overlayCenter(m.width, m.height-1, slideOutput, modal)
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

	fileInfo := lipgloss.NewStyle().
		Foreground(lipgloss.Color(pal.Muted)).
		Render(fmt.Sprintf(" %s (%s)", baseName, themeName))

	// Center indicator
	centerText := "● LIVE"
	centerStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#4CAF50"))
	if m.reloadIndicator != "" {
		centerText = m.reloadIndicator
		centerStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFD54F")).Bold(true)
	}
	centerBadge := centerStyle.Render(centerText)

	// Right indicator: slide numbers and percentage
	pct := int(float64(m.currentIndex+1) / float64(len(m.slides)) * 100)
	pageInfo := lipgloss.NewStyle().
		Foreground(lipgloss.Color(pal.Primary)).
		Bold(true).
		Render(fmt.Sprintf("Slide %d/%d (%d%%) [?] Help ", m.currentIndex+1, len(m.slides), pct))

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

	barContent := fileInfo + strings.Repeat(" ", gap1) + centerBadge + strings.Repeat(" ", gap2) + pageInfo

	barStyle := lipgloss.NewStyle().
		Background(lipgloss.Color("#12151C")).
		Foreground(lipgloss.Color(pal.Muted)).
		Width(m.width)

	return barStyle.Render(barContent)
}

func overlayCenter(screenW, screenH int, background, modal string) string {
	// Place modal centered
	return lipgloss.Place(
		screenW,
		screenH,
		lipgloss.Center,
		lipgloss.Center,
		modal,
	)
}
