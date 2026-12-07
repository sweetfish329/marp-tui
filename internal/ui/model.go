package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/sweetfish329/marp-tui/internal/config"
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
// When Fade is true, intermediate opacity frames (Step 0..len(OverlayFadeAlphas)-1) are painted
// before the final 100% frame to eliminate abrupt pop-in.
type FlushOverlayMsg struct {
	Gen  uint64
	Step int
	Fade bool
}

func (m *Model) overlayFadeStepInterval() time.Duration {
	fadeMs := m.appConfig.ImageFadeMs()
	steps := len(image.OverlayFadeAlphas)
	if fadeMs <= 0 || steps <= 0 {
		return 0
	}
	perStep := fadeMs / steps
	if perStep < 15 {
		perStep = 15
	}
	return time.Duration(perStep) * time.Millisecond
}

// ViewMode represents the active screen mode of the application.
type ViewMode int

const (
	ModePresentation ViewMode = iota
	ModeFilePicker
	ModeFrontmatterWarning
)

const kittyClearAllSeq = "\x1b_Ga=d,d=a,q=2\x1b\\"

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
	fragmentStep    int
	scrollOffset    int
	lastOverflow    renderer.SlideOverflowInfo
	overviewIndex   int
	width           int
	height          int
	fullScreen      bool
	themeOverride   string
	showOverview    bool
	showHelp        bool
	reloadIndicator string
	appConfig       config.AppConfig
	configModal     ConfigModalState
	keys            PresentationKeyMap

	parser        *parser.MarpParser
	imgRenderer   *image.ImageRenderer
	slideRenderer *renderer.SlideRenderer
	watcher       *watcher.FileWatcher
	watchCh       chan struct{}
	watchDone     chan struct{}

	// Terminal pixel metrics & post-render graphic overlay synchronization
	cellPxW                int
	cellPxH                int
	hasExactCellSize       bool
	detectedAutoProto      image.Protocol
	overlayGen             uint64
	waitingOverlayTransGen uint64
	pendingOverlays        []renderer.GraphicOverlay
	transition             transitionState
	quitting               bool
	lastPrewarmKey         string
}

// Config provides initial configuration options for the presentation.
type Config struct {
	FilePath      string
	ThemeOverride string
	FullScreen    bool
	AppConfig     config.AppConfig
	ConfigPath    string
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

	appCfg := cfg.AppConfig.Normalized()
	if cfg.ThemeOverride != "" {
		appCfg.Theme = cfg.ThemeOverride
	}
	if cfg.FullScreen {
		appCfg.FullScreen = true
	}

	renderer.SetHeadingImageEnabled(appCfg.HeadingImageEnabled())
	if appCfg.FontPath != "" {
		_ = renderer.SetHeadingFontPath(appCfg.FontPath)
	}

	cfgPath := cfg.ConfigPath
	if cfgPath == "" {
		if defPath, err := config.ConfigPath(); err == nil {
			cfgPath = defPath
		}
	}

	m := &Model{
		width:         80,
		height:        24,
		fullScreen:    appCfg.FullScreen,
		themeOverride: appCfg.Theme,
		appConfig:     appCfg,
		configModal: ConfigModalState{
			configPath: cfgPath,
		},
		keys:   DefaultPresentationKeyMap(),
		parser: p,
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

	m.closeWatcher()

	baseDir := filepath.Dir(filePath)
	imgR := image.NewImageRenderer(baseDir)
	if m.appConfig.Protocol != "" && m.appConfig.Protocol != "auto" {
		imgR.SetProtocolMode(m.appConfig.Protocol)
	}
	if m.cellPxW > 0 && m.cellPxH > 0 {
		imgR.SetCellSize(m.cellPxW, m.cellPxH)
	}
	if m.detectedAutoProto != "" {
		imgR.UpgradeAutoProtocol(m.detectedAutoProto)
	}
	slideR := renderer.NewSlideRenderer(imgR)
	renderer.ClearHeadingRenderCache()

	w, err := watcher.NewFileWatcher(filePath)
	if err != nil {
		w = nil
	}

	m.filePath = filePath
	m.pickerDir = baseDir
	m.slides = slides
	m.currentIndex = 0
	m.fragmentStep = 0
	m.scrollOffset = 0
	m.lastOverflow = renderer.SlideOverflowInfo{}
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

// scheduleOverlayCmd schedules a post-flush graphic overlay fade-in pass after Bubble Tea's
// 60fps cell renderer finishes painting the underlying slide background cells.
func (m *Model) scheduleOverlayCmd() tea.Cmd {
	return m.scheduleOverlayWithFadeCmd(true)
}

// scheduleOverlayWithFadeCmd schedules a post-flush overlay draw, optionally fading in
// pixel-layer images over a short multi-step sequence.
func (m *Model) scheduleOverlayWithFadeCmd(fade bool) tea.Cmd {
	if m.quitting {
		return nil
	}
	m.overlayGen++
	gen := m.overlayGen
	return tea.Tick(22*time.Millisecond, func(time.Time) tea.Msg {
		return FlushOverlayMsg{Gen: gen, Step: 0, Fade: fade}
	})
}

// quitCmd cleanly cancels any pending graphic overlays, clears pixel-layer textures
// before leaving the alternate screen (preventing Sixel/Kitty ghosting on the main buffer),
// closes the file watcher, and exits Bubble Tea.
func (m *Model) quitCmd() tea.Cmd {
	m.quitting = true
	m.overlayGen++
	m.waitingOverlayTransGen = 0
	m.pendingOverlays = nil
	m.closeWatcher()
	if m.imgRenderer != nil && m.imgRenderer.IsOverlayProtocol() {
		if m.imgRenderer.GetProtocol() == image.ProtocolKitty {
			return tea.Sequence(tea.Raw(kittyClearAllSeq+"\x1b[2J"), tea.Quit)
		}
		return tea.Sequence(tea.Raw("\x1b[2J"), tea.Quit)
	}
	return tea.Quit
}

// prewarmSlidesCmd asynchronously renders all slides in the background so heading font images,
// split background images, and inline PNGs are cached before the user navigates to them.
func (m *Model) prewarmSlidesCmd() tea.Cmd {
	if m.quitting || m.mode != ModePresentation || m.width <= 0 || m.height <= 1 || m.slideRenderer == nil || len(m.slides) <= 1 {
		return nil
	}
	proto := image.ProtocolHalfBlock
	cellW, cellH := 10, 20
	if m.imgRenderer != nil {
		proto = m.imgRenderer.GetProtocol()
		cellW, cellH = m.imgRenderer.GetCellSize()
	}
	slideH := m.height - 1
	key := fmt.Sprintf("%s|%d|%d|%d|%d|%d|%t|%s|%s",
		m.filePath, len(m.slides), m.width, slideH, cellW, cellH, m.fullScreen, m.themeOverride, proto)
	if key == m.lastPrewarmKey {
		return nil
	}
	m.lastPrewarmKey = key

	slides := make([]*parser.Slide, len(m.slides))
	copy(slides, m.slides)
	curIdx := m.currentIndex
	sr := m.slideRenderer
	imgR := m.imgRenderer
	fadeEnabled := m.appConfig.ImageFadeMs() > 0
	w := m.width
	full := m.fullScreen
	themeOvr := m.themeOverride
	total := len(slides)

	return func() tea.Msg {
		workers := min(4, max(1, runtime.NumCPU()))
		jobs := make(chan *parser.Slide, len(slides))
		// Prioritize current and nearby slides first
		if curIdx >= 0 && curIdx < len(slides) {
			jobs <- slides[curIdx]
		}
		for offset := 1; offset < len(slides); offset++ {
			if idx := curIdx + offset; idx < len(slides) {
				jobs <- slides[idx]
			}
			if idx := curIdx - offset; idx >= 0 {
				jobs <- slides[idx]
			}
		}
		close(jobs)

		var wg sync.WaitGroup
		for range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for s := range jobs {
					_, overlays := sr.RenderSlideWithOverlays(s, total, w, slideH, full, themeOvr)
					if fadeEnabled && imgR != nil && imgR.IsOverlayProtocol() {
						for _, ov := range overlays {
							imgR.PrewarmOverlayFade(ov.Seq)
						}
					}
					_ = sr.RenderSlideCellOnly(s, total, w, slideH, full, themeOvr, -1)
				}
			}()
		}
		wg.Wait()
		return nil
	}
}

