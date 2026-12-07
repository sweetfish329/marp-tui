package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/sweetfish329/marp-tui/internal/config"
	"github.com/sweetfish329/marp-tui/internal/image"
)

func TestRenderTransitionFrames(t *testing.T) {
	from := "\x1b[38;2;255;255;255m\x1b[48;2;40;60;90mSLIDE ONE\x1b[0m"
	to := "\x1b[38;2;200;240;180m\x1b[48;2;30;30;30mSLIDE TWO\x1b[0m"

	// Fade out half keeps fromFrame content with dimmed RGB values
	fadeEarly := renderTransitionFrame(transitionState{
		active: true, mode: config.TransitionFade, direction: 1, step: 1, totalSteps: 6,
		fromFrame: from, toFrame: to,
	}, 20, 5)
	if !strings.Contains(fadeEarly, "SLIDE ONE") || strings.Contains(fadeEarly, "38;2;255;255;255") {
		t.Fatalf("expected dimmed SLIDE ONE in early fade, got %q", fadeEarly)
	}

	// Fade in half shows toFrame content with dimmed RGB values
	fadeLate := renderTransitionFrame(transitionState{
		active: true, mode: config.TransitionFade, direction: 1, step: 4, totalSteps: 6,
		fromFrame: from, toFrame: to,
	}, 20, 5)
	if !strings.Contains(fadeLate, "SLIDE TWO") || strings.Contains(fadeLate, "38;2;200;240;180") {
		t.Fatalf("expected dimmed SLIDE TWO in late fade, got %q", fadeLate)
	}

	// Horizontal slide renders without panic and produces output
	hSlide := renderTransitionFrame(transitionState{
		active: true, mode: config.TransitionSlide, direction: 1, step: 3, totalSteps: 6,
		fromFrame: from, toFrame: to,
	}, 20, 5)
	if strings.TrimSpace(hSlide) == "" {
		t.Fatalf("expected non-empty horizontal slide frame")
	}

	// Vertical slide renders without panic and produces output
	vSlide := renderTransitionFrame(transitionState{
		active: true, mode: config.TransitionSlideVertical, direction: -1, step: 3, totalSteps: 6,
		fromFrame: from, toFrame: to,
	}, 20, 5)
	if strings.TrimSpace(vSlide) == "" {
		t.Fatalf("expected non-empty vertical slide frame")
	}
}

func TestModelSlideTransitionLifecycle(t *testing.T) {
	dir := t.TempDir()
	mdPath := filepath.Join(dir, "deck.md")
	content := "---\nmarp: true\n---\n# Slide 1\n\n---\n# Slide 2\n"
	if err := os.WriteFile(mdPath, []byte(content), 0644); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	appCfg := config.DefaultConfig()
	appCfg.Transition = config.TransitionSlide
	appCfg.TransitionDurationMs = 500
	appCfg.Protocol = "sixel"

	cfgPath := filepath.Join(dir, "config.yaml")
	m, err := NewModel(Config{
		FilePath:   mdPath,
		AppConfig:  appCfg,
		ConfigPath: cfgPath,
	})
	if err != nil {
		t.Fatalf("NewModel failed: %v", err)
	}
	defer m.closeWatcher()

	// Set window size
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	// Navigate to slide 2 -> transition should activate with pre-rendered target title
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	if cmd == nil {
		t.Fatalf("expected transition tick command on slide change")
	}
	if !m.transition.active || m.currentIndex != 1 {
		t.Fatalf("expected active transition to slide 1, got active=%v idx=%d", m.transition.active, m.currentIndex)
	}
	if !strings.Contains(m.transition.toFrame, "Slide 2") {
		t.Fatalf("expected pre-rendered cell frame to include target title before animation starts")
	}
	if v := m.View().Content; v == "" {
		t.Fatalf("expected non-empty view during transition")
	}

	// Advance ticks until completion
	gen := m.transition.gen
	total := m.transition.totalSteps
	for i := 0; i < total; i++ {
		m.Update(TransitionTickMsg{Gen: gen})
	}
	if m.transition.active {
		t.Fatalf("expected transition to complete after %d ticks", total)
	}

	// Open settings modal and press Enter on Theme row -> should save instead of cycling Theme
	m.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	if !m.configModal.open {
		t.Fatalf("expected config modal to open")
	}
	beforeTheme := m.appConfig.Theme
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.appConfig.Theme != beforeTheme {
		t.Fatalf("expected Enter in settings modal not to cycle theme, changed %q -> %q", beforeTheme, m.appConfig.Theme)
	}
	if _, err := os.Stat(cfgPath); err != nil {
		t.Fatalf("expected Enter in settings modal to save config.yaml: %v", err)
	}
}

