package filter

import (
	"AndroidSafeLocal/internal/sorter"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// MediaExtensions is the set of supported media file extensions (lowercase, leading dot).
var MediaExtensions = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".bmp": true, ".webp": true,
	".heic": true, ".heif": true, ".raw": true, ".cr2": true, ".nef": true, ".arw": true,
	".mp4": true, ".mov": true, ".avi": true, ".mkv": true, ".wmv": true, ".flv": true,
	".3gp": true, ".webm": true, ".m4v": true,
	".mp3": true, ".wav": true, ".flac": true, ".aac": true, ".ogg": true, ".m4a": true,
}

// ExcludePreset defines a built-in exclusion rule with a stable ID and patterns.
type ExcludePreset struct {
	ID          string
	Patterns    []string
	LegacyLabel string
}

// ExcludePresets lists all built-in one-click exclusion presets.
var ExcludePresets = []ExcludePreset{
	{ID: "whatsapp_status", Patterns: []string{".statuses"}, LegacyLabel: "WhatsApp Status"},
	{ID: "thumbnails", Patterns: []string{".thumbnails"}, LegacyLabel: "Thumbnails (.thumbnails)"},
	{ID: "temp_files", Patterns: []string{".tmp", ".temp"}, LegacyLabel: "Temp files (.tmp / .temp)"},
	{ID: "android_data", Patterns: []string{"/android/data/"}, LegacyLabel: "Android app cache (/Android/data/)"},
	{ID: "screenshots", Patterns: []string{"/screenshots/"}, LegacyLabel: "Screenshots"},
	{ID: "voice", Patterns: []string{"/voice/"}, LegacyLabel: "Voice messages"},
	{ID: "trash", Patterns: []string{".trash"}, LegacyLabel: "Trash"},
}

// ShouldBackupFile determines whether a file extension qualifies for backup.
func ShouldBackupFile(filePath string, includeDocs bool) bool {
	ext := strings.ToLower(path.Ext(filepath.ToSlash(filePath)))
	if MediaExtensions[ext] {
		return true
	}
	if includeDocs && sorter.IsDocument(filePath) {
		return true
	}
	return false
}

// ParseExcludePatterns splits comma-separated custom patterns into lowercase trimmed tokens.
func ParseExcludePatterns(raw string) []string {
	var out []string
	for _, p := range strings.Split(raw, ",") {
		if p = strings.TrimSpace(strings.ToLower(p)); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// NormalizePresetIDs converts either stable preset IDs or legacy English labels
// into deduplicated, valid preset IDs.
func NormalizePresetIDs(raw []string) []string {
	byID := make(map[string]string, len(ExcludePresets))
	byLegacy := make(map[string]string, len(ExcludePresets))
	for _, p := range ExcludePresets {
		byID[p.ID] = p.ID
		byLegacy[p.LegacyLabel] = p.ID
	}
	seen := make(map[string]bool, len(raw))
	var out []string
	for _, item := range raw {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		id, ok := byID[item]
		if !ok {
			id, ok = byLegacy[item]
		}
		if ok && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// ExpandPresets returns the exclusion patterns associated with the given preset IDs
// (or legacy labels).
func ExpandPresets(idsOrLegacy []string) []string {
	normalized := NormalizePresetIDs(idsOrLegacy)
	selected := make(map[string]bool, len(normalized))
	for _, id := range normalized {
		selected[id] = true
	}
	var patterns []string
	for _, p := range ExcludePresets {
		if selected[p.ID] {
			patterns = append(patterns, p.Patterns...)
		}
	}
	return patterns
}

// BuildExcludePatterns combines selected preset IDs and raw custom patterns.
func BuildExcludePatterns(presetIDs []string, customRaw string) []string {
	patterns := ExpandPresets(presetIDs)
	patterns = append(patterns, ParseExcludePatterns(customRaw)...)
	return patterns
}

// IsExcluded returns true when filePath matches any exclusion pattern.
// Supports glob patterns against the basename (e.g., *.tmp, thumb*) and
// case-insensitive substring matches against the normalized slash path.
func IsExcluded(filePath string, patterns []string) bool {
	lowerPath := strings.ToLower(filepath.ToSlash(filePath))
	base := strings.ToLower(path.Base(lowerPath))
	for _, p := range patterns {
		if p == "" {
			continue
		}
		if strings.ContainsAny(p, "*?[") {
			if ok, _ := path.Match(p, base); ok {
				return true
			}
		}
		if strings.Contains(lowerPath, p) {
			return true
		}
	}
	return false
}

// ParseDateFilter parses a "YYYY-MM-DD" string into a midnight UTC time.Time.
// Empty input yields zero Time and nil error (meaning no date filter).
func ParseDateFilter(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, nil
	}
	return time.Parse("2006-01-02", raw)
}

// IsAfterDate reports whether a file with the given timestamp (e.g.,
// "2024-05-20 15:30" or "2024-05-20") falls on or after filter.
// Files with empty/unparseable timestamps are kept so unknown dates are not lost.
func IsAfterDate(fileTimestamp string, filter time.Time) bool {
	if filter.IsZero() {
		return true
	}
	ts := strings.TrimSpace(fileTimestamp)
	if ts == "" {
		return true
	}
	var parsed time.Time
	var err error
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		parsed, err = time.Parse(layout, ts)
		if err == nil {
			break
		}
	}
	if err != nil && len(ts) >= 10 {
		parsed, err = time.Parse("2006-01-02", ts[:10])
	}
	if err != nil {
		return true
	}
	fileDay := time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, time.UTC)
	filterDay := time.Date(filter.Year(), filter.Month(), filter.Day(), 0, 0, 0, 0, time.UTC)
	return !fileDay.Before(filterDay)
}

// SplitSources parses comma- or newline-separated Android source paths into
// a deduplicated slice preserving order.
func SplitSources(raw string) []string {
	replacer := strings.NewReplacer("\r\n", ",", "\n", ",", ";", ",")
	parts := strings.Split(replacer.Replace(raw), ",")
	seen := make(map[string]bool, len(parts))
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}