// refreshSlideCmd clears any stale pixel-layer graphics (Sixel/Kitty/iTerm2) and schedules
// a synchronized post-render overlay draw with fade-in once the new slide cells are flushed.
func (m *Model) refreshSlideCmd() tea.Cmd {
	return m.refreshSlideWithFadeCmd(true)
}

// refreshSlideImmediateCmd refreshes overlays without fade-in (used for in-slide fragment steps
// where headings remain unchanged).
func (m *Model) refreshSlideImmediateCmd() tea.Cmd {
	return m.refreshSlideWithFadeCmd(false)
}

func (m *Model) refreshSlideWithFadeCmd(fade bool) tea.Cmd {
	if m.imgRenderer != nil && m.imgRenderer.IsOverlayProtocol() {
		if m.imgRenderer.GetProtocol() == image.ProtocolKitty {
			return tea.Batch(tea.Raw(kittyClearAllSeq), tea.ClearScreen, m.scheduleOverlayWithFadeCmd(fade))
		}
		return tea.Batch(tea.ClearScreen, m.scheduleOverlayWithFadeCmd(fade))
	}
	return nil
}

// refreshLayoutCmd refreshes the screen after layout/theme/reload changes across all protocols.
func (m *Model) refreshLayoutCmd() tea.Cmd {
	if cmd := m.refreshSlideCmd(); cmd != nil {
		return cmd
	}
	return tea.ClearScreen
}

// clearOverlayGraphicsCmd clears pixel-layer graphics when opening modals or switching away.
func (m *Model) clearOverlayGraphicsCmd() tea.Cmd {
	m.overlayGen++ // cancel any in-flight overlay ticks
	m.waitingOverlayTransGen = 0
	if m.imgRenderer == nil || !m.imgRenderer.IsOverlayProtocol() {
		return nil
	}
	if m.imgRenderer.GetProtocol() == image.ProtocolKitty {
		return tea.Batch(tea.ClearScreen, tea.Raw(kittyClearAllSeq))
	}
	return tea.ClearScreen
}

func (m *Model) openPickerForCurrentDir() tea.Cmd {
	dir := m.pickerDir
	if dir == "" && m.filePath != "" {
		dir = filepath.Dir(m.filePath)
	}
	if dir == "" {
		dir = "."
	}
	_ = m.openPicker(dir)
	return m.clearOverlayGraphicsCmd()
}

func (m *Model) closeWatcher() {
	if m.watchDone != nil {
		close(m.watchDone)
		m.watchDone = nil
	}
	if m.watcher != nil {
		_ = m.watcher.Close()
		m.watcher = nil
	}
}

func (m *Model) startWatcherCmd() tea.Cmd {
	if m.watcher != nil {
		watchCh := make(chan struct{}, 5)
		watchDone := make(chan struct{})
		m.watchCh = watchCh
		m.watchDone = watchDone
		_ = m.watcher.Start(func() {
			select {
			case watchCh <- struct{}{}:
			default:
			}
		})
		return m.waitForFileChange()
	}
	return nil
}

func (m *Model) waitForFileChange() tea.Cmd {
	watchCh := m.watchCh
	watchDone := m.watchDone
	return func() tea.Msg {
		if watchCh == nil {
			return nil
		}
		select {
		case <-watchCh:
			return FileChangedMsg{}
		case <-watchDone:
			return nil
		}
	}
}