func TestPerSlideTransitionDirectiveOverride(t *testing.T) {
	dir := t.TempDir()
	mdPath := filepath.Join(dir, "deck.md")
	content := "---\nmarp: true\n---\n# Slide 1\n\n---\n<!-- _transition: fade 600ms -->\n# Slide 2\n\n---\n<!-- _transition: none -->\n# Slide 3\n"
	if err := os.WriteFile(mdPath, []byte(content), 0644); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	appCfg := config.DefaultConfig()
	appCfg.Transition = config.TransitionNone // global is none, slide 2 overrides to fade

	m, err := NewModel(Config{
		FilePath:   mdPath,
		AppConfig:  appCfg,
		ConfigPath: filepath.Join(dir, "config.yaml"),
	})
	if err != nil {
		t.Fatalf("NewModel failed: %v", err)
	}
	defer m.closeWatcher()
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	// Moving to slide 2 should trigger fade transition from directive despite global=none
	m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	if !m.transition.active || m.transition.mode != config.TransitionFade {
		t.Fatalf("expected directive-driven fade transition on slide 2, got active=%v mode=%q", m.transition.active, m.transition.mode)
	}

	// Moving to slide 3 (_transition: none) should NOT animate even if global were fade
	m.appConfig.Transition = config.TransitionFade
	m.transition.cancel()
	m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	if m.transition.active {
		t.Fatalf("expected _transition: none on slide 3 to suppress transition")
	}
}

func TestOverlayFadeInStepsAndCancellation(t *testing.T) {
	dir := t.TempDir()
	mdPath := filepath.Join(dir, "fade_overlay.md")
	content := "---\nmarp: true\n---\n# Heading One\n\n---\n# Heading Two\n"
	if err := os.WriteFile(mdPath, []byte(content), 0644); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	appCfg := config.DefaultConfig()
	appCfg.Protocol = "kitty"
	appCfg.Transition = config.TransitionNone

	m, err := NewModel(Config{
		FilePath:   mdPath,
		AppConfig:  appCfg,
		ConfigPath: filepath.Join(dir, "config.yaml"),
	})
	if err != nil {
		t.Fatalf("NewModel failed: %v", err)
	}
	defer m.closeWatcher()

	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	_ = m.View() // populates m.pendingOverlays with H1 heading image
	if len(m.pendingOverlays) == 0 {
		t.Fatalf("expected pending heading overlay for slide 1")
	}

	gen := m.overlayGen
	// Intermediate fade steps should each emit a command (raw frame + next step tick)
	for step := 0; step < len(image.OverlayFadeAlphas); step++ {
		_, cmd := m.Update(FlushOverlayMsg{Gen: gen, Step: step, Fade: true})
		if cmd == nil {
			t.Fatalf("expected non-nil cmd at fade step %d", step)
		}
	}
	// Final step renders final 100% overlay
	_, finalCmd := m.Update(FlushOverlayMsg{Gen: gen, Step: len(image.OverlayFadeAlphas), Fade: true})
	if finalCmd == nil {
		t.Fatalf("expected non-nil cmd at final overlay step")
	}
	// Stale generation should be ignored
	_, staleCmd := m.Update(FlushOverlayMsg{Gen: gen - 1, Step: 0, Fade: true})
	if staleCmd != nil {
		t.Fatalf("expected stale FlushOverlayMsg generation to be ignored")
	}

	// Setting ImageFadeMs to 0 disables multi-step fade interval
	m.appConfig.SetImageFadeMs(0)
	if iv := m.overlayFadeStepInterval(); iv != 0 {
		t.Fatalf("expected 0 fade step interval when disabled, got %v", iv)
	}
}

