package filter

import "testing"

func TestParseExcludePatterns(t *testing.T) {
	cases := []struct {
		raw  string
		want []string
	}{
		{"", nil},
		{", ,  ", nil},
		{".tmp, .jpg", []string{".tmp", ".jpg"}},
		{"  .TMP , /sdcard/ ", []string{".tmp", "/sdcard/"}},
	}
	for _, c := range cases {
		got := ParseExcludePatterns(c.raw)
		if len(got) != len(c.want) {
			t.Errorf("ParseExcludePatterns(%q) len=%d, want %d (got %v)", c.raw, len(got), len(c.want), got)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("ParseExcludePatterns(%q)[%d] = %q, want %q", c.raw, i, got[i], c.want[i])
			}
		}
	}
}

func TestIsExcluded(t *testing.T) {
	patterns := []string{".thumbnails", "/android/data/", "*.tmp", "thumb*"}
	tests := []struct {
		path string
		want bool
	}{
		{"/sdcard/DCIM/.thumbnails/photo.jpg", true},
		{"/sdcard/Android/data/com.app/cache/file.jpg", true},
		{"/sdcard/Download/session.tmp", true},
		{"/sdcard/DCIM/thumbnail_001.jpg", true},
		{"/sdcard/DCIM/photo.jpg", false},
		{"/sdcard/.tmp/photo.jpg", false}, // *.tmp is glob on basename, not directory
	}
	for _, tc := range tests {
		if got := IsExcluded(tc.path, patterns); got != tc.want {
			t.Errorf("IsExcluded(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}

	if !IsExcluded("/sdcard/.tmp/photo.jpg", []string{".tmp"}) {
		t.Errorf("expected substring .tmp to match /sdcard/.tmp/photo.jpg")
	}
}

func TestShouldBackupFile(t *testing.T) {
	if !ShouldBackupFile("/sdcard/DCIM/photo.jpg", false) {
		t.Error("expected .jpg to be backed up")
	}
	if ShouldBackupFile("/sdcard/note.txt", false) {
		t.Error("expected .txt NOT backed up without includeDocs")
	}
	if !ShouldBackupFile("/sdcard/note.txt", true) {
		t.Error("expected .txt backed up WITH includeDocs")
	}
	if ShouldBackupFile("/sdcard/unknown.xyz", true) {
		t.Error("expected unknown extension not backed up")
	}
}

func TestIsAfterDate(t *testing.T) {
	flt, err := ParseDateFilter("2024-05-20")
	if err != nil {
		t.Fatalf("ParseDateFilter failed: %v", err)
	}

	cases := []struct {
		ts   string
		want bool
	}{
		{"2024-05-19 23:59", false}, // walker format before cutoff
		{"2024-05-20 00:00", true},  // exact cutoff day
		{"2024-05-20 15:30", true},  // walker format on cutoff day
		{"2024-06-01 09:00", true},  // after cutoff
		{"2024-05-18", false},       // date-only before
		{"invalid-ts", true},        // unparseable preserved
		{"", true},                  // empty preserved
	}
	for _, tc := range cases {
		if got := IsAfterDate(tc.ts, flt); got != tc.want {
			t.Errorf("IsAfterDate(%q, 2024-05-20) = %v, want %v", tc.ts, got, tc.want)
		}
	}

	if _, err := ParseDateFilter("20-05-2024"); err == nil {
		t.Error("expected error for invalid date format")
	}
}

func TestNormalizeAndExpandPresets(t *testing.T) {
	ids := NormalizePresetIDs([]string{"WhatsApp Status", "temp_files", "WhatsApp Status", "unknown"})
	if len(ids) != 2 || ids[0] != "whatsapp_status" || ids[1] != "temp_files" {
		t.Fatalf("unexpected normalized IDs: %v", ids)
	}
	patterns := ExpandPresets(ids)
	if len(patterns) != 3 { // .statuses, .tmp, .temp
		t.Fatalf("expected 3 patterns, got %v", patterns)
	}
}

func TestSplitSources(t *testing.T) {
	got := SplitSources(" /sdcard/DCIM , /sdcard/Pictures\n/sdcard/DCIM ; /sdcard/Download ")
	want := []string{"/sdcard/DCIM", "/sdcard/Pictures", "/sdcard/Download"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("SplitSources[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
