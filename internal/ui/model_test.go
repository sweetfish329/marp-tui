package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/sweetfish329/marp-tui/internal/config"
	"github.com/sweetfish329/marp-tui/internal/image"
	"github.com/sweetfish329/marp-tui/internal/renderer"
)

func TestModelLifecycleAndVimNavigation(t *testing.T) {
	t.Setenv("TERM_PROGRAM", "herdr") // Force HalfBlock fallback for deterministic text assertions

	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "test.md")
	content := `---
marp: true
theme: default
---
# First Slide

---
# Second Slide
`
	if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	m, err := NewModel(Config{FilePath: filePath})
	if err != nil {
		t.Fatalf("failed to create model: %v", err)
	}

	if len(m.slides) != 2 {
		t.Fatalf("expected 2 slides, got %d", len(m.slides))
	}

	_, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})

	view := m.View()
	if !strings.Contains(view.Content, "First Slide") {
		t.Errorf("view should contain First Slide")
	}
	if strings.Contains(view.Content, "[halfblock]") || strings.Contains(view.Content, "[H:") {
		t.Errorf("status bar should not show removed protocol or heading mode badges")
	}

	// Navigate forward with 'l'
	_, _ = m.Update(tea.KeyPressMsg{Code: 'l', Text: "l"})
	if m.currentIndex != 1 {
		t.Fatalf("expected currentIndex 1 after pressing 'l', got %d", m.currentIndex)
	}
	if !strings.Contains(m.View().Content, "Second Slide") {
		t.Errorf("view should contain Second Slide")
	}

	// Navigate backward with 'h'
	_, _ = m.Update(tea.KeyPressMsg{Code: 'h', Text: "h"})
	if m.currentIndex != 0 {
		t.Fatalf("expected currentIndex 0 after pressing 'h', got %d", m.currentIndex)
	}
}

func TestDirectoryPickerAndMissingFrontmatter(t *testing.T) {
	t.Setenv("TERM_PROGRAM", "herdr")

	tmpDir := t.TempDir()

	marpFile := filepath.Join(tmpDir, "deck.md")
	marpContent := `---
marp: true
---
# Deck Title
`
	if err := os.WriteFile(marpFile, []byte(marpContent), 0644); err != nil {
		t.Fatal(err)
	}

	plainFile := filepath.Join(tmpDir, "notes.md")
	plainContent := `# Plain Notes
This file has no marp frontmatter.
`
	if err := os.WriteFile(plainFile, []byte(plainContent), 0644); err != nil {
		t.Fatal(err)
	}

	// 1. Directory argument opens File Picker TUI
	mDir, err := NewModel(Config{FilePath: tmpDir})
	if err != nil {
		t.Fatalf("expected directory model to succeed: %v", err)
	}
	if mDir.mode != ModeFilePicker {
		t.Fatalf("expected ModeFilePicker for directory, got %v", mDir.mode)
	}
	_, _ = mDir.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	pickerView := mDir.View().Content
	if !strings.Contains(pickerView, "deck.md") || !strings.Contains(pickerView, "notes.md") {
		t.Errorf("picker view should list both deck.md and notes.md")
	}
	if !strings.Contains(pickerView, "[no marp]") {
		t.Errorf("picker view should mark notes.md as lacking Marp frontmatter")
	}

	// 2. Selecting first item (deck.md with marp: true) opens ModePresentation
	_, _ = mDir.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if mDir.mode != ModePresentation {
		t.Errorf("expected ModePresentation after selecting deck.md, got %v", mDir.mode)
	}
	if !strings.Contains(mDir.View().Content, "Deck Title") {
		t.Errorf("expected presentation view to show 'Deck Title'")
	}

	// 3. Passing a file without marp frontmatter opens ModeFrontmatterWarning
	mWarn, err := NewModel(Config{FilePath: plainFile})
	if err != nil {
		t.Fatalf("expected plain markdown model to succeed: %v", err)
	}
	if mWarn.mode != ModeFrontmatterWarning {
		t.Fatalf("expected ModeFrontmatterWarning for plain markdown file, got %v", mWarn.mode)
	}
	_, _ = mWarn.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	warnView := mWarn.View().Content
	if !strings.Contains(warnView, "MISSING MARP FRONTMATTER") {
		t.Errorf("warning view should inform user that marp: true frontmatter is missing")
	}

	// 4. Pressing Enter on warning screen proceeds to ModePresentation
	_, _ = mWarn.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if mWarn.mode != ModePresentation {
		t.Errorf("expected ModePresentation after pressing Enter on warning screen, got %v", mWarn.mode)
	}
	if !strings.Contains(mWarn.View().Content, "Plain Notes") {
		t.Errorf("expected presentation view to render 'Plain Notes'")
	}
}

