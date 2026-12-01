package backup

import (
	"AndroidSafeLocal/internal/device"
	"AndroidSafeLocal/internal/filter"
	"AndroidSafeLocal/internal/manifest"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type fakeADB struct {
	mu           sync.Mutex
	files        map[string][]byte
	lsOutput     string
	mkdirCalls   [][]string
	pushed       map[string]string
	pullDelay    time.Duration
	remoteHashes map[string][2]string
}

func newFakeADB() *fakeADB {
	return &fakeADB{
		files:        make(map[string][]byte),
		pushed:       make(map[string]string),
		remoteHashes: make(map[string][2]string),
	}
}

func (f *fakeADB) RunCommandContext(_ context.Context, _ ...string) (string, error) {
	return f.lsOutput, nil
}

func (f *fakeADB) PullContext(ctx context.Context, remotePath, localPath string) error {
	if f.pullDelay > 0 {
		select {
		case <-time.After(f.pullDelay):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	f.mu.Lock()
	data, ok := f.files[remotePath]
	f.mu.Unlock()
	if !ok {
		return errors.New("remote file not found")
	}
	return os.WriteFile(localPath, data, 0644)
}

func (f *fakeADB) PushContext(_ context.Context, localPath, remotePath string) error {
	f.mu.Lock()
	f.pushed[remotePath] = localPath
	f.mu.Unlock()
	return nil
}

func (f *fakeADB) MkdirAllContext(_ context.Context, remoteDirs []string) error {
	f.mu.Lock()
	cp := append([]string(nil), remoteDirs...)
	f.mkdirCalls = append(f.mkdirCalls, cp)
	f.mu.Unlock()
	return nil
}

func (f *fakeADB) RemoteHashContext(_ context.Context, remotePath string) (string, string, error) {
	f.mu.Lock()
	h, ok := f.remoteHashes[remotePath]
	f.mu.Unlock()
	if !ok {
		return "", "", errors.New("no sha256sum")
	}
	return h[0], h[1], nil
}

func TestEngineIncrementalManifestPreservedAndDateFilter(t *testing.T) {
	dest := t.TempDir()
	fake := newFakeADB()
	fake.files["/sdcard/DCIM/old.jpg"] = []byte("old-bytes")
	fake.files["/sdcard/DCIM/new1.jpg"] = []byte("new-1-bytes")
	fake.files["/sdcard/DCIM/new2.jpg"] = []byte("new-2-bytes")

	// Seed an existing manifest with an earlier entry.
	m := manifest.New()
	m.Add("/sdcard/DCIM/earlier.jpg", filepath.Join("2023", "11", "earlier.jpg"), 7, "2023-11-01 10:00", "priorhash")
	if err := m.Save(dest); err != nil {
		t.Fatal(err)
	}

	eng := NewEngine(fake)
	scanned := []device.File{
		{Path: "/sdcard/DCIM/old.jpg", Size: int64(len("old-bytes")), Timestamp: "2024-01-10 08:00", SourceRoot: "/sdcard/DCIM"},
		{Path: "/sdcard/DCIM/new1.jpg", Size: int64(len("new-1-bytes")), Timestamp: "2024-06-01 12:30", SourceRoot: "/sdcard/DCIM"},
		{Path: "/sdcard/DCIM/new2.jpg", Size: int64(len("new-2-bytes")), Timestamp: "2024-06-02 14:15", SourceRoot: "/sdcard/DCIM"},
	}

	cutoff, _ := filter.ParseDateFilter("2024-05-01")
	flt := FilterOptions{DateFilter: cutoff}

	stats := eng.ComputeStats(scanned, flt, dest)
	dry := eng.DryRun(scanned, flt, dest)
	if stats.NewCount != 2 || len(dry.Items) != 2 {
		t.Fatalf("expected 2 eligible files after date filter, got stats=%+v dry=%+v", stats, dry)
	}

	sum := eng.RunBackup(context.Background(), scanned, BackupOptions{
		DestRoot: dest,
		Workers:  2,
		Filter:   flt,
	}, Hooks{})

	if sum.Succeeded != 2 || sum.Failures != 0 || sum.Cancelled {
		t.Fatalf("unexpected backup summary: %+v", sum)
	}

	reloaded, err := manifest.Load(dest)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.EntryCount() != 3 {
		t.Fatalf("expected prior manifest entry + 2 new entries = 3, got %d", reloaded.EntryCount())
	}
	if _, err := os.Stat(filepath.Join(dest, "2024", "01", "old.jpg")); !os.IsNotExist(err) {
		t.Errorf("old.jpg should have been filtered out by date filter")
	}
}

func TestEngineCollisionAcrossFolders(t *testing.T) {
	dest := t.TempDir()
	fake := newFakeADB()
	fake.files["/sdcard/DCIM/Camera/photo.jpg"] = []byte("camera-version")
	fake.files["/sdcard/WhatsApp/Media/photo.jpg"] = []byte("whatsapp-version")

	eng := NewEngine(fake)
	scanned := []device.File{
		{Path: "/sdcard/DCIM/Camera/photo.jpg", Size: int64(len("camera-version")), Timestamp: "2024-06-01 10:00", SourceRoot: "/sdcard"},
		{Path: "/sdcard/WhatsApp/Media/photo.jpg", Size: int64(len("whatsapp-version")), Timestamp: "2024-06-01 11:00", SourceRoot: "/sdcard"},
	}

	sum := eng.RunBackup(context.Background(), scanned, BackupOptions{
		DestRoot: dest,
		Workers:  1,
	}, Hooks{})

	if sum.Succeeded != 2 || sum.Failures != 0 {
		t.Fatalf("expected both distinct files to succeed without overwriting, got %+v", sum)
	}

	p1 := filepath.Join(dest, "2024", "06", "photo.jpg")
	p2 := filepath.Join(dest, "2024", "06", "photo_1.jpg")
	if _, err := os.Stat(p1); err != nil {
		t.Errorf("expected %s to exist: %v", p1, err)
	}
	if _, err := os.Stat(p2); err != nil {
		t.Errorf("expected %s to exist: %v", p2, err)
	}
}

func TestEngineCancelPreservesStateAndResumeMerges(t *testing.T) {
	dest := t.TempDir()
	fake := newFakeADB()
	fake.pullDelay = 30 * time.Millisecond
	fake.files["/sdcard/DCIM/1.jpg"] = []byte("one")
	fake.files["/sdcard/DCIM/2.jpg"] = []byte("two")
	fake.files["/sdcard/DCIM/3.jpg"] = []byte("three")

	eng := NewEngine(fake)
	scanned := []device.File{
		{Path: "/sdcard/DCIM/1.jpg", Size: 3, Timestamp: "2024-06-01 10:00"},
		{Path: "/sdcard/DCIM/2.jpg", Size: 3, Timestamp: "2024-06-01 10:01"},
		{Path: "/sdcard/DCIM/3.jpg", Size: 5, Timestamp: "2024-06-01 10:02"},
	}

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(45 * time.Millisecond)
		cancel()
	}()

	sum := eng.RunBackup(ctx, scanned, BackupOptions{
		DestRoot: dest,
		Workers:  1,
	}, Hooks{})

	if !sum.Cancelled {
		t.Fatalf("expected Cancelled=true, got %+v", sum)
	}
	if !StateExists(dest) && sum.Succeeded > 0 {
		t.Fatalf("expected backup-state.json to be preserved on cancellation")
	}

	// Resume remaining files
	resSum := eng.RunBackup(context.Background(), scanned, BackupOptions{
		DestRoot: dest,
		Workers:  1,
		Resume:   true,
	}, Hooks{})
	if resSum.Failures != 0 || resSum.Cancelled {
		t.Fatalf("expected clean resume completion, got %+v", resSum)
	}
	if StateExists(dest) {
		t.Errorf("expected backup-state.json to be cleared after clean completion")
	}
}

func TestEngineRestorePrecreatesDirs(t *testing.T) {
	dest := t.TempDir()
	localFile := filepath.Join(dest, "2024", "06", "pic.jpg")
	_ = os.MkdirAll(filepath.Dir(localFile), 0755)
	_ = os.WriteFile(localFile, []byte("abc"), 0644)

	m := manifest.New()
	m.Add("/sdcard/DCIM/Vacation/pic.jpg", filepath.Join("2024", "06", "pic.jpg"), 3, "2024-06-01 10:00", "h")
	_ = m.Save(dest)

	fake := newFakeADB()
	eng := NewEngine(fake)
	sum := eng.RunRestore(context.Background(), RestoreOptions{
		DestRoot: dest,
		Workers:  2,
	}, Hooks{})

	if !sum.UsedManifest || sum.Succeeded != 1 || sum.Failures != 0 {
		t.Fatalf("unexpected restore summary: %+v", sum)
	}
	if len(fake.mkdirCalls) != 1 || len(fake.mkdirCalls[0]) != 1 || fake.mkdirCalls[0][0] != "/sdcard/DCIM/Vacation" {
		t.Errorf("expected remote parent directory pre-creation, got %+v", fake.mkdirCalls)
	}
	if fake.pushed["/sdcard/DCIM/Vacation/pic.jpg"] != localFile {
		t.Errorf("expected file pushed to original path, got %+v", fake.pushed)
	}
}
