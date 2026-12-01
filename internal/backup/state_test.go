package backup

import "testing"

func TestBackupStateLifecycle(t *testing.T) {
	tmp := t.TempDir()
	if StateExists(tmp) {
		t.Fatal("expected StateExists to be false initially")
	}

	s := NewBackupState()
	s.CompletedPaths["/sdcard/DCIM/a.jpg"] = true
	if err := s.Save(tmp); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	if !StateExists(tmp) {
		t.Fatal("expected StateExists to be true after Save")
	}

	loaded, err := LoadState(tmp)
	if err != nil {
		t.Fatalf("LoadState failed: %v", err)
	}
	if !loaded.CompletedPaths["/sdcard/DCIM/a.jpg"] {
		t.Errorf("expected path in loaded state: %+v", loaded.CompletedPaths)
	}

	cloned := loaded.Clone()
	cloned.Merge(map[string]bool{"/sdcard/DCIM/b.jpg": true})
	if len(cloned.CompletedPaths) != 2 || len(loaded.CompletedPaths) != 1 {
		t.Errorf("Clone/Merge mutated original or missed entry: cloned=%v loaded=%v", cloned.CompletedPaths, loaded.CompletedPaths)
	}

	if err := ClearState(tmp); err != nil {
		t.Fatalf("ClearState failed: %v", err)
	}
	if StateExists(tmp) {
		t.Fatal("expected StateExists to be false after ClearState")
	}
	// ClearState on non-existent file is a no-op.
	if err := ClearState(tmp); err != nil {
		t.Errorf("ClearState on missing file returned error: %v", err)
	}
}
