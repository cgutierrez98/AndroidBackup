package dedup

import (
	"AndroidSafeLocal/internal/device"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sync"
)

// Registry tracks files that have already been backed up.
type Registry struct {
	files  map[string]bool
	hashes map[string]bool
	mu     sync.RWMutex
}

// NewRegistry creates a new deduplication registry.
func NewRegistry() *Registry {
	return &Registry{
		files:  make(map[string]bool),
		hashes: make(map[string]bool),
	}
}

// Load scans the local backup directory and populates the filename+size registry,
// skipping generated thumbnails and backup metadata files.
func (r *Registry) Load(rootPath string) error {
	if _, err := os.Stat(rootPath); os.IsNotExist(err) {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	return filepath.Walk(rootPath, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			if info.Name() == "thumbnails" {
				return filepath.SkipDir
			}
			return nil
		}
		switch info.Name() {
		case "manifest.json", "manifest.json.tmp", "backup-state.json", "backup-state.json.tmp", "index.html":
			return nil
		}
		key := makeKey(info.Name(), info.Size())
		r.files[key] = true
		return nil
	})
}

// Exists checks if a file is already in the registry by POSIX basename and size.
func (r *Registry) Exists(file device.File) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	name := path.Base(filepath.ToSlash(file.Path))
	key := makeKey(name, file.Size)
	return r.files[key]
}

// Add records a file in the registry after a successful transfer.
func (r *Registry) Add(file device.File) {
	r.mu.Lock()
	defer r.mu.Unlock()

	name := path.Base(filepath.ToSlash(file.Path))
	key := makeKey(name, file.Size)
	r.files[key] = true
}

func makeKey(name string, size int64) string {
	return fmt.Sprintf("%s|%d", name, size)
}

// AddByHash records a verified xxHash so future runs or concurrent jobs detect content duplicates.
func (r *Registry) AddByHash(hash string) {
	if hash == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hashes[hash] = true
}

// LoadHashes seeds the registry with previously stored hashes.
func (r *Registry) LoadHashes(hs map[string]bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for h := range hs {
		if h != "" {
			r.hashes[h] = true
		}
	}
}

// ExistsByHash returns true if the content hash is already known.
func (r *Registry) ExistsByHash(hash string) bool {
	if hash == "" {
		return false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.hashes[hash]
}

// CheckAndAddHash atomically checks whether hash exists and inserts it if absent.
// Returns true if the hash was ALREADY present (duplicate).
func (r *Registry) CheckAndAddHash(hash string) bool {
	if hash == "" {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.hashes[hash] {
		return true
	}
	r.hashes[hash] = true
	return false
}