func TestParallelOverlayPrepAndFadeOverlap(t *testing.T) {
	dir := t.TempDir()
	mdPath := filepath.Join(dir, "parallel.md")
	content := "---\nmarp: true\n---\n# Slide One\n\n---\n# Slide Two\n\nBody text\n"
	if err := os.WriteFile(mdPath, []byte(content), 0644); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	appCfg := config.DefaultConfig()
	appCfg.Protocol = "kitty"
	appCfg.Transition = config.TransitionFade
	appCfg.TransitionDurationMs = 350
	appCfg.SetImageFadeMs(110)

	m, err := NewModel(Config{
		FilePath:   mdPath,
		AppConfig:  appCfg,
		ConfigPath: filepath.Join(dir, "config.yaml"),
	})
	if err != nil {
		t.Fatalf("NewModel failed: %v", err)
	}
	defer m.closeWatcher()
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})

	// Navigate to slide 2 with fade transition -> should start immediately with overlapped cell duration
	m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	if !m.transition.active || m.transition.mode != config.TransitionFade {
		t.Fatalf("expected active fade transition")
	}
	fullSteps, _ := computeTransitionTiming(350)
	if m.transition.totalSteps >= fullSteps {
		t.Fatalf("expected fade cell steps (%d) to be shortened for overlay fade overlap (< %d)", m.transition.totalSteps, fullSteps)
	}
	// Target fade cell frame should keep body text while reserving blank space for vector heading
	if !strings.Contains(m.transition.toFrame, "Body text") {
		t.Fatalf("expected fade target frame to contain body text")
	}
	if strings.Contains(m.transition.toFrame, "Slide Two") {
		t.Fatalf("expected fade target frame to reserve blank space for vector heading to avoid text->image flash")
	}

	// Simulate concurrent goroutine finishing overlay prep before transition completes
	gen := m.transition.gen
	prepCmd := m.prepareTransitionOverlaysCmd(gen)
	if prepCmd == nil {
		t.Fatalf("expected non-nil prepareTransitionOverlaysCmd")
	}
	readyMsg := prepCmd()
	if _, ok := readyMsg.(TransitionOverlaysReadyMsg); !ok {
		t.Fatalf("expected TransitionOverlaysReadyMsg, got %T", readyMsg)
	}
	m.Update(readyMsg)
	if !m.transition.overlaysReady || len(m.transition.finalOverlays) == 0 {
		t.Fatalf("expected transition overlaysReady=true with non-empty overlays")
	}

	// Completing the transition should hand off pre-computed overlays directly to pendingOverlays
	total := m.transition.totalSteps
	for i := 0; i < total; i++ {
		m.Update(TransitionTickMsg{Gen: gen})
	}
	if m.transition.active {
		t.Fatalf("expected transition to finish")
	}
	if len(m.pendingOverlays) == 0 {
		t.Fatalf("expected pendingOverlays to be populated from parallel preparation")
	}

	// Also verify late-arriving TransitionOverlaysReadyMsg triggers immediate FlushOverlayMsg
	m.waitingOverlayTransGen = 99
	_, lateCmd := m.Update(TransitionOverlaysReadyMsg{Gen: 99, Overlays: m.pendingOverlays})
	if lateCmd == nil {
		t.Fatalf("expected late TransitionOverlaysReadyMsg to trigger immediate FlushOverlayMsg")
	}
	if _, ok := lateCmd().(FlushOverlayMsg); !ok {
		t.Fatalf("expected FlushOverlayMsg from late ready handoff")
	}
}
