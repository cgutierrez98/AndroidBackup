//go:build windows

package platform

import (
	"os"
	"os/exec"
	"path/filepath"
)

// OpenPath opens a directory in File Explorer or a file with its default handler
// without invoking cmd.exe shell parsing.
func OpenPath(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(abs)
	if err == nil && info.IsDir() {
		return exec.Command("explorer", abs).Start()
	}
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", abs)
	HideWindow(cmd)
	return cmd.Start()
}
