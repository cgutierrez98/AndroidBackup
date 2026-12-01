package sorter

import (
	"AndroidSafeLocal/internal/device"
	"os"
	"path/filepath"
	"testing"
)

func TestGetDestination(t *testing.T) {
	s := NewSorter()

	tests := []struct {
		name     string
		file     device.File
		expected string
	}{
		{
			name: "Filename Compact",
			file: device.File{
				Path: "/sdcard/DCIM/IMG_20231225_120000.jpg",
			},
			expected: filepath.Join("2023", "12", "IMG_20231225_120000.jpg"),
		},
		{
			name: "Filename Separated",
			file: device.File{
				Path: "/sdcard/Documents/Report-2024-01-15.pdf",
			},
			expected: filepath.Join("2024", "01", "Report-2024-01-15.pdf"),
		},
		{
			name: "Filename Separated Underscore",
			file: device.File{
				Path: "/sdcard/Documents/Report_2024_02_15.pdf",
			},
			expected: filepath.Join("2024", "02", "Report_2024_02_15.pdf"),
		},
		{
			name: "Fallback Timestamp",
			file: device.File{
				Path:      "/sdcard/Other/random_file.txt",
				Timestamp: "2022-11-20 09:30",
			},
			expected: filepath.Join("2022", "11", "random_file.txt"),
		},
		{
			name: "Fallback Unknown",
			file: device.File{
				Path:      "/sdcard/Other/mystery.bin",
				Timestamp: "invalid-date",
			},
			expected: filepath.Join("Unknown_Date", "Misc", "mystery.bin"),
		},
		{
			name: "Sanitizes Illegal Characters",
			file: device.File{
				Path:      `/sdcard/DCIM/photo:1?.jpg`,
				Timestamp: "2024-01-02 10:00",
			},
			expected: filepath.Join("2024", "01", "photo_1_.jpg"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := s.GetDestination(tt.file)
			if got != tt.expected {
				t.Errorf("GetDestination() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestGetDocumentDestination(t *testing.T) {
	s := NewSorter()
	f := device.File{Path: "/sdcard/Download/Work/report:q1.pdf"}
	got := s.GetDocumentDestination(f, "/sdcard/Download")
	want := filepath.Join("Documents", "Work", "report_q1.pdf")
	if got != want {
		t.Errorf("GetDocumentDestination() = %q, want %q", got, want)
	}
}

func TestResolveUniquePath(t *testing.T) {
	tmp := t.TempDir()
	base := filepath.Join(tmp, "photo.jpg")
	if err := os.WriteFile(base, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	taken := map[string]bool{
		filepath.Join(tmp, "photo_1.jpg"): true,
	}
	got := ResolveUniquePath(base, func(p string) bool { return taken[p] })
	want := filepath.Join(tmp, "photo_2.jpg")
	if got != want {
		t.Errorf("ResolveUniquePath = %q, want %q", got, want)
	}
}

func TestGetDestinationWithEXIFFallback(t *testing.T) {
	s := NewSorter()
	tmp := t.TempDir()
	p := filepath.Join(tmp, "not_exif.jpg")
	_ = os.WriteFile(p, []byte("plain text"), 0644)
	got := s.GetDestinationWithEXIF(device.File{
		Path:      "/sdcard/DCIM/not_exif.jpg",
		Timestamp: "2024-08-05 11:00",
	}, p)
	want := filepath.Join("2024", "08", "not_exif.jpg")
	if got != want {
		t.Errorf("GetDestinationWithEXIF fallback = %q, want %q", got, want)
	}
}
