package manifest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

const manifestFileName = "manifest.json"

// Entry represents a single backed-up file's metadata.
type Entry struct {
	OriginalPath string `json:"original_path"` // Path on the Android device
	LocalPath    string `json:"local_path"`    // Relative path in backup folder
	Size         int64  `json:"size"`
	Timestamp    string `json:"timestamp"`
	Hash         string `json:"hash,omitempty"` // xxHash of local file for integrity verification
}

// Manifest holds all backup entries in a thread-safe collection.
type Manifest struct {
	Entries    []Entry `json:"entries"`
	byOriginal map[string]int
	mu         sync.Mutex
}

// New creates a new empty manifest.
func New() *Manifest {
	return &Manifest{
		Entries:    []Entry{},
		byOriginal: make(map[string]int),
	}
}

func (m *Manifest) ensureIndexLocked() {
	if m.byOriginal != nil {
		return
	}
	m.byOriginal = make(map[string]int, len(m.Entries))
	for i, e := range m.Entries {
		if e.OriginalPath != "" {
			m.byOriginal[e.OriginalPath] = i
		}
	}
}

// Upsert inserts a new entry or updates the existing entry matching OriginalPath.
func (m *Manifest) Upsert(entry Entry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureIndexLocked()

	if idx, ok := m.byOriginal[entry.OriginalPath]; ok {
		m.Entries[idx] = entry
		return
	}
	if entry.OriginalPath != "" {
		m.byOriginal[entry.OriginalPath] = len(m.Entries)
	}
	m.Entries = append(m.Entries, entry)
}

// Add appends or updates an entry in the manifest (thread-safe).
func (m *Manifest) Add(original, local string, size int64, timestamp, hash string) {
	m.Upsert(Entry{
		OriginalPath: original,
		LocalPath:    local,
		Size:         size,
		Timestamp:    timestamp,
		Hash:         hash,
	})
}

// EntryCount returns the number of entries in the manifest.
func (m *Manifest) EntryCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.Entries)
}

// SnapshotEntries returns a copy of all entries safe for concurrent iteration.
func (m *Manifest) SnapshotEntries() []Entry {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := make([]Entry, len(m.Entries))
	copy(cp, m.Entries)
	return cp
}

// HashSet returns the set of all non-empty hashes in the manifest.
func (m *Manifest) HashSet() map[string]bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	set := make(map[string]bool, len(m.Entries))
	for _, e := range m.Entries {
		if e.Hash != "" {
			set[e.Hash] = true
		}
	}
	return set
}

// Save writes the manifest atomically via a temporary file and rename.
func (m *Manifest) Save(backupRoot string) error {
	m.mu.Lock()
	data, err := json.MarshalIndent(m, "", "  ")
	m.mu.Unlock()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(backupRoot, 0755); err != nil {
		return err
	}
	target := filepath.Join(backupRoot, manifestFileName)
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}

// Load reads a manifest from a backup folder.
func Load(backupRoot string) (*Manifest, error) {
	p := filepath.Join(backupRoot, manifestFileName)
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	if m.Entries == nil {
		m.Entries = []Entry{}
	}
	m.ensureIndexLocked()
	return &m, nil
}
