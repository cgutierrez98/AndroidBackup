//go:build !windows && !darwin

package platform

import "os/exec"

// OpenPath opens a file or directory using xdg-open.
func OpenPath(path string) error {
	return exec.Command("xdg-open", path).Start()
}
