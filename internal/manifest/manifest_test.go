package manifest

import (
	"os"
	"path/filepath"
	"testing"
)

func TestManifestUpsertAndIncrementalPreservation(t *testing.T) {
	tmp := t.TempDir()

	m1 := New()
	m1.Add("/sdcard/DCIM/a.jpg", filepath.Join("2024", "01", "a.jpg"), 100, "2024-01-01 10:00", "h1")
	m1.Add("/sdcard/DCIM/b.jpg", filepath.Join("2024", "01", "b.jpg"), 200, "2024-01-02 10:00", "h2")
	if err := m1.Save(tmp); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	// Simulate incremental run: Load existing, update a.jpg, add c.jpg, save.
	m2, err := Load(tmp)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	m2.Add("/sdcard/DCIM/a.jpg", filepath.Join("2024", "01", "a.jpg"), 105, "2024-01-01 10:00", "h1b")
	m2.Add("/sdcard/DCIM/c.jpg", filepath.Join("2024", "02", "c.jpg"), 300, "2024-02-01 10:00", "h3")
	if err := m2.Save(tmp); err != nil {
		t.Fatalf("Save after incremental failed: %v", err)
	}

	reloaded, err := Load(tmp)
	if err != nil {
		t.Fatalf("Reload failed: %v", err)
	}
	if reloaded.EntryCount() != 3 {
		t.Fatalf("expected 3 entries preserved, got %d", reloaded.EntryCount())
	}
	if reloaded.Entries[0].Hash != "h1b" || reloaded.Entries[0].Size != 105 {
		t.Errorf("expected updated entry at index 0, got %+v", reloaded.Entries[0])
	}

	hs := reloaded.HashSet()
	if !hs["h1b"] || !hs["h2"] || !hs["h3"] || hs["h1"] {
		t.Errorf("unexpected HashSet: %+v", hs)
	}

	// Ensure tmp file was cleaned up by atomic rename.
	if _, err := os.Stat(filepath.Join(tmp, "manifest.json.tmp")); !os.IsNotExist(err) {
		t.Errorf("expected temp manifest file to be renamed away")
	}
}
