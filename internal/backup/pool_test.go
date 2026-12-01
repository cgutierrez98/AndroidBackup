package backup

import (
	"AndroidSafeLocal/internal/dedup"
	"AndroidSafeLocal/internal/device"
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type MockProcessor struct {
	ProcessedCount int32
	Failures       map[string]bool
	Delay          time.Duration
	mu             sync.Mutex
}

func (m *MockProcessor) Process(ctx context.Context, job Job) (ProcessOutput, error) {
	d := m.Delay
	if d == 0 {
		d = 5 * time.Millisecond
	}
	select {
	case <-time.After(d):
	case <-ctx.Done():
		return ProcessOutput{}, ctx.Err()
	}

	m.mu.Lock()
	shouldFail := m.Failures[job.SourcePath]
	m.mu.Unlock()
	if shouldFail {
		return ProcessOutput{}, errors.New("simulated failure")
	}

	atomic.AddInt32(&m.ProcessedCount, 1)
	return ProcessOutput{Hash: "deadbeef"}, nil
}

func TestPool(t *testing.T) {
	mock := &MockProcessor{
		Failures: map[string]bool{
			"/data/fail1": true,
			"/data/fail2": true,
			"/data/fail3": true,
		},
	}

	pool := NewPool(context.Background(), 5, mock, nil)
	pool.Start()

	go func() {
		for i := 0; i < 20; i++ {
			name := "/data/file"
			switch i {
			case 0:
				name = "/data/fail1"
			case 1:
				name = "/data/fail2"
			case 2:
				name = "/data/fail3"
			}
			pool.AddJob(Job{SourcePath: name, DestPath: "/tmp/backup"})
		}
		pool.Close()
	}()

	successCount, failCount := 0, 0
	for res := range pool.Results() {
		if res.Error != nil {
			failCount++
		} else {
			successCount++
		}
	}

	if failCount != 3 {
		t.Errorf("Expected 3 failures, got %d", failCount)
	}
	if successCount != 17 {
		t.Errorf("Expected 17 successes, got %d", successCount)
	}
	if atomic.LoadInt32(&mock.ProcessedCount) != 17 {
		t.Errorf("Mock processed count mismatch: %d", mock.ProcessedCount)
	}
	if pool.Cancelled() {
		t.Errorf("Expected Cancelled() to be false")
	}
}

func TestPoolDedupSkipAndCancel(t *testing.T) {
	reg := dedup.NewRegistry()
	reg.Add(device.File{Path: "/sdcard/already.jpg", Size: 42})

	mock := &MockProcessor{Delay: 40 * time.Millisecond}
	pool := NewPool(context.Background(), 2, mock, reg)
	pool.Start()

	pool.AddJob(Job{SourcePath: "/sdcard/already.jpg", DestPath: "/tmp/a.jpg", Size: 42})
	res := <-pool.Results()
	if !res.Skipped || res.Error != nil {
		t.Fatalf("expected skipped result, got %+v", res)
	}

	pool.Cancel()
	if !pool.Cancelled() {
		t.Fatal("expected Cancelled() to be true")
	}
	// Adding after Cancel must not block
	pool.AddJob(Job{SourcePath: "/sdcard/new.jpg", DestPath: "/tmp/b.jpg", Size: 10})
	pool.Close()
}
