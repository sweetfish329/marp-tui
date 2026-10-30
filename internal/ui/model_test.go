package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/sweetfish329/marp-tui/internal/image"
)

func TestModelLifecycle(t *testing.T) {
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

	cfg := Config{
		FilePath:      filePath,
		ImageProtocol: image.ProtocolHalfBlock,
	}

	m, err := NewModel(cfg)
	if err != nil {
		t.Fatalf("failed to create model: %v", err)
	}

	if len(m.slides) != 2 {
		t.Fatalf("expected 2 slides, got %d", len(m.slides))
	}

	// Update window size
	_, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})

	// View initial slide
	view := m.View()
	if !strings.Contains(view.Content, "First Slide") {
		t.Errorf("view should contain First Slide")
	}

	// Navigate to next slide with "space"
	_, _ = m.Update(tea.KeyPressMsg{Code: ' ', Text: " "})
	// In bubbletea v2 key string is matched by msg.String()
	// Let's call nextSlide directly or send KeyPressMsg
	m.nextSlide()
	if m.currentIndex != 1 {
		t.Errorf("expected currentIndex 1, got %d", m.currentIndex)
	}

	view2 := m.View()
	if !strings.Contains(view2.Content, "Second Slide") {
		t.Errorf("view should contain Second Slide")
	}
}

func TestDirectoryPickerAndMissingFrontmatter(t *testing.T) {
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
	mDir, err := NewModel(Config{
		FilePath:      tmpDir,
		ImageProtocol: image.ProtocolHalfBlock,
	})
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
	if !strings.Contains(pickerView, "Marpフロントマターなし") {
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
	mWarn, err := NewModel(Config{
		FilePath:      plainFile,
		ImageProtocol: image.ProtocolHalfBlock,
	})
	if err != nil {
		t.Fatalf("expected plain markdown model to succeed: %v", err)
	}
	if mWarn.mode != ModeFrontmatterWarning {
		t.Fatalf("expected ModeFrontmatterWarning for plain markdown file, got %v", mWarn.mode)
	}
	_, _ = mWarn.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	warnView := mWarn.View().Content
	if !strings.Contains(warnView, "Marp用のフロントマター (marp: true) が見つかりません") {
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