// Update handles incoming messages and events.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.transition.cancel()
		if !image.IsInsideMultiplexer() {
			return m, tea.Batch(tea.Raw("\x1b[16t\x1b[14t"), m.refreshSlideCmd(), m.prewarmSlidesCmd())
		}
		return m, tea.Batch(m.refreshSlideCmd(), m.prewarmSlidesCmd())

	case uv.CellSizeEvent:
		if msg.Width > 0 && msg.Height > 0 {
			m.cellPxW = msg.Width
			m.cellPxH = msg.Height
			m.hasExactCellSize = true
			if m.imgRenderer != nil && m.imgRenderer.SetCellSize(msg.Width, msg.Height) {
				return m, tea.Batch(m.refreshSlideCmd(), m.prewarmSlidesCmd())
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
					return m, tea.Batch(m.refreshSlideCmd(), m.prewarmSlidesCmd())
				}
			}
		}
		return m, nil

	case uv.PrimaryDeviceAttributesEvent:
		for _, attr := range msg {
			if attr == 4 { // DEC Sixel Graphics capability
				m.detectedAutoProto = image.ProtocolSixel
				if m.imgRenderer != nil && m.imgRenderer.UpgradeAutoProtocol(image.ProtocolSixel) {
					return m, tea.Batch(m.refreshSlideCmd(), m.prewarmSlidesCmd())
				}
				break
			}
		}
		return m, nil

	case FlushOverlayMsg:
		if m.quitting || msg.Gen != m.overlayGen || m.transition.active {
			return m, nil
		}
		if m.mode != ModePresentation || m.showHelp || m.showOverview || m.configModal.open || m.imgRenderer == nil || !m.imgRenderer.IsOverlayProtocol() {
			return m, nil
		}
		proto := m.imgRenderer.GetProtocol()
		fadeInterval := m.overlayFadeStepInterval()
		if msg.Fade && fadeInterval > 0 && len(m.pendingOverlays) > 0 && msg.Step < len(image.OverlayFadeAlphas) {
			fadedOverlays := make([]renderer.GraphicOverlay, len(m.pendingOverlays))
			hasAnyFade := false
			for i, ov := range m.pendingOverlays {
				fadedOverlays[i] = ov
				if fadeSeqs := m.imgRenderer.BuildOverlayFadeSeqs(ov.Seq); msg.Step < len(fadeSeqs) && fadeSeqs[msg.Step] != "" {
					fadedOverlays[i].Seq = fadeSeqs[msg.Step]
					hasAnyFade = true
				}
			}
			if hasAnyFade {
				seq := renderer.FormatOverlaySequence(fadedOverlays, proto)
				nextGen := msg.Gen
				nextStep := msg.Step + 1
				nextCmd := tea.Tick(fadeInterval, func(time.Time) tea.Msg {
					return FlushOverlayMsg{Gen: nextGen, Step: nextStep, Fade: true}
				})
				if seq != "" {
					return m, tea.Batch(tea.Raw(seq), nextCmd)
				}
				return m, nextCmd
			}
		}
		seq := renderer.FormatOverlaySequence(m.pendingOverlays, proto)
		if seq == "" {
			return m, nil
		}
		return m, tea.Raw(seq)

	case TransitionOverlaysReadyMsg:
		if m.quitting {
			return m, nil
		}
		if m.transition.active && msg.Gen == m.transition.gen {
			m.transition.finalOverlays = msg.Overlays
			m.transition.overlaysReady = true
			return m, nil
		}
		if m.waitingOverlayTransGen != 0 && msg.Gen == m.waitingOverlayTransGen {
			m.waitingOverlayTransGen = 0
			m.pendingOverlays = msg.Overlays
			m.overlayGen++
			gen := m.overlayGen
			return m, func() tea.Msg {
				return FlushOverlayMsg{Gen: gen, Step: 0, Fade: true}
			}
		}
		return m, nil

	case TransitionTickMsg:
		if !m.transition.active || msg.Gen != m.transition.gen {
			return m, nil
		}
		m.transition.step++
		if m.transition.step >= m.transition.totalSteps {
			gen := m.transition.gen
			overlaysReady := m.transition.overlaysReady
			finalOverlays := m.transition.finalOverlays
			m.transition.cancel()
			if overlaysReady {
				m.waitingOverlayTransGen = 0
				m.pendingOverlays = finalOverlays
			} else {
				m.waitingOverlayTransGen = gen
			}
			return m, m.scheduleOverlayCmd()
		}
		gen := m.transition.gen
		interval := m.transition.interval
		return m, tea.Tick(interval, func(time.Time) tea.Msg {
			return TransitionTickMsg{Gen: gen}
		})

	case FileChangedMsg:
		m.transition.cancel()
		m.lastPrewarmKey = ""
		m.reloadFile()
		m.reloadIndicator = "● RELOADED"
		clearCmd := tea.Tick(2*time.Second, func(t time.Time) tea.Msg {
			return ClearReloadMsg{}
		})
		return m, tea.Batch(m.refreshSlideCmd(), m.waitForFileChange(), clearCmd, m.prewarmSlidesCmd())

	case ClearReloadMsg:
		m.reloadIndicator = ""
		return m, nil

	case tea.MouseClickMsg:
		if m.mode != ModePresentation || m.showHelp || m.showOverview || m.configModal.open {
			return m, nil
		}
		if msg.Button == tea.MouseLeft {
			return m, m.stepNextSlide()
		} else if msg.Button == tea.MouseRight {
			return m, m.stepPrevSlide()
		}
		return m, nil

	case tea.MouseWheelMsg:
		switch {
		case m.configModal.open:
			if m.configModal.selectingFont {
				if msg.Button == tea.MouseWheelDown && m.configModal.fontIndex < len(m.configModal.filteredFonts)-1 {
					m.configModal.fontIndex++
				} else if msg.Button == tea.MouseWheelUp && m.configModal.fontIndex > 0 {
					m.configModal.fontIndex--
				}
			} else {
				if msg.Button == tea.MouseWheelDown && m.configModal.selectedRow < cfgRowCount-1 {
					m.configModal.selectedRow++
				} else if msg.Button == tea.MouseWheelUp && m.configModal.selectedRow > 0 {
					m.configModal.selectedRow--
				}
			}
			return m, nil
		case m.mode == ModeFilePicker:
			if msg.Button == tea.MouseWheelDown && m.pickerIndex < len(m.pickerEntries)-1 {
				m.pickerIndex++
			} else if msg.Button == tea.MouseWheelUp && m.pickerIndex > 0 {
				m.pickerIndex--
			}
			return m, nil
		case m.showOverview:
			if msg.Button == tea.MouseWheelDown && m.overviewIndex < len(m.slides)-1 {
				m.overviewIndex++
			} else if msg.Button == tea.MouseWheelUp && m.overviewIndex > 0 {
				m.overviewIndex--
			}
			return m, nil
		case m.mode == ModePresentation && !m.showHelp:
			if msg.Button == tea.MouseWheelDown {
				return m, m.stepNextSlide()
			} else if msg.Button == tea.MouseWheelUp {
				return m, m.stepPrevSlide()
			}
		}
		return m, nil

	case tea.PasteMsg:
		if m.configModal.open && m.configModal.selectingFont && m.configModal.fontInputInit {
			prev := m.configModal.fontInput.Value()
			var cmd tea.Cmd
			m.configModal.fontInput, cmd = m.configModal.fontInput.Update(msg)
			if m.configModal.fontInput.Value() != prev {
				m.configModal.applyFontFilter("")
			}
			return m, cmd
		}
		return m, nil

	case tea.KeyPressMsg:
		return m, m.handleKeyPress(msg)
	}

	return m, nil
}

