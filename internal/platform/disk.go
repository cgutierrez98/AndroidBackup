package platform

import (
	"errors"
	"os"
	"path/filepath"
)

// DiskFreeGB returns the free disk space in gigabytes (decimal, 1e9 bytes) for
// the volume containing path. If path does not yet exist, it walks upward until
// an existing directory is found.
func DiskFreeGB(path string) (float64, error) {
	if path == "" {
		return 0, errors.New("empty path")
	}
	cur := filepath.Clean(path)
	for {
		info, err := os.Stat(cur)
		if err == nil {
			if info.IsDir() {
				return diskFreeGBOS(cur)
			}
			return diskFreeGBOS(filepath.Dir(cur))
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return 0, err
		}
		cur = parent
	}
}
