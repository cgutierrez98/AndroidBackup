package device

import (
	"context"
	"strings"
	"testing"
)

type mockRunner struct {
	lastArgs []string
	output   string
	err      error
}

func (m *mockRunner) RunCommandContext(_ context.Context, args ...string) (string, error) {
	m.lastArgs = args
	return m.output, m.err
}

func TestParseLsR(t *testing.T) {
	output := `/sdcard/Photos:
total 16
drwxrwx--x 3 root sdcard_rw 4096 2024-01-01 10:00 .
drwxrwx--x 3 root sdcard_rw 4096 2024-01-01 10:00 ..
drwxrwx--x 2 root sdcard_rw 4096 2024-01-01 10:05 Vacation
-rw-rw---- 1 root sdcard_rw 1234 2024-05-20 15:30 image1.jpg

/sdcard/Photos/Vacation:
total 8
-rw-rw---- 1 root sdcard_rw 5678 2024-06-01 09:00 beach.png
-rw-rw---- 1 root sdcard_rw 9999 2024-06-01 09:05 sunset with spaces.jpg
`

	files, err := parseLsR(output, "/sdcard/Photos")
	if err != nil {
		t.Fatalf("parseLsR failed: %v", err)
	}

	expected := []File{
		{Path: "/sdcard/Photos/Vacation", Size: 4096, Timestamp: "2024-01-01 10:05", IsDir: true, SourceRoot: "/sdcard/Photos"},
		{Path: "/sdcard/Photos/image1.jpg", Size: 1234, Timestamp: "2024-05-20 15:30", IsDir: false, SourceRoot: "/sdcard/Photos"},
		{Path: "/sdcard/Photos/Vacation/beach.png", Size: 5678, Timestamp: "2024-06-01 09:00", IsDir: false, SourceRoot: "/sdcard/Photos"},
		{Path: "/sdcard/Photos/Vacation/sunset with spaces.jpg", Size: 9999, Timestamp: "2024-06-01 09:05", IsDir: false, SourceRoot: "/sdcard/Photos"},
	}

	if len(files) != len(expected) {
		t.Fatalf("Expected %d files, got %d: %+v", len(expected), len(files), files)
	}

	for i, f := range files {
		if f != expected[i] {
			t.Errorf("Mismatch at index %d:\nGot:  %+v\nWant: %+v", i, f, expected[i])
		}
	}
}

func TestParseLsR_EdgeCases(t *testing.T) {
	output := `/sdcard/My Photos:
total 12
-rw-r--r-- 1  2048 1999-07-01 12:00 legacy.jpg
-rw-r--r-- 1 root sdcard_rw notanumber 2024-07-01 12:01 badsize.jpg
lrwxrwxrwx 1 root sdcard_rw 14 2024-07-01 12:02 link.jpg -> /sdcard/real.jpg
-rw-r--r-- 1 root sdcard_rw 1024 2024-07-01 12:03 name with spaces.png
`

	files, err := parseLsR(output, "/sdcard/My Photos")
	if err != nil {
		t.Fatalf("parseLsR failed: %v", err)
	}

	if len(files) != 2 {
		t.Fatalf("expected 2 parsed files (skip bad size and symlink), got %d: %+v", len(files), files)
	}

	if files[0].Path != "/sdcard/My Photos/legacy.jpg" || files[0].Size != 2048 {
		t.Errorf("unexpected first file: %+v", files[0])
	}
	if files[1].Path != "/sdcard/My Photos/name with spaces.png" || files[1].Size != 1024 {
		t.Errorf("unexpected second file: %+v", files[1])
	}
}

func TestWalkerQuotesRootPath(t *testing.T) {
	mr := &mockRunner{
		output: "/sdcard/My Photos:\n-rw-r--r-- 1 root root 100 2024-01-02 10:00 a.jpg\n",
	}
	w := NewWalker(mr)
	files, err := w.WalkContext(context.Background(), "/sdcard/My Photos")
	if err != nil {
		t.Fatalf("WalkContext failed: %v", err)
	}
	if len(files) != 1 || files[0].SourceRoot != "/sdcard/My Photos" {
		t.Fatalf("unexpected files: %+v", files)
	}
	joined := strings.Join(mr.lastArgs, " ")
	if !strings.Contains(joined, "'/sdcard/My Photos'") {
		t.Errorf("expected quoted root path in adb command, got %q", joined)
	}
}