func (m *Model) handleKeyPress(msg tea.KeyPressMsg) tea.Cmd {
	if m.configModal.open {
		return m.handleConfigKey(msg)
	}
	k := msg.String()
	switch m.mode {
	case ModeFilePicker:
		return m.handlePickerKey(k)
	case ModeFrontmatterWarning:
		return m.handleWarningKey(k)
	}

	if m.showHelp {
		m.showHelp = false
		return m.refreshSlideCmd()
	}
	if m.showOverview {
		return m.handleOverviewKey(k)
	}
	return m.handlePresentationKey(msg)
}

func (m *Model) openConfigModal() tea.Cmd {
	m.transition.cancel()
	m.configModal.open = true
	m.configModal.selectingFont = false
	m.configModal.statusMsg = ""
	m.configModal.statusIsErr = false
	m.appConfig.Theme = m.themeOverride
	m.appConfig.FullScreen = m.fullScreen
	return m.clearOverlayGraphicsCmd()
}

func (m *Model) saveAppConfig() {
	path := m.configModal.configPath
	if path == "" {
		var err error
		path, err = config.ConfigPath()
		if err != nil {
			m.configModal.statusMsg = "Error: " + err.Error()
			m.configModal.statusIsErr = true
			return
		}
		m.configModal.configPath = path
	}
	if err := config.SaveTo(path, m.appConfig); err != nil {
		m.configModal.statusMsg = "Save failed: " + err.Error()
		m.configModal.statusIsErr = true
		return
	}
	m.configModal.dirty = false
	m.configModal.statusMsg = "Saved: " + path
	m.configModal.statusIsErr = false
}

func (m *Model) handleConfigKey(msg tea.KeyPressMsg) tea.Cmd {
	k := msg.String()
	if k == "ctrl+c" {
		return m.quitCmd()
	}

	if m.configModal.selectingFont {
		switch k {
		case "esc":
			m.configModal.closeFontPicker()
			return nil
		case "up":
			if m.configModal.fontIndex > 0 {
				m.configModal.fontIndex--
			}
			return nil
		case "down":
			if m.configModal.fontIndex < len(m.configModal.filteredFonts)-1 {
				m.configModal.fontIndex++
			}
			return nil
		case "pgup":
			m.configModal.fontIndex = max(0, m.configModal.fontIndex-10)
			return nil
		case "pgdown":
			if len(m.configModal.filteredFonts) > 0 {
				m.configModal.fontIndex = min(len(m.configModal.filteredFonts)-1, m.configModal.fontIndex+10)
			}
			return nil
		case "enter":
			if m.configModal.fontIndex >= 0 && m.configModal.fontIndex < len(m.configModal.filteredFonts) {
				chosen := m.configModal.filteredFonts[m.configModal.fontIndex]
				if err := renderer.SetHeadingFontPath(chosen.Path); err != nil {
					m.configModal.statusMsg = err.Error()
					m.configModal.statusIsErr = true
				} else {
					m.appConfig.FontPath = chosen.Path
					m.lastPrewarmKey = ""
					m.configModal.dirty = true
					m.configModal.statusMsg = "Font applied: " + chosen.Name
					m.configModal.statusIsErr = false
					m.configModal.closeFontPicker()
				}
			}
			return nil
		default:
			m.configModal.ensureFontInput()
			prev := m.configModal.fontInput.Value()
			var cmd tea.Cmd
			m.configModal.fontInput, cmd = m.configModal.fontInput.Update(msg)
			if m.configModal.fontInput.Value() != prev {
				m.configModal.applyFontFilter("")
			}
			return cmd
		}
	}

	switch k {
	case "esc", "c", "q":
		m.configModal.open = false
		if m.mode == ModePresentation {
			return tea.Batch(m.refreshLayoutCmd(), m.prewarmSlidesCmd())
		}
		return tea.ClearScreen
	case "up", "k":
		if m.configModal.selectedRow > 0 {
			m.configModal.selectedRow--
		}
	case "down", "j":
		if m.configModal.selectedRow < cfgRowCount-1 {
			m.configModal.selectedRow++
		}
	case "s":
		m.saveAppConfig()
	case "enter":
		if m.configModal.selectedRow == cfgRowHeadingFont {
			m.configModal.openFontPicker(m.appConfig.FontPath)
		} else {
			m.saveAppConfig()
		}
	case "left", "h", "right", "l", "space":
		delta := 1
		if k == "left" || k == "h" {
			delta = -1
		}
		m.applyConfigRowAction(delta)
	}
	return nil
}

