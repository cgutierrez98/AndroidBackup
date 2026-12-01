package ui

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/widget"
)

const (
	maxDisplayLogLines = 500
	maxExportLogLines  = 50000
	logFlushInterval   = 150 * time.Millisecond
)

// LogView buffers log messages safely across goroutines and batches UI updates
// onto Fyne's main thread so large backups stay responsive.
type LogView struct {
	Entry        *widget.Entry
	mu           sync.Mutex
	displayLines []string
	exportLines  []string
	dirty        bool
	stopCh       chan struct{}
	stopOnce     sync.Once
}

// NewLogView creates a new LogView and starts its background flush ticker.
func NewLogView() *LogView {
	entry := widget.NewMultiLineEntry()
	entry.SetMinRowsVisible(6)
	entry.Disable()

	lv := &LogView{
		Entry:  entry,
		stopCh: make(chan struct{}),
	}
	go lv.flushLoop()
	return lv
}

// Append adds a timestamped log message safely from any goroutine.
func (lv *LogView) Append(msg string) {
	ts := time.Now().Format("15:04:05")
	line := fmt.Sprintf("[%s] %s", ts, msg)

	lv.mu.Lock()
	lv.displayLines = append(lv.displayLines, line)
	if len(lv.displayLines) > maxDisplayLogLines {
		lv.displayLines = append([]string(nil), lv.displayLines[len(lv.displayLines)-maxDisplayLogLines:]...)
	}
	lv.exportLines = append(lv.exportLines, line)
	if len(lv.exportLines) > maxExportLogLines {
		lv.exportLines = append([]string(nil), lv.exportLines[len(lv.exportLines)-maxExportLogLines:]...)
	}
	lv.dirty = true
	lv.mu.Unlock()
}

// ExportText returns the full retained log text for saving to disk.
func (lv *LogView) ExportText() string {
	lv.mu.Lock()
	defer lv.mu.Unlock()
	if len(lv.exportLines) == 0 {
		return ""
	}
	return strings.Join(lv.exportLines, "\n") + "\n"
}

func (lv *LogView) flushLoop() {
	ticker := time.NewTicker(logFlushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-lv.stopCh:
			return
		case <-ticker.C:
			lv.mu.Lock()
			if !lv.dirty {
				lv.mu.Unlock()
				continue
			}
			text := strings.Join(lv.displayLines, "\n")
			lv.dirty = false
			lv.mu.Unlock()

			fyne.Do(func() {
				lv.Entry.SetText(text)
				lv.Entry.CursorRow = strings.Count(text, "\n")
				lv.Entry.Refresh()
			})
		}
	}
}

// Stop terminates the background flush loop cleanly.
func (lv *LogView) Stop() {
	lv.stopOnce.Do(func() {
		close(lv.stopCh)
	})
}
