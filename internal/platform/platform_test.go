package platform

import (
	"path/filepath"
	"testing"
)

func TestDiskFreeGB(t *testing.T) {
	if _, err := DiskFreeGB(""); err == nil {
		t.Fatal("expected error for empty path")
	}

	tmp := t.TempDir()
	free, err := DiskFreeGB(tmp)
	if err != nil {
		t.Fatalf("DiskFreeGB(%q) failed: %v", tmp, err)
	}
	if free <= 0 {
		t.Errorf("expected positive free GB, got %f", free)
	}

	nested := filepath.Join(tmp, "nonexistent", "sub", "dir")
	freeNested, err := DiskFreeGB(nested)
	if err != nil {
		t.Fatalf("DiskFreeGB(%q) failed: %v", nested, err)
	}
	if freeNested <= 0 {
		t.Errorf("expected positive free GB for nested path, got %f", freeNested)
	}
}