func (m *Model) applyConfigRowAction(delta int) {
	m.configModal.statusMsg = ""
	m.configModal.statusIsErr = false

	switch m.configModal.selectedRow {
	case cfgRowTheme:
		themes := []string{"", "default", "gaia", "uncover"}
		idx := 0
		for i, t := range themes {
			if t == m.appConfig.Theme {
				idx = i
				break
			}
		}
		next := themes[(idx+delta+len(themes))%len(themes)]
		m.appConfig.Theme = next
		m.themeOverride = next
		m.lastPrewarmKey = ""
		m.configModal.dirty = true

	case cfgRowLayout:
		m.fullScreen = !m.fullScreen
		m.appConfig.FullScreen = m.fullScreen
		m.lastPrewarmKey = ""
		m.configModal.dirty = true

	case cfgRowTransition:
		modes := []string{
			config.TransitionNone,
			config.TransitionFade,
			config.TransitionSlide,
			config.TransitionSlideVertical,
		}
		cur := m.appConfig.Normalized().Transition
		idx := 0
		for i, mode := range modes {
			if mode == cur {
				idx = i
				break
			}
		}
		m.appConfig.Transition = modes[(idx+delta+len(modes))%len(modes)]
		m.configModal.dirty = true

	case cfgRowTransitionDuration:
		presets := []int{150, 250, 350, 500, 700, 1000}
		cur := m.appConfig.Normalized().TransitionDurationMs
		idx := 0
		bestDiff := 1 << 30
		for i, ms := range presets {
			diff := cur - ms
			if diff < 0 {
				diff = -diff
			}
			if diff < bestDiff {
				bestDiff = diff
				idx = i
			}
		}
		m.appConfig.TransitionDurationMs = presets[(idx+delta+len(presets))%len(presets)]
		m.configModal.dirty = true

	case cfgRowImageFade:
		presets := []int{0, 80, 110, 150, 200, 300}
		cur := m.appConfig.ImageFadeMs()
		idx := 0
		bestDiff := 1 << 30
		for i, ms := range presets {
			diff := cur - ms
			if diff < 0 {
				diff = -diff
			}
			if diff < bestDiff {
				bestDiff = diff
				idx = i
			}
		}
		m.appConfig.SetImageFadeMs(presets[(idx+delta+len(presets))%len(presets)])
		m.lastPrewarmKey = ""
		m.configModal.dirty = true

	case cfgRowProtocol:
		protos := []string{"auto", "sixel", "kitty", "iterm2", "halfblock"}
		idx := 0
		for i, p := range protos {
			if p == m.appConfig.Protocol {
				idx = i
				break
			}
		}
		next := protos[(idx+delta+len(protos))%len(protos)]
		m.appConfig.Protocol = next
		if m.imgRenderer != nil {
			m.imgRenderer.SetProtocolMode(next)
			if next == "auto" && m.detectedAutoProto != "" {
				m.imgRenderer.UpgradeAutoProtocol(m.detectedAutoProto)
			}
		}
		renderer.ClearHeadingRenderCache()
		m.lastPrewarmKey = ""
		m.configModal.dirty = true

	case cfgRowHeadingImage:
		next := !m.appConfig.HeadingImageEnabled()
		m.appConfig.SetHeadingImageEnabled(next)
		renderer.SetHeadingImageEnabled(next)
		m.lastPrewarmKey = ""
		m.configModal.dirty = true

	case cfgRowHeadingFont:
		m.configModal.openFontPicker(m.appConfig.FontPath)

	case cfgRowSave:
		m.saveAppConfig()
	}
}

func (m *Model) handlePickerKey(key string) tea.Cmd {
	switch key {
	case "q", "Q", "esc", "ctrl+c":
		return m.quitCmd()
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
	case "c":
		return m.openConfigModal()
	case "enter", "space", "right", "l":
		if m.pickerIndex >= 0 && m.pickerIndex < len(m.pickerEntries) {
			selected := m.pickerEntries[m.pickerIndex]
			if selected.IsDir {
				if err := m.openPicker(selected.FullPath); err != nil {
					m.pickerErr = err.Error()
				}
				return nil
			}
			if err := m.loadFile(selected.FullPath); err != nil {
				m.pickerErr = err.Error()
				return nil
			}
			return tea.Batch(m.refreshLayoutCmd(), m.startWatcherCmd(), m.prewarmSlidesCmd())
		}
	}
	return nil
}

func (m *Model) handleWarningKey(key string) tea.Cmd {
	switch key {
	case "q", "Q", "esc", "ctrl+c":
		return m.quitCmd()
	case "enter", "space":
		m.mode = ModePresentation
		return tea.Batch(m.refreshSlideCmd(), m.prewarmSlidesCmd())
	case "b":
		return m.openPickerForCurrentDir()

	case "c":
		return m.openConfigModal()
	}
	return nil
}

func (m *Model) handleOverviewKey(key string) tea.Cmd {
	switch key {
	case "esc", "o", "tab", "q":
		m.showOverview = false
		return m.refreshSlideCmd()
	case "up", "k":
		if m.overviewIndex > 0 {
			m.overviewIndex--
		}
	case "down", "j":
		if m.overviewIndex < len(m.slides)-1 {
			m.overviewIndex++
		}
	case "enter", "space":
		m.showOverview = false
		return m.jumpToSlide(m.overviewIndex)
	}
	return nil
}