func TestCellSizeProbeAndOverlayFlush(t *testing.T) {
	t.Setenv("TMUX", "")
	t.Setenv("HERDR", "")
	t.Setenv("HERDR_PANE_ID", "")
	t.Setenv("WT_SESSION", "")
	t.Setenv("KITTY_WINDOW_ID", "")
	t.Setenv("KITTY_PID", "")
	t.Setenv("GHOSTTY_RESOURCES_DIR", "")
	t.Setenv("TERM_PROGRAM", "")
	t.Setenv("TERM", "xterm-256color")

	tmpDir := t.TempDir()
	slideFile := filepath.Join(tmpDir, "slides.md")
	content := `---
marp: true
---
<!-- _class: lead -->
# Overlay Test
`
	if err := os.WriteFile(slideFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	m, err := NewModel(Config{FilePath: slideFile})
	if err != nil {
		t.Fatal(err)
	}

	_, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})

	// Simulate Windows Terminal reporting Sixel capability (DA1 attribute 4) and 12x26 cell pixels
	_, _ = m.Update(uv.PrimaryDeviceAttributesEvent{62, 4})
	if m.imgRenderer.GetProtocol() != image.ProtocolSixel {
		t.Fatalf("expected DA1 attribute 4 in auto mode to upgrade protocol to Sixel, got %v", m.imgRenderer.GetProtocol())
	}

	_, _ = m.Update(uv.CellSizeEvent{Width: 12, Height: 26})
	w, h := m.imgRenderer.GetCellSize()
	if w != 12 || h != 26 {
		t.Fatalf("expected cell pixel size 12x26, got %dx%d", w, h)
	}

	// Render view to populate pendingOverlays
	_ = m.View()
	if len(m.pendingOverlays) != 1 {
		t.Fatalf("expected 1 pending heading overlay, got %d", len(m.pendingOverlays))
	}

	// Stale generation should be ignored
	_, staleCmd := m.Update(FlushOverlayMsg{Gen: m.overlayGen - 1})
	if staleCmd != nil {
		t.Errorf("expected stale FlushOverlayMsg to return nil cmd")
	}

	// Current generation should emit a RawMsg with synchronized Sixel overlay
	_, validCmd := m.Update(FlushOverlayMsg{Gen: m.overlayGen})
	if validCmd == nil {
		t.Fatalf("expected current FlushOverlayMsg to return non-nil raw overlay cmd")
	}
	rawMsg, ok := validCmd().(tea.RawMsg)
	if !ok {
		t.Fatalf("expected tea.RawMsg, got %T", validCmd())
	}
	seqStr, _ := rawMsg.Msg.(string)
	if !strings.Contains(seqStr, "\x1bP0;1") {
		t.Errorf("expected Sixel payload in overlay sequence")
	}
}

