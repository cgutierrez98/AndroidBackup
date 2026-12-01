package backup

import (
	"AndroidSafeLocal/internal/dedup"
	"AndroidSafeLocal/internal/device"
	"context"
	"sync"
	"sync/atomic"
)

// Job represents a file transfer task.
type Job struct {
	SourcePath string
	DestPath   string
	Size       int64
	Timestamp  string
}

// ProcessOutput carries metadata produced by a transfer worker.
type ProcessOutput struct {
	Hash          string
	VerifyWarning string
}

// Result represents the outcome of a job.
type Result struct {
	Job           Job
	Hash          string
	VerifyWarning string
	Error         error
	Skipped       bool
}

// Processor defines the interface for handling a backup transfer job.
type Processor interface {
	Process(ctx context.Context, job Job) (ProcessOutput, error)
}

// Pool manages a pool of backup transfer workers with context cancellation.
type Pool struct {
	workerCount int
	jobs        chan Job
	results     chan Result
	wg          sync.WaitGroup
	processor   Processor
	registry    *dedup.Registry
	parentCtx   context.Context
	ctx         context.Context
	cancel      context.CancelFunc
	cancelled   atomic.Bool
}

// NewPool creates a new context-aware worker pool.
func NewPool(ctx context.Context, workerCount int, processor Processor, registry *dedup.Registry) *Pool {
	if workerCount < 1 {
		workerCount = 1
	}
	if ctx == nil {
		ctx = context.Background()
	}
	pCtx, cancel := context.WithCancel(ctx)
	return &Pool{
		workerCount: workerCount,
		jobs:        make(chan Job, 100),
		results:     make(chan Result, 100),
		processor:   processor,
		registry:    registry,
		parentCtx:   ctx,
		ctx:         pCtx,
		cancel:      cancel,
	}
}

// Cancel stops all workers and cancels any in-flight processor work. Safe to call multiple times.
func (p *Pool) Cancel() {
	p.cancelled.Store(true)
	p.cancel()
}

// Cancelled reports whether the pool was stopped via Cancel or parent context cancellation.
func (p *Pool) Cancelled() bool {
	return p.cancelled.Load() || p.parentCtx.Err() != nil
}

// Start launches the workers.
func (p *Pool) Start() {
	for i := 0; i < p.workerCount; i++ {
		p.wg.Add(1)
		go p.worker()
	}
}

func (p *Pool) worker() {
	defer p.wg.Done()
	for {
		select {
		case <-p.ctx.Done():
			return
		case job, ok := <-p.jobs:
			if !ok {
				return
			}
			out, err := p.processor.Process(p.ctx, job)
			if p.ctx.Err() != nil && err != nil {
				return
			}
			select {
			case p.results <- Result{
				Job:           job,
				Hash:          out.Hash,
				VerifyWarning: out.VerifyWarning,
				Error:         err,
			}:
			case <-p.ctx.Done():
				return
			}
		}
	}
}

// AddJob enqueues a job, skipping dedup-matched files.
// Returns immediately if the pool context has been cancelled.
func (p *Pool) AddJob(job Job) {
	if p.ctx.Err() != nil {
		return
	}
	if p.registry != nil {
		f := device.File{
			Path:      job.SourcePath,
			Size:      job.Size,
			Timestamp: job.Timestamp,
		}
		if p.registry.Exists(f) {
			select {
			case p.results <- Result{Job: job, Skipped: true}:
			case <-p.ctx.Done():
			}
			return
		}
	}
	select {
	case p.jobs <- job:
	case <-p.ctx.Done():
	}
}

// Close closes the job channel, waits for workers to exit, and closes results.
func (p *Pool) Close() {
	close(p.jobs)
	p.wg.Wait()
	p.cancel()
	close(p.results)
}

// Results returns the read-only results channel.
func (p *Pool) Results() <-chan Result {
	return p.results
}