func (m *Model) handlePresentationKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.Quit):
		return m.quitCmd()

	case key.Matches(msg, m.keys.Next):
		return m.stepNextSlide()

	case key.Matches(msg, m.keys.Prev):
		return m.stepPrevSlide()

	case key.Matches(msg, m.keys.ScrollDown):
		return m.scrollSlideBy(msg.String(), +1)

	case key.Matches(msg, m.keys.ScrollUp):
		return m.scrollSlideBy(msg.String(), -1)

	case key.Matches(msg, m.keys.First):
		return m.jumpToSlide(0)

	case key.Matches(msg, m.keys.Last):
		return m.jumpToSlide(len(m.slides) - 1)

	case key.Matches(msg, m.keys.Overview):
		m.transition.cancel()
		m.overviewIndex = m.currentIndex
		m.showOverview = true
		return m.clearOverlayGraphicsCmd()

	case key.Matches(msg, m.keys.Help):
		m.transition.cancel()
		m.showHelp = true
		return m.clearOverlayGraphicsCmd()

	case key.Matches(msg, m.keys.FullScreen):
		m.transition.cancel()
		m.fullScreen = !m.fullScreen
		return tea.Batch(m.refreshLayoutCmd(), m.prewarmSlidesCmd())

	case key.Matches(msg, m.keys.Theme):
		m.transition.cancel()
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
		return tea.Batch(m.refreshLayoutCmd(), m.prewarmSlidesCmd())

	case key.Matches(msg, m.keys.Reload):
		m.transition.cancel()
		m.lastPrewarmKey = ""
		m.reloadFile()
		m.reloadIndicator = "● RELOADED"
		clearIndicatorCmd := tea.Tick(2*time.Second, func(t time.Time) tea.Msg {
			return ClearReloadMsg{}
		})
		return tea.Batch(m.refreshLayoutCmd(), clearIndicatorCmd, m.prewarmSlidesCmd())

	case key.Matches(msg, m.keys.Browse):
		m.transition.cancel()
		return m.openPickerForCurrentDir()

	case key.Matches(msg, m.keys.Settings):
		return m.openConfigModal()
	}
	return nil
}

func (m *Model) scrollSlideBy(keyStr string, dir int) tea.Cmd {
	if m.lastOverflow.VisibleLines == 0 {
		m.renderCurrentSlideCellFrame()
	}
	if m.lastOverflow.MaxScroll <= 0 {
		return nil
	}
	step := 1
	if keyStr == "ctrl+d" || keyStr == "ctrl+u" {
		step = max(1, m.lastOverflow.VisibleLines/2)
	}
	next := m.scrollOffset + dir*step
	next = max(0, min(m.lastOverflow.MaxScroll, next))
	if next == m.scrollOffset {
		return nil
	}
	m.scrollOffset = next
	m.transition.cancel()
	return m.refreshSlideImmediateCmd()
}

func (m *Model) renderCurrentSlideCellFrame() (string, []renderer.GraphicOverlay) {
	if len(m.slides) == 0 || m.slideRenderer == nil {
		m.lastOverflow = renderer.SlideOverflowInfo{}
		return "", nil
	}
	currentSlide := m.slides[m.currentIndex]
	fragStep := -1
	if currentSlide.FragmentCount > 0 {
		fragStep = m.fragmentStep
	}
	res := m.slideRenderer.RenderSlideFull(
		currentSlide,
		len(m.slides),
		m.width,
		max(1, m.height-1),
		m.fullScreen,
		m.themeOverride,
		fragStep,
		m.scrollOffset,
	)
	m.lastOverflow = res.Overflow
	m.scrollOffset = res.Overflow.ScrollOffset
	return res.Content, res.Overlays
}

func (m *Model) renderCurrentSlideCellOnly() string {
	if len(m.slides) == 0 || m.slideRenderer == nil {
		return ""
	}
	currentSlide := m.slides[m.currentIndex]
	fragStep := -1
	if currentSlide.FragmentCount > 0 {
		fragStep = m.fragmentStep
	}
	return m.slideRenderer.RenderSlideCellOnly(
		currentSlide,
		len(m.slides),
		m.width,
		max(1, m.height-1),
		m.fullScreen,
		m.themeOverride,
		fragStep,
	)
}

func (m *Model) currentVisibleSlideFrame() string {
	if m.transition.active {
		return renderTransitionFrame(m.transition, m.width, max(1, m.height-1))
	}
	return m.renderCurrentSlideCellOnly()
}

func (m *Model) effectiveTransitionForSlide(targetIdx int) (string, int) {
	norm := m.appConfig.Normalized()
	mode := norm.Transition
	durationMs := norm.TransitionDurationMs
	if targetIdx >= 0 && targetIdx < len(m.slides) {
		dir := m.slides[targetIdx].Directives
		if dir.Transition != "" {
			mode = dir.Transition
		}
		if dir.TransitionDurationMs > 0 {
			durationMs = max(config.MinTransitionDurationMs, min(config.MaxTransitionDurationMs, dir.TransitionDurationMs))
		}
	}
	return mode, durationMs
}

func (m *Model) renderCurrentSlideFadeTarget() string {
	if len(m.slides) == 0 || m.slideRenderer == nil {
		return ""
	}
	currentSlide := m.slides[m.currentIndex]
	fragStep := -1
	if currentSlide.FragmentCount > 0 {
		fragStep = m.fragmentStep
	}
	return m.slideRenderer.RenderSlideFadeTarget(
		currentSlide,
		len(m.slides),
		m.width,
		max(1, m.height-1),
		m.fullScreen,
		m.themeOverride,
		fragStep,
	)
}

