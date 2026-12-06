package watcher

import (
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// FileWatcher monitors a presentation file for changes with debouncing.
type FileWatcher struct {
	targetFile string
	watcher    *fsnotify.Watcher
	debounce   time.Duration
	done       chan struct{}
	closeOnce  sync.Once
	mu         sync.Mutex
	timer      *time.Timer
}

// NewFileWatcher creates a new FileWatcher for the specified file.
func NewFileWatcher(targetFile string) (*FileWatcher, error) {
	absPath, err := filepath.Abs(targetFile)
	if err != nil {
		return nil, err
	}

	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	return &FileWatcher{
		targetFile: absPath,
		watcher:    w,
		debounce:   100 * time.Millisecond,
		done:       make(chan struct{}),
	}, nil
}

// Start begins watching the target file and its parent directory.
// The callback is invoked when a change settles.
func (fw *FileWatcher) Start(onChange func()) error {
	dir := filepath.Dir(fw.targetFile)

	// Watch the file and the parent directory (to handle atomic saves/renames)
	if err := fw.watcher.Add(dir); err != nil {
		return err
	}
	_ = fw.watcher.Add(fw.targetFile)

	go func() {
		targetBase := filepath.Base(fw.targetFile)

		for {
			select {
			case <-fw.done:
				return
			case event, ok := <-fw.watcher.Events:
				if !ok {
					return
				}

				// Check if event belongs to our target file
				eventBase := filepath.Base(event.Name)
				if !strings.EqualFold(eventBase, targetBase) {
					continue
				}

				// Relevant operations: Write, Create, Rename
				if event.Has(fsnotify.Write) || event.Has(fsnotify.Create) || event.Has(fsnotify.Rename) {
					fw.mu.Lock()
					if fw.timer != nil {
						fw.timer.Stop()
					}
					fw.timer = time.AfterFunc(fw.debounce, func() {
						// Re-add watch on target file in case of rename/atomic save
						_ = fw.watcher.Add(fw.targetFile)
						onChange()
					})
					fw.mu.Unlock()
				}

			case _, ok := <-fw.watcher.Errors:
				if !ok {
					return
				}
			}
		}
	}()

	return nil
}

// Close stops watching and releases resources.
func (fw *FileWatcher) Close() error {
	var err error
	fw.closeOnce.Do(func() {
		close(fw.done)
		fw.mu.Lock()
		if fw.timer != nil {
			fw.timer.Stop()
		}
		fw.mu.Unlock()
		err = fw.watcher.Close()
	})
	return err
}
