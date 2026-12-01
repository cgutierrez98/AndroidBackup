package device

import (
	"AndroidSafeLocal/internal/adb"
	"bufio"
	"context"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// File represents a file on the Android device.
type File struct {
	Path       string
	Size       int64
	Timestamp  string
	IsDir      bool
	SourceRoot string
}

// CommandRunner abstracts ADB command execution for Walker.
type CommandRunner interface {
	RunCommandContext(ctx context.Context, args ...string) (string, error)
}

// Walker handles recursive device file system traversal.
type Walker struct {
	client CommandRunner
}

// reLsLine parses a single `ls -l` line; compiled once at package level.
// Matches: perms links [owner] [group] size YYYY-MM-DD HH:MM name
var reLsLine = regexp.MustCompile(`^([dl-][rwxst-]{9})\s+\d+(?:\s+\S+){0,2}\s+(\d+)\s+(\d{4}-\d{2}-\d{2})\s+(\d{2}:\d{2})\s+(.+)$`)

// NewWalker creates a new Walker using the provided CommandRunner (typically *adb.Client).
func NewWalker(client CommandRunner) *Walker {
	return &Walker{client: client}
}

// Walk recursively lists files starting from rootPath using 'ls -R -l'.
func (w *Walker) Walk(rootPath string) ([]File, error) {
	return w.WalkContext(context.Background(), rootPath)
}

// WalkContext recursively lists files starting from rootPath, respecting ctx cancellation.
func (w *Walker) WalkContext(ctx context.Context, rootPath string) ([]File, error) {
	rootPath = strings.TrimSpace(rootPath)
	if rootPath == "" {
		return nil, fmt.Errorf("source path cannot be empty")
	}
	cmdOut, err := w.client.RunCommandContext(ctx, "shell", "ls -R -l "+adb.ShellQuote(rootPath))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if cmdOut == "" {
			return nil, fmt.Errorf("failed to list files: %w", err)
		}
		// Partial output (e.g., permission denied on a subdirectory): parse what succeeded.
	}
	return parseLsR(cmdOut, rootPath)
}

func parseLsR(output string, rootPath string) ([]File, error) {
	scanner := bufio.NewScanner(strings.NewReader(output))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var files []File
	currentDir := rootPath

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		// Directory header (e.g. "/sdcard/DCIM:" or "/sdcard/My Photos:")
		if strings.HasSuffix(line, ":") && strings.HasPrefix(line, "/") {
			currentDir = strings.TrimSuffix(line, ":")
			continue
		}

		if strings.HasPrefix(line, "total ") {
			continue
		}

		if m := reLsLine.FindStringSubmatch(line); m != nil {
			perms := m[1]
			sizeStr := m[2]
			datePart := m[3]
			timePart := m[4]
			name := m[5]

			// Skip symlinks to avoid pull loops or broken targets.
			if strings.HasPrefix(perms, "l") {
				continue
			}

			isDir := strings.HasPrefix(perms, "d")
			size, err := strconv.ParseInt(sizeStr, 10, 64)
			if err != nil {
				continue
			}
			if name == "." || name == ".." {
				continue
			}
			fullPath := path.Join(currentDir, name)
			files = append(files, File{
				Path:       fullPath,
				Size:       size,
				Timestamp:  datePart + " " + timePart,
				IsDir:      isDir,
				SourceRoot: rootPath,
			})
			continue
		}

		// Fallback heuristic for ls variants with differing column layouts.
		parts := strings.Fields(line)
		if len(parts) < 6 {
			continue
		}
		if strings.HasPrefix(parts[0], "l") {
			continue
		}
		if !strings.HasPrefix(parts[0], "-") && !strings.HasPrefix(parts[0], "d") {
			continue
		}
		isDir := strings.HasPrefix(parts[0], "d")
		dateIdx := -1
		for i, p := range parts {
			if len(p) == 10 && strings.Count(p, "-") == 2 && p[0] >= '0' && p[0] <= '9' {
				dateIdx = i
				break
			}
		}
		if dateIdx <= 0 || dateIdx+2 >= len(parts) {
			continue
		}
		size, err := strconv.ParseInt(parts[dateIdx-1], 10, 64)
		if err != nil {
			continue
		}
		timeStr := parts[dateIdx] + " " + parts[dateIdx+1]
		name := strings.Join(parts[dateIdx+2:], " ")
		if name == "." || name == ".." {
			continue
		}
		fullPath := path.Join(currentDir, name)
		files = append(files, File{
			Path:       fullPath,
			Size:       size,
			Timestamp:  timeStr,
			IsDir:      isDir,
			SourceRoot: rootPath,
		})
	}

	if err := scanner.Err(); err != nil {
		return files, err
	}
	return files, nil
}