func TestMouseWheelAndFragmentNavigation(t *testing.T) {
	dir := t.TempDir()
	slideFile := filepath.Join(dir, "frag.md")
	content := "---\nmarp: true\n---\n# Slide 1\n\n* Step A\n* Step B\n\n---\n\n# Slide 2\n\nDone\n"
	if err := os.WriteFile(slideFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	m, err := NewModel(Config{FilePath: slideFile})
	if err != nil {
		t.Fatal(err)
	}

	// Wheel down advances fragment steps 0 -> 1 -> 2 -> next slide (index 1, step 0)
	_, _ = m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if m.currentIndex != 0 || m.fragmentStep != 1 {
		t.Fatalf("expected slide 0 step 1, got slide %d step %d", m.currentIndex, m.fragmentStep)
	}
	_, _ = m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if m.currentIndex != 0 || m.fragmentStep != 2 {
		t.Fatalf("expected slide 0 step 2, got slide %d step %d", m.currentIndex, m.fragmentStep)
	}
	_, _ = m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if m.currentIndex != 1 || m.fragmentStep != 0 {
		t.Fatalf("expected slide 1 step 0, got slide %d step %d", m.currentIndex, m.fragmentStep)
	}

	// Wheel up returns to previous slide at full fragment step (2), then decrements to 1
	_, _ = m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	if m.currentIndex != 0 || m.fragmentStep != 2 {
		t.Fatalf("expected slide 0 step 2 on wheel up, got slide %d step %d", m.currentIndex, m.fragmentStep)
	}
	_, _ = m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	if m.currentIndex != 0 || m.fragmentStep != 1 {
		t.Fatalf("expected slide 0 step 1 on wheel up, got slide %d step %d", m.currentIndex, m.fragmentStep)
	}
}

func TestConfigModalAndFontSelection(t *testing.T) {
	t.Cleanup(func() {
		_ = renderer.SetHeadingFontPath("")
		renderer.SetHeadingImageEnabled(true)
	})

	dir := t.TempDir()
	slideFile := filepath.Join(dir, "slides.md")
	cfgFile := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(slideFile, []byte("---\nmarp: true\n---\n# Config Test\n"), 0644); err != nil {
		t.Fatal(err)
	}

	m, err := NewModel(Config{
		FilePath:   slideFile,
		ConfigPath: cfgFile,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})

	// Open config modal with 'c'
	_, _ = m.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	if !m.configModal.open {
		t.Fatalf("expected config modal to open on 'c'")
	}

	// Render modal view to ensure no panic and expected title
	v := m.View()
	if !strings.Contains(v.Content, "SETTINGS") {
		t.Errorf("expected rendered view to include SETTINGS modal")
	}

	// Cycle theme (row 0: "" -> "default")
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	if m.themeOverride != "default" || m.appConfig.Theme != "default" {
		t.Fatalf("expected theme to cycle to 'default', got %q", m.themeOverride)
	}

	// Move down to Heading Font row (row 4) and open OS font picker
	for range cfgRowHeadingFont {
		_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !m.configModal.selectingFont {
		t.Fatalf("expected font picker subview to open")
	}
	if len(m.configModal.fonts) == 0 || m.configModal.fonts[0].Path != "" {
		t.Fatalf("expected first font option to be Auto (OS Default), got %+v", m.configModal.fonts)
	}

	// Select Auto (OS Default) and save config with 's'
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.configModal.selectingFont {
		t.Fatalf("expected font picker to close after Enter")
	}
	_, _ = m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})

	saved, err := config.LoadFrom(cfgFile)
	if err != nil {
		t.Fatalf("failed to load saved config: %v", err)
	}
	if saved.Theme != "default" {
		t.Errorf("expected saved theme 'default', got %q", saved.Theme)
	}
}

func TestOverflowStatusBarAndScrolling(t *testing.T) {
	tmpDir := t.TempDir()
	mdPath := filepath.Join(tmpDir, "overflow.md")

	var sb strings.Builder
	sb.WriteString("---\nmarp: true\n---\n## Overflow Slide\n\n")
	for i := 1; i <= 25; i++ {
		sb.WriteString("- Overflow item row\n")
	}
	sb.WriteString("\n---\n## Second Slide\n\nShort text.\n")

	if err := os.WriteFile(mdPath, []byte(sb.String()), 0644); err != nil {
		t.Fatal(err)
	}

	m, err := NewModel(Config{
		FilePath: mdPath,
		AppConfig: config.AppConfig{
			Protocol:   "halfblock",
			Transition: config.TransitionNone,
		},
	})
	if err != nil {
		t.Fatalf("NewModel error: %v", err)
	}
	m.width = 90
	m.height = 20

	viewTop := m.View().Content
	if m.lastOverflow.MaxScroll <= 0 {
		t.Fatalf("expected overflow on slide 0, got %+v", m.lastOverflow)
	}
	if !strings.Contains(viewTop, "OVERFLOW") {
		t.Errorf("expected OVERFLOW badge in status bar")
	}

	// Scroll down with Shift+J ('J')
	_, _ = m.Update(tea.KeyPressMsg{Code: 'J', Text: "J"})
	if m.scrollOffset != 1 {
		t.Errorf("expected scrollOffset=1 after 'J', got %d", m.scrollOffset)
	}

	// Scroll up with Shift+K ('K')
	_, _ = m.Update(tea.KeyPressMsg{Code: 'K', Text: "K"})
	if m.scrollOffset != 0 {
		t.Errorf("expected scrollOffset=0 after 'K', got %d", m.scrollOffset)
	}

	// Scroll down then advance to next slide: scrollOffset must reset to 0
	_, _ = m.Update(tea.KeyPressMsg{Code: 'J', Text: "J"})
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	if m.currentIndex != 1 {
		t.Fatalf("expected currentIndex=1, got %d", m.currentIndex)
	}
	if m.scrollOffset != 0 {
		t.Errorf("expected scrollOffset to reset to 0 on slide change, got %d", m.scrollOffset)
	}
}