func (m *Model) prepareTransitionOverlaysCmd(gen uint64) tea.Cmd {
	if m.imgRenderer == nil || !m.imgRenderer.IsOverlayProtocol() || len(m.slides) == 0 || m.slideRenderer == nil {
		return nil
	}
	slide := m.slides[m.currentIndex]
	total := len(m.slides)
	w := m.width
	h := max(1, m.height-1)
	full := m.fullScreen
	themeOvr := m.themeOverride
	fragStep := -1
	if slide.FragmentCount > 0 {
		fragStep = m.fragmentStep
	}
	sr := m.slideRenderer
	imgR := m.imgRenderer
	fadeEnabled := m.appConfig.ImageFadeMs() > 0

	return func() tea.Msg {
		_, overlays := sr.RenderSlideWithStep(slide, total, w, h, full, themeOvr, fragStep)
		if fadeEnabled {
			for _, ov := range overlays {
				imgR.PrewarmOverlayFade(ov.Seq)
			}
		}
		return TransitionOverlaysReadyMsg{
			Gen:      gen,
			Overlays: overlays,
		}
	}
}

func (m *Model) startTransitionCmd(prevFrame string, dir int) tea.Cmd {
	mode, durationMs := m.effectiveTransitionForSlide(m.currentIndex)
	m.waitingOverlayTransGen = 0
	if mode == config.TransitionNone || prevFrame == "" || m.width <= 0 || m.height <= 1 {
		m.transition.cancel()
		return m.refreshSlideCmd()
	}

	// Render lightweight cell-only target frame synchronously (~1ms) so animation starts immediately,
	// while heavy pixel-layer image encoding and fade-in frame generation run concurrently in a goroutine.
	var toFrame string
	cellDurationMs := durationMs
	if mode == config.TransitionFade {
		toFrame = m.renderCurrentSlideFadeTarget()
		if m.imgRenderer != nil && m.imgRenderer.IsOverlayProtocol() && len(m.slides) > 0 {
			if fadeMs := m.appConfig.ImageFadeMs(); fadeMs > 0 && renderer.SlideHasGraphicOverlays(m.slides[m.currentIndex]) {
				// Overlap fade timing: let the cell fade settle slightly earlier so image fade-in
				// flows directly from the settled card without adding extra wait time.
				cellDurationMs = max(120, durationMs-fadeMs)
			}
		}
	} else {
		toFrame = m.renderCurrentSlideCellOnly()
	}
	steps, interval := computeTransitionTiming(cellDurationMs)

	m.transition.gen++
	m.transition.active = true
	m.transition.mode = mode
	m.transition.direction = dir
	m.transition.step = 1
	m.transition.totalSteps = steps
	m.transition.interval = interval
	m.transition.fromFrame = prevFrame
	m.transition.toFrame = toFrame
	m.transition.finalOverlays = nil
	m.transition.overlaysReady = false

	gen := m.transition.gen
	cmds := make([]tea.Cmd, 0, 3)
	if clearCmd := m.clearOverlayGraphicsCmd(); clearCmd != nil {
		cmds = append(cmds, clearCmd)
	}
	if prepCmd := m.prepareTransitionOverlaysCmd(gen); prepCmd != nil {
		cmds = append(cmds, prepCmd)
	}
	cmds = append(cmds, tea.Tick(interval, func(time.Time) tea.Msg {
		return TransitionTickMsg{Gen: gen}
	}))
	return tea.Batch(cmds...)
}

func (m *Model) stepNextSlide() tea.Cmd {
	prevIdx := m.currentIndex
	var prevFrame string
	if len(m.slides) > 0 {
		cur := m.slides[m.currentIndex]
		if (cur.FragmentCount == 0 || m.fragmentStep >= cur.FragmentCount) && m.currentIndex < len(m.slides)-1 {
			if mode, _ := m.effectiveTransitionForSlide(m.currentIndex + 1); mode != config.TransitionNone {
				prevFrame = m.currentVisibleSlideFrame()
			}
		}
	}
	if !m.nextSlide() {
		return nil
	}
	if m.currentIndex != prevIdx {
		return m.startTransitionCmd(prevFrame, +1)
	}
	m.transition.cancel()
	return m.refreshSlideImmediateCmd()
}

func (m *Model) stepPrevSlide() tea.Cmd {
	prevIdx := m.currentIndex
	var prevFrame string
	if len(m.slides) > 0 && m.fragmentStep == 0 && m.currentIndex > 0 {
		if mode, _ := m.effectiveTransitionForSlide(m.currentIndex - 1); mode != config.TransitionNone {
			prevFrame = m.currentVisibleSlideFrame()
		}
	}
	if !m.prevSlide() {
		return nil
	}
	if m.currentIndex != prevIdx {
		return m.startTransitionCmd(prevFrame, -1)
	}
	m.transition.cancel()
	return m.refreshSlideImmediateCmd()
}

func (m *Model) jumpToSlide(targetIdx int) tea.Cmd {
	if len(m.slides) == 0 {
		return nil
	}
	targetIdx = max(0, min(len(m.slides)-1, targetIdx))
	if m.currentIndex == targetIdx && m.fragmentStep == 0 {
		return m.refreshSlideCmd()
	}
	prevIdx := m.currentIndex
	prevFrame := ""
	if targetIdx != prevIdx {
		if mode, _ := m.effectiveTransitionForSlide(targetIdx); mode != config.TransitionNone {
			prevFrame = m.currentVisibleSlideFrame()
		}
	}
	m.currentIndex = targetIdx
	m.fragmentStep = 0
	m.scrollOffset = 0
	m.lastOverflow = renderer.SlideOverflowInfo{}
	if targetIdx != prevIdx {
		dir := 1
		if targetIdx < prevIdx {
			dir = -1
		}
		return m.startTransitionCmd(prevFrame, dir)
	}
	m.transition.cancel()
	return m.refreshSlideCmd()
}

