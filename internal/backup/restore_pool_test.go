package backup

import (
	"context"
	"errors"
	"sync"
	"testing"
)

type mockPusher struct {
	mu       sync.Mutex
	attempts map[string]int
	failOnce map[string]bool
	failAll  map[string]bool
}

func (m *mockPusher) PushContext(_ context.Context, localPath, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.attempts[localPath]++
	if m.failAll[localPath] {
		return errors.New("push error")
	}
	if m.failOnce[localPath] && m.attempts[localPath] == 1 {
		return errors.New("transient error")
	}
	return nil
}

func TestRestorePool(t *testing.T) {
	mp := &mockPusher{
		attempts: make(map[string]int),
		failOnce: map[string]bool{"b.jpg": true},
		failAll:  map[string]bool{"c.jpg": true},
	}

	rp := NewRestorePool(context.Background(), 3, mp)
	rp.Start()
	go func() {
		rp.AddJob(RestoreJob{LocalPath: "a.jpg", OriginalPath: "/sdcard/a.jpg"})
		rp.AddJob(RestoreJob{LocalPath: "b.jpg", OriginalPath: "/sdcard/b.jpg"})
		rp.AddJob(RestoreJob{LocalPath: "c.jpg", OriginalPath: "/sdcard/c.jpg"})
		rp.Close()
	}()

	okCount, failCount := 0, 0
	for res := range rp.Results() {
		if res.Error != nil {
			failCount++
		} else {
			okCount++
		}
	}

	if okCount != 2 || failCount != 1 {
		t.Fatalf("expected 2 ok and 1 fail, got %d ok, %d fail", okCount, failCount)
	}
	if mp.attempts["b.jpg"] != 2 {
		t.Errorf("expected transient retry on b.jpg, got %d attempts", mp.attempts["b.jpg"])
	}
}
