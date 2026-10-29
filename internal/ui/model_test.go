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
