//go:build darwin

package platform

import "os/exec"

// OpenPath opens a file or directory using the macOS default handler.
func OpenPath(path string) error {
	return exec.Command("open", path).Start()
}
