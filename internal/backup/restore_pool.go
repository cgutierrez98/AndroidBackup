package backup

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// DefaultRestoreWorkers is the balanced number of parallel push workers over USB ADB.
	DefaultRestoreWorkers = 4
	maxRestoreWorkers     = 8
	restoreJobBuffer      = 256
	restoreResultBuffer   = 256
	restoreMaxAttempts    = 2
)

// Pusher abstracts pushing a local file to an Android device.
type Pusher interface {
	PushContext(ctx context.Context, localPath, remotePath string) error
}

// RestoreJob represents a file restore task.
type RestoreJob struct {
	LocalPath    string
	OriginalPath string
	Index        int
	Total        int
}

// RestoreResult represents the outcome of a restore job.
type RestoreResult struct {
	Job   RestoreJob
	Error error
}

// RestorePool manages parallel restore workers with context cancellation.
type RestorePool struct {
	workerCount int
	jobs        chan RestoreJob
	results     chan RestoreResult
	wg          sync.WaitGroup
	pusher      Pusher
	parentCtx   context.Context
	ctx         context.Context
	cancel      context.CancelFunc
	cancelled   atomic.Bool
}

// NewRestorePool creates a new context-aware restore worker pool.
func NewRestorePool(ctx context.Context, workerCount int, pusher Pusher) *RestorePool {
	if workerCount < 1 {
		workerCount = DefaultRestoreWorkers
	}
	if workerCount > maxRestoreWorkers {
		workerCount = maxRestoreWorkers
	}
	if ctx == nil {
		ctx = context.Background()
	}
	rCtx, cancel := context.WithCancel(ctx)
	return &RestorePool{
		workerCount: workerCount,
		jobs:        make(chan RestoreJob, restoreJobBuffer),
		results:     make(chan RestoreResult, restoreResultBuffer),
		pusher:      pusher,
		parentCtx:   ctx,
		ctx:         rCtx,
		cancel:      cancel,
	}
}

// Cancel stops all restore workers. Safe to call multiple times.
func (p *RestorePool) Cancel() {
	p.cancelled.Store(true)
	p.cancel()
}

// Cancelled reports whether the restore pool was cancelled.
func (p *RestorePool) Cancelled() bool {
	return p.cancelled.Load() || p.parentCtx.Err() != nil
}

// Start launches the restore workers.
func (p *RestorePool) Start() {
	for i := 0; i < p.workerCount; i++ {
		p.wg.Add(1)
		go p.worker()
	}
}

func (p *RestorePool) worker() {
	defer p.wg.Done()
	for {
		select {
		case <-p.ctx.Done():
			return
		case job, ok := <-p.jobs:
			if !ok {
				return
			}
			var err error
			for attempt := 0; attempt < restoreMaxAttempts; attempt++ {
				if p.ctx.Err() != nil {
					return
				}
				if attempt > 0 {
					select {
					case <-time.After(300 * time.Millisecond):
					case <-p.ctx.Done():
						return
					}
				}
				err = p.pusher.PushContext(p.ctx, job.LocalPath, job.OriginalPath)
				if err == nil {
					break
				}
			}
			if p.ctx.Err() != nil && err != nil {
				return
			}
			select {
			case p.results <- RestoreResult{Job: job, Error: err}:
			case <-p.ctx.Done():
				return
			}
		}
	}
}

// AddJob adds a restore job to the queue. Returns immediately if cancelled.
func (p *RestorePool) AddJob(job RestoreJob) {
	select {
	case p.jobs <- job:
	case <-p.ctx.Done():
	}
}

// Close closes the job channel, waits for workers, and closes results.
func (p *RestorePool) Close() {
	close(p.jobs)
	p.wg.Wait()
	p.cancel()
	close(p.results)
}

// Results returns the results channel.
func (p *RestorePool) Results() <-chan RestoreResult {
	return p.results
}
