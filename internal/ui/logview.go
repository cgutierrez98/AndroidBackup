package ui

import (
	"fmt"
	"image/color"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

const (
	maxDisplayLogLines = 1000
	maxExportLogLines  = 50000
	logFlushInterval   = 150 * time.Millisecond
)

type logSeverity uint8

const (
	sevInfo logSeverity = iota
	sevSuccess
	sevWarn
	sevError
	sevSkip
)

type logEntry struct {
	Text     string
	Severity logSeverity
}

// LogView buffers log lines across goroutines and renders them in a color-coded
// virtualized widget.List with filtering, clearing, and full text export.
type LogView struct {
	List         *widget.List
	box          *fyne.Container
	mu           sync.Mutex
	allLines     []logEntry
	exportLines  []string
	visibleLines []logEntry
	errorsOnly   bool
	dirty        bool
	stopCh       chan struct{}
	stopOnce     sync.Once
}

// NewLogView creates a new color-coded LogView and starts its background flush ticker.
func NewLogView() *LogView {
	lv := &LogView{
		stopCh: make(chan struct{}),
	}

	lv.List = widget.NewList(
		func() int {
			lv.mu.Lock()
			n := len(lv.visibleLines)
			lv.mu.Unlock()
			return n
		},
		func() fyne.CanvasObject {
			txt := canvas.NewText("", color.RGBA{0xCD, 0xD6, 0xF4, 0xFF})
			txt.TextSize = 12
			txt.TextStyle = fyne.TextStyle{Monospace: true}
			return txt
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			lv.mu.Lock()
			var entry logEntry
			if id >= 0 && id < len(lv.visibleLines) {
				entry = lv.visibleLines[id]
			}
			lv.mu.Unlock()

			txt := obj.(*canvas.Text)
			txt.Text = entry.Text
			txt.Color = severityColor(entry.Severity)
			txt.Refresh()
		},
	)
	lv.List.HideSeparators = true

	// Give the list a minimum vertical height so it renders crisply inside the bottom accordion.
	bg := canvas.NewRectangle(color.RGBA{0x11, 0x11, 0x1B, 0xFF})
	bg.SetMinSize(fyne.NewSize(0, 145))
	lv.box = container.NewStack(bg, lv.List)

	go lv.flushLoop()
	return lv
}

// Widget returns the display container to embed in the UI.
func (lv *LogView) Widget() fyne.CanvasObject {
	return lv.box
}

func severityColor(s logSeverity) color.Color {
	switch s {
	case sevError:
		return color.RGBA{0xF3, 0x8B, 0xA8, 0xFF} // Red
	case sevWarn:
		return color.RGBA{0xF9, 0xE2, 0xAF, 0xFF} // Amber
	case sevSuccess:
		return color.RGBA{0xA6, 0xE3, 0xA1, 0xFF} // Green
	case sevSkip:
		return color.RGBA{0x93, 0x99, 0xB2, 0xFF} // Muted gray
	default:
		return color.RGBA{0xCD, 0xD6, 0xF4, 0xFF} // Crisp light text
	}
}

func detectSeverity(msg string) logSeverity {
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "fail") || strings.Contains(lower, "fallo") ||
		strings.Contains(lower, "fallida") || strings.Contains(lower, "error"):
		return sevError
	case strings.HasPrefix(lower, "warn") || strings.Contains(lower, "aviso") ||
		strings.Contains(lower, "cancel") || strings.Contains(lower, "⚠"):
		return sevWarn
	case strings.HasPrefix(lower, "skip") || strings.HasPrefix(lower, "omitido"):
		return sevSkip
	case strings.Contains(lower, "✓") || strings.Contains(lower, "finished") ||
		strings.Contains(lower, "finalizado") || strings.Contains(lower, "created") ||
		strings.Contains(lower, "creada") || strings.Contains(lower, "saved") ||
		strings.Contains(lower, "guardado") || strings.Contains(lower, "complete") ||
		strings.Contains(lower, "completa"):
		return sevSuccess
	default:
		return sevInfo
	}
}

// Append adds a timestamped log message safely from any goroutine.
func (lv *LogView) Append(msg string) {
	ts := time.Now().Format("15:04:05")
	line := fmt.Sprintf("[%s] %s", ts, msg)
	entry := logEntry{Text: line, Severity: detectSeverity(msg)}

	lv.mu.Lock()
	lv.allLines = append(lv.allLines, entry)
	if len(lv.allLines) > maxDisplayLogLines {
		lv.allLines = append([]logEntry(nil), lv.allLines[len(lv.allLines)-maxDisplayLogLines:]...)
	}
	lv.exportLines = append(lv.exportLines, line)
	if len(lv.exportLines) > maxExportLogLines {
		lv.exportLines = append([]string(nil), lv.exportLines[len(lv.exportLines)-maxExportLogLines:]...)
	}
	lv.dirty = true
	lv.mu.Unlock()
}

// SetErrorsOnly toggles filtering to only errors and warnings.
func (lv *LogView) SetErrorsOnly(errorsOnly bool) {
	lv.mu.Lock()
	lv.errorsOnly = errorsOnly
	lv.rebuildVisibleLocked()
	lv.mu.Unlock()

	fyne.Do(func() {
		lv.List.Refresh()
		lv.List.ScrollToBottom()
	})
}

// Clear clears the visible display log buffer.
func (lv *LogView) Clear() {
	lv.mu.Lock()
	lv.allLines = nil
	lv.visibleLines = nil
	lv.dirty = false
	lv.mu.Unlock()

	fyne.Do(func() {
		lv.List.Refresh()
	})
}

func (lv *LogView) rebuildVisibleLocked() {
	if !lv.errorsOnly {
		lv.visibleLines = append([]logEntry(nil), lv.allLines...)
		return
	}
	filtered := make([]logEntry, 0, len(lv.allLines))
	for _, e := range lv.allLines {
		if e.Severity == sevError || e.Severity == sevWarn {
			filtered = append(filtered, e)
		}
	}
	lv.visibleLines = filtered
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
			lv.rebuildVisibleLocked()
			lv.dirty = false
			lv.mu.Unlock()

			fyne.Do(func() {
				lv.List.Refresh()
				lv.List.ScrollToBottom()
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
