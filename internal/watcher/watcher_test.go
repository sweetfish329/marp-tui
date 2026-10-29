package watcher

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestFileWatcher(t *testing.T) {
	tmpDir := t.TempDir()
	target := filepath.Join(tmpDir, "slides.md")
	if err := os.WriteFile(target, []byte("# Hello"), 0644); err != nil {
		t.Fatalf("failed writing test file: %v", err)
	}

	fw, err := NewFileWatcher(target)
	if err != nil {
		t.Fatalf("failed creating watcher: %v", err)
	}
	defer fw.Close()

	var triggerCount int32
	changed := make(chan struct{}, 5)
	err = fw.Start(func() {
		atomic.AddInt32(&triggerCount, 1)
		changed <- struct{}{}
	})
	if err != nil {
		t.Fatalf("failed starting watcher: %v", err)
	}

	// Wait for watcher to register
	time.Sleep(100 * time.Millisecond)

	// Write changes
	if err := os.WriteFile(target, []byte("# Updated"), 0644); err != nil {
		t.Fatalf("failed writing update: %v", err)
	}

	select {
	case <-changed:
		// Success
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for file watcher callback")
	}

	if atomic.LoadInt32(&triggerCount) != 1 {
		t.Errorf("expected exactly 1 debounced trigger, got %d", atomic.LoadInt32(&triggerCount))
	}
}
