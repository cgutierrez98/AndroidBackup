package backup

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/cespare/xxhash/v2"
)

// ADBClient abstracts device transfer and remote inspection operations for testability.
type ADBClient interface {
	RunCommandContext(ctx context.Context, args ...string) (string, error)
	PullContext(ctx context.Context, remotePath, localPath string) error
	PushContext(ctx context.Context, localPath, remotePath string) error
	MkdirAllContext(ctx context.Context, remoteDirs []string) error
	RemoteHashContext(ctx context.Context, remotePath string) (algo string, hash string, err error)
}

const (
	transferMaxAttempts = 3
	transferRetryBase   = 400 * time.Millisecond
)

// TransferAgent performs file transfers from Android to local storage with
// retry/backoff, size checks, xxHash computation, and optional remote checksum verification.
type TransferAgent struct {
	Client           ADBClient
	VerifyFiles      bool
	remoteHashWarned atomic.Bool
}

// Process implements Processor.
func (ta *TransferAgent) Process(ctx context.Context, job Job) (ProcessOutput, error) {
	dir := filepath.Dir(job.DestPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return ProcessOutput{}, fmt.Errorf("failed to create directory %s: %w", dir, err)
	}

	var lastErr error
	for attempt := 0; attempt < transferMaxAttempts; attempt++ {
		if ctx.Err() != nil {
			return ProcessOutput{}, ctx.Err()
		}
		if attempt > 0 {
			backoff := transferRetryBase * time.Duration(1<<(attempt-1))
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return ProcessOutput{}, ctx.Err()
			}
		}

		if err := ta.Client.PullContext(ctx, job.SourcePath, job.DestPath); err != nil {
			lastErr = fmt.Errorf("adb pull failed for %s: %w", job.SourcePath, err)
			_ = os.Remove(job.DestPath)
			continue
		}

		// Verify transferred file size when remote size is known.
		if job.Size > 0 {
			info, statErr := os.Stat(job.DestPath)
			if statErr != nil {
				lastErr = fmt.Errorf("stat failed for %s: %w", job.DestPath, statErr)
				continue
			}
			if info.Size() != job.Size {
				_ = os.Remove(job.DestPath)
				lastErr = fmt.Errorf("size mismatch for %s: got %d, want %d", filepath.Base(job.DestPath), info.Size(), job.Size)
				continue
			}
		}

		lastErr = nil
		break
	}
	if lastErr != nil {
		return ProcessOutput{}, lastErr
	}

	var out ProcessOutput
	if h, err := xxhashFile(job.DestPath); err == nil {
		out.Hash = h
	}

	if ta.VerifyFiles {
		algo, remoteHash, err := ta.Client.RemoteHashContext(ctx, job.SourcePath)
		if err != nil {
			if ta.remoteHashWarned.CompareAndSwap(false, true) {
				out.VerifyWarning = fmt.Sprintf("remote hash tool unavailable (%v); verified file size only", err)
			}
		} else {
			localHash, lErr := localDigest(job.DestPath, algo)
			if lErr != nil {
				return ProcessOutput{}, fmt.Errorf("local %s failed for %s: %w", algo, job.DestPath, lErr)
			}
			if localHash != remoteHash {
				_ = os.Remove(job.DestPath)
				return ProcessOutput{}, fmt.Errorf("%s verification mismatch for %s", algo, filepath.Base(job.DestPath))
			}
		}
	}

	return out, nil
}

func xxhashFile(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := xxhash.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum64()), nil
}

func localDigest(filePath, algo string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	switch algo {
	case "sha256":
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			return "", err
		}
		return hex.EncodeToString(h.Sum(nil)), nil
	case "md5":
		h := md5.New()
		if _, err := io.Copy(h, f); err != nil {
			return "", err
		}
		return hex.EncodeToString(h.Sum(nil)), nil
	default:
		return "", fmt.Errorf("unsupported hash algorithm %q", algo)
	}
}
