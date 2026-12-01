package backup

import (
	"context"
	"sync/atomic"
	"testing"
)

type benchProcessor struct {
	count int32
}

func (b *benchProcessor) Process(_ context.Context, _ Job) (ProcessOutput, error) {
	atomic.AddInt32(&b.count, 1)
	return ProcessOutput{}, nil
}

func BenchmarkPoolProcess(b *testing.B) {
	proc := &benchProcessor{}
	pool := NewPool(context.Background(), 10, proc, nil)
	pool.Start()

	var processed int32
	done := make(chan struct{})
	go func() {
		for range pool.Results() {
			atomic.AddInt32(&processed, 1)
		}
		close(done)
	}()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pool.AddJob(Job{SourcePath: "src", DestPath: "dst"})
	}

	pool.Close()
	<-done

	if int(atomic.LoadInt32(&processed)) != b.N {
		b.Fatalf("processed %d != queued %d", processed, b.N)
	}
}
