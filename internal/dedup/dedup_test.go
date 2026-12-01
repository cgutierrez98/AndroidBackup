package dedup

import (
	"AndroidSafeLocal/internal/device"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestRegistryLoadAndSkips(t *testing.T) {
	tmp := t.TempDir()
	_ = os.MkdirAll(filepath.Join(tmp, "2024", "01"), 0755)
	_ = os.MkdirAll(filepath.Join(tmp, "thumbnails"), 0755)
	_ = os.WriteFile(filepath.Join(tmp, "2024", "01", "photo.jpg"), []byte("12345"), 0644)
	_ = os.WriteFile(filepath.Join(tmp, "thumbnails", "thumb_photo.jpg"), []byte("123"), 0644)
	_ = os.WriteFile(filepath.Join(tmp, "manifest.json"), []byte("{}"), 0644)

	reg := NewRegistry()
	if err := reg.Load(tmp); err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	if !reg.Exists(device.File{Path: "/sdcard/DCIM/photo.jpg", Size: 5}) {
		t.Error("expected photo.jpg|5 to exist in registry")
	}
	if reg.Exists(device.File{Path: "/sdcard/DCIM/photo.jpg", Size: 99}) {
		t.Error("did not expect mismatched size to exist")
	}
	if reg.Exists(device.File{Path: "/sdcard/DCIM/thumb_photo.jpg", Size: 3}) {
		t.Error("expected thumbnails folder to be skipped")
	}
	if reg.Exists(device.File{Path: "/sdcard/manifest.json", Size: 2}) {
		t.Error("expected manifest.json to be skipped")
	}
}

func TestRegistryLoadNonExistentDir(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Load(filepath.Join(t.TempDir(), "does-not-exist")); err != nil {
		t.Errorf("expected nil error for non-existent backup root, got %v", err)
	}
}

func TestRegistryConcurrencyAndHashes(t *testing.T) {
	reg := NewRegistry()
	reg.LoadHashes(map[string]bool{"abc": true, "": true})
	if !reg.ExistsByHash("abc") {
		t.Error("expected hash abc to exist")
	}
	if reg.ExistsByHash("") {
		t.Error("expected empty hash never to exist")
	}
	if !reg.CheckAndAddHash("abc") {
		t.Error("expected duplicate CheckAndAddHash to return true")
	}
	if reg.CheckAndAddHash("def") {
		t.Error("expected new hash CheckAndAddHash to return false")
	}
	if !reg.ExistsByHash("def") {
		t.Error("expected hash def to be added")
	}

	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			f := device.File{Path: fmt.Sprintf("/sdcard/f%d.jpg", id), Size: int64(id)}
			reg.Add(f)
			_ = reg.Exists(f)
			reg.AddByHash(fmt.Sprintf("h%d", id))
			_ = reg.ExistsByHash(fmt.Sprintf("h%d", id))
		}(i)
	}
	wg.Wait()
}
