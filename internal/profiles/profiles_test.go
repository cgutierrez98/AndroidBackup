package profiles

import (
	"testing"
)

type memPrefs struct {
	s map[string]string
	i map[string]int
	b map[string]bool
}

func newMemPrefs() *memPrefs {
	return &memPrefs{
		s: make(map[string]string),
		i: make(map[string]int),
		b: make(map[string]bool),
	}
}

func (m *memPrefs) StringWithFallback(k, fb string) string {
	if v, ok := m.s[k]; ok {
		return v
	}
	return fb
}
func (m *memPrefs) SetString(k, v string) { m.s[k] = v }
func (m *memPrefs) IntWithFallback(k string, fb int) int {
	if v, ok := m.i[k]; ok {
		return v
	}
	return fb
}
func (m *memPrefs) SetInt(k string, v int) { m.i[k] = v }
func (m *memPrefs) BoolWithFallback(k string, fb bool) bool {
	if v, ok := m.b[k]; ok {
		return v
	}
	return fb
}
func (m *memPrefs) SetBool(k string, v bool) { m.b[k] = v }
func (m *memPrefs) RemoveValue(k string)    { delete(m.s, k); delete(m.i, k); delete(m.b, k) }

func TestLegacyMigrationAndCRUD(t *testing.T) {
	prefs := newMemPrefs()
	prefs.SetString("profile.names", "Photos")
	prefs.SetString("profile.Photos.src", "/sdcard/DCIM")
	prefs.SetString("profile.Photos.dst", `D:\Backups`)
	prefs.SetInt("profile.Photos.workers", 7)
	prefs.SetBool("profile.Photos.docs", true)
	prefs.SetString("profile.Photos.excl", "WhatsApp Status|Trash")

	store := NewStore(prefs)
	p, ok := store.Get("Photos")
	if !ok {
		t.Fatal("expected migrated Photos profile")
	}
	if p.Workers != 7 || !p.Docs || len(p.ExclPresets) != 2 || p.ExclPresets[0] != "whatsapp_status" {
		t.Fatalf("unexpected migrated profile: %+v", p)
	}

	// Profile name containing '|' should work cleanly now
	if err := store.Save(Profile{
		Name:        "Work | Docs",
		Src:         "/sdcard/Download",
		Dst:         `D:\Work`,
		Workers:     4,
		VerifyFiles: true,
		DateFilter:  "2024-01-01",
		ExclPresets: []string{"temp_files"},
	}); err != nil {
		t.Fatal(err)
	}

	data, err := store.ExportJSON()
	if err != nil {
		t.Fatal(err)
	}

	store2 := NewStore(newMemPrefs())
	imported, err := store2.ImportJSON(data)
	if err != nil || imported != 2 {
		t.Fatalf("expected 2 imported profiles, got %d (err=%v)", imported, err)
	}

	if err := store2.Delete("Photos"); err != nil {
		t.Fatal(err)
	}
	if len(store2.Names()) != 1 || store2.Names()[0] != "Work | Docs" {
		t.Errorf("unexpected remaining profiles: %v", store2.Names())
	}
}

func TestImportLegacyJSON(t *testing.T) {
	legacy := `[{"name":"Old","src":"/sdcard/DCIM","dst":"C:\\B","workers":3,"docs":false,"excl_presets":"Screenshots|Thumbnails (.thumbnails)","excl_custom":"*.tmp"}]`
	store := NewStore(newMemPrefs())
	n, err := store.ImportJSON([]byte(legacy))
	if err != nil || n != 1 {
		t.Fatalf("legacy import failed: n=%d err=%v", n, err)
	}
	p, ok := store.Get("Old")
	if !ok || len(p.ExclPresets) != 2 || p.ExclPresets[0] != "screenshots" || p.ExclPresets[1] != "thumbnails" {
		t.Fatalf("unexpected legacy imported profile: %+v", p)
	}
}