func (m *Model) nextSlide() bool {
	if len(m.slides) == 0 {
		return false
	}
	cur := m.slides[m.currentIndex]
	if cur.FragmentCount > 0 && m.fragmentStep < cur.FragmentCount {
		m.fragmentStep++
		return true
	}
	if m.currentIndex < len(m.slides)-1 {
		m.currentIndex++
		m.fragmentStep = 0
		m.scrollOffset = 0
		m.lastOverflow = renderer.SlideOverflowInfo{}
		return true
	}
	return false
}

func (m *Model) prevSlide() bool {
	if len(m.slides) == 0 {
		return false
	}
	if m.fragmentStep > 0 {
		m.fragmentStep--
		return true
	}
	if m.currentIndex > 0 {
		m.currentIndex--
		m.fragmentStep = m.slides[m.currentIndex].FragmentCount
		m.scrollOffset = 0
		m.lastOverflow = renderer.SlideOverflowInfo{}
		return true
	}
	return false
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
	if m.imgRenderer != nil {
		m.imgRenderer.ClearCache()
	}
	renderer.ClearHeadingRenderCache()
	m.slides = slides
	if m.currentIndex >= len(m.slides) {
		m.currentIndex = len(m.slides) - 1
	}
	if cur := m.slides[m.currentIndex]; m.fragmentStep > cur.FragmentCount {
		m.fragmentStep = cur.FragmentCount
	}
}

// View renders the TUI screen using Bubble Tea v2's tea.View.
func (m *Model) View() tea.View {
	if m.quitting {
		m.pendingOverlays = nil
		v := tea.NewView("")
		v.AltScreen = true
		return v
	}

	if m.mode == ModeFilePicker {
		m.pendingOverlays = nil
		pickerView := RenderFilePicker(m.pickerDir, m.pickerEntries, m.pickerIndex, m.width, m.height, m.pickerErr)
		if m.configModal.open {
			pal := theme.ResolvePalette(parser.Directives{}, m.themeOverride)
			modal := RenderConfigModal(m.configModal, m.appConfig, m.width, m.height, pal)
			pickerView = overlayCenter(m.width, m.height, pickerView, modal)
		}
		v := tea.NewView(pickerView)
		v.AltScreen = true
		v.MouseMode = tea.MouseModeCellMotion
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

	var slideOutput string
	var overlays []renderer.GraphicOverlay
	modalOpen := m.configModal.open || m.showOverview || m.showHelp
	if m.transition.active && !modalOpen {
		slideOutput = renderTransitionFrame(m.transition, m.width, max(1, m.height-1))
		m.pendingOverlays = nil
	} else {
		slideOutput, overlays = m.renderCurrentSlideCellFrame()
	}

	// Overlays (Config, Overview, or Help modal)
	if m.configModal.open {
		m.pendingOverlays = nil
		modal := RenderConfigModal(m.configModal, m.appConfig, m.width, m.height, pal)
		slideOutput = overlayCenter(m.width, m.height-1, slideOutput, modal)
	} else if m.showOverview {
		m.pendingOverlays = nil
		modal := RenderOverviewModal(m.slides, m.currentIndex, m.overviewIndex, m.width, m.height, pal)
		slideOutput = overlayCenter(m.width, m.height-1, slideOutput, modal)
	} else if m.showHelp {
		m.pendingOverlays = nil
		modal := RenderHelpModal(m.width, m.height, pal)
		slideOutput = overlayCenter(m.width, m.height-1, slideOutput, modal)
	} else if !m.transition.active {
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

	slideTitle := truncateUI(ExtractSlideTitle(m.slides[m.currentIndex]), 24)
	marpWarn := ""
	if !m.hasMarpFrontmatter {
		marpWarn = " [no marp:true]"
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
	if !m.transition.active && m.lastOverflow.MaxScroll > 0 {
		var ovText string
		if m.lastOverflow.ScrollOffset > 0 {
			ovText = fmt.Sprintf(" ↕ %d/%d (+%dL) ", m.lastOverflow.ScrollOffset, m.lastOverflow.MaxScroll, m.lastOverflow.MaxScroll)
		} else {
			ovText = fmt.Sprintf(" ⚠ OVERFLOW +%dL ", m.lastOverflow.MaxScroll)
		}
		ovStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FBBF24")).
			Background(lipgloss.Color("#3B2F0E")).
			Bold(true)
		centerBadge = ovStyle.Render(ovText)
		if m.width >= 100 {
			centerBadge = centerStyle.Render(centerText) + " " + centerBadge
		}
	}

	// Right indicator: slide numbers, optional fragment progress, and percentage
	pct := int(float64(m.currentIndex+1) / float64(len(m.slides)) * 100)
	fragInfo := ""
	if cur := m.slides[m.currentIndex]; cur.FragmentCount > 0 {
		fragInfo = fmt.Sprintf(" [%d/%d]", m.fragmentStep, cur.FragmentCount)
	}
	pageInfo := lipgloss.NewStyle().
		Foreground(lipgloss.Color(pal.Primary)).
		Background(lipgloss.Color("#12151C")).
		Bold(true).
		Render(fmt.Sprintf("%d/%d%s (%d%%) [?] Help ", m.currentIndex+1, len(m.slides), fragInfo, pct))

	// Layout status bar across terminal width
	leftW := lipgloss.Width(fileInfo)
	centerW := lipgloss.Width(centerBadge)
	rightW := lipgloss.Width(pageInfo)

	gap1 := (m.width-centerW)/2 - leftW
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
	if modal == "" {
		return background
	}
	modalW := lipgloss.Width(modal)
	modalH := lipgloss.Height(modal)
	startX := max(0, (screenW-modalW)/2)
	startY := max(0, (screenH-modalH)/2)

	bgLayer := lipgloss.NewLayer(background).X(0).Y(0).Z(0)
	modalLayer := lipgloss.NewLayer(modal).X(startX).Y(startY).Z(1)
	return lipgloss.NewCompositor(bgLayer, modalLayer).Render()
}
