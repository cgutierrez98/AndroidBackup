package backup

import (
	"AndroidSafeLocal/internal/dedup"
	"AndroidSafeLocal/internal/device"
	"AndroidSafeLocal/internal/filter"
	"AndroidSafeLocal/internal/manifest"
	"AndroidSafeLocal/internal/sorter"
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// FilterOptions configures which scanned files qualify for backup.
type FilterOptions struct {
	IncludeDocs     bool
	ExcludePatterns []string
	DateFilter      time.Time
}

// Stats summarizes pre-backup file counts and pending transfer size.
type Stats struct {
	NewCount     int
	SkipCount    int
	PendingBytes int64
}

// DryRunItem describes a single file that would be transferred.
type DryRunItem struct {
	SourcePath string
	Name       string
	Size       int64
}

// DryRunResult holds the preview of files to transfer.
type DryRunResult struct {
	Items      []DryRunItem
	TotalBytes int64
	SkipCount  int
}

// BackupOptions configures a RunBackup execution.
type BackupOptions struct {
	DestRoot    string
	Workers     int
	IncludeDocs bool
	VerifyFiles bool
	Resume      bool
	Filter      FilterOptions
}

// ProgressUpdate reports live progress during backup or restore.
type ProgressUpdate struct {
	Processed   int
	Total       int
	CurrentFile string
}

// SpeedUpdate reports live transfer throughput and ETA.
type SpeedUpdate struct {
	MBPerSec    float64
	ETASeconds  float64
	HasETA      bool
	Calculating bool
}

// BackupSummary reports the outcome of RunBackup.
type BackupSummary struct {
	Succeeded   int
	Skipped     int
	Failures    int
	Cancelled   bool
	ManifestErr error
}

// RestoreOptions configures a RunRestore execution.
type RestoreOptions struct {
	DestRoot          string
	DefaultRemotePath string
	Workers           int
}

// RestoreSummary reports the outcome of RunRestore.
type RestoreSummary struct {
	Succeeded    int
	Failures     int
	Total        int
	UsedManifest bool
	Cancelled    bool
	Err          error
}

// Hooks provides optional UI/logging callbacks invoked by Engine.
type Hooks struct {
	Log      func(msg string)
	Progress func(p ProgressUpdate)
	Speed    func(s SpeedUpdate)
}

func (h Hooks) log(msg string) {
	if h.Log != nil {
		h.Log(msg)
	}
}

func (h Hooks) progress(processed, total int, currentFile string) {
	if h.Progress != nil {
		h.Progress(ProgressUpdate{Processed: processed, Total: total, CurrentFile: currentFile})
	}
}

func (h Hooks) speed(s SpeedUpdate) {
	if h.Speed != nil {
		h.Speed(s)
	}
}

// Engine orchestrates scanning, stats, dry-run, backup, and restore workflows
// independently of the UI layer.
type Engine struct {
	client ADBClient
}

// NewEngine creates an Engine backed by the given ADBClient.
func NewEngine(client ADBClient) *Engine {
	return &Engine{client: client}
}

// Scan walks one or more Android source directories and deduplicates files by path.
func (e *Engine) Scan(ctx context.Context, sources []string) ([]device.File, error) {
	walker := device.NewWalker(e.client)
	seen := make(map[string]bool)
	var all []device.File

	for _, src := range sources {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		found, err := walker.WalkContext(ctx, src)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", src, err)
		}
		for _, f := range found {
			if seen[f.Path] {
				continue
			}
			seen[f.Path] = true
			all = append(all, f)
		}
	}
	return all, nil
}

// FilterEligible returns all non-directory files matching FilterOptions.
func FilterEligible(files []device.File, opts FilterOptions) []device.File {
	var out []device.File
	for _, f := range files {
		if f.IsDir {
			continue
		}
		if !filter.ShouldBackupFile(f.Path, opts.IncludeDocs) {
			continue
		}
		if filter.IsExcluded(f.Path, opts.ExcludePatterns) {
			continue
		}
		if !filter.IsAfterDate(f.Timestamp, opts.DateFilter) {
			continue
		}
		out = append(out, f)
	}
	return out
}

func loadRegistryForDest(destRoot string) (*dedup.Registry, *manifest.Manifest) {
	reg := dedup.NewRegistry()
	var existing *manifest.Manifest
	if m, err := manifest.Load(destRoot); err == nil {
		existing = m
		reg.LoadHashes(m.HashSet())
	}
	_ = reg.Load(destRoot)
	return reg, existing
}

// ComputeStats calculates new, skipped, and pending byte counts consistently
// with DryRun and RunBackup.
func (e *Engine) ComputeStats(files []device.File, opts FilterOptions, destRoot string) Stats {
	reg, _ := loadRegistryForDest(destRoot)
	eligible := FilterEligible(files, opts)
	var st Stats
	for _, f := range eligible {
		if reg.Exists(f) {
			st.SkipCount++
		} else {
			st.NewCount++
			st.PendingBytes += f.Size
		}
	}
	return st
}

// DryRun previews which files would be transferred for the given options.
func (e *Engine) DryRun(files []device.File, opts FilterOptions, destRoot string) DryRunResult {
	reg, _ := loadRegistryForDest(destRoot)
	eligible := FilterEligible(files, opts)
	var res DryRunResult
	for _, f := range eligible {
		if reg.Exists(f) {
			res.SkipCount++
			continue
		}
		res.Items = append(res.Items, DryRunItem{
			SourcePath: f.Path,
			Name:       path.Base(filepath.ToSlash(f.Path)),
			Size:       f.Size,
		})
		res.TotalBytes += f.Size
	}
	return res
}

// RunBackup executes a concurrent, resumable, deduplicated backup.
func (e *Engine) RunBackup(ctx context.Context, files []device.File, opts BackupOptions, hooks Hooks) BackupSummary {
	if ctx == nil {
		ctx = context.Background()
	}

	var completedPaths map[string]bool
	runState := NewBackupState()
	if opts.Resume {
		if state, err := LoadState(opts.DestRoot); err == nil {
			completedPaths = state.CompletedPaths
			runState.Merge(completedPaths)
		}
	} else {
		_ = ClearState(opts.DestRoot)
	}

	reg := dedup.NewRegistry()
	backupManifest, err := manifest.Load(opts.DestRoot)
	if err != nil {
		backupManifest = manifest.New()
	} else {
		reg.LoadHashes(backupManifest.HashSet())
	}
	if err := reg.Load(opts.DestRoot); err != nil {
		hooks.log(fmt.Sprintf("Registry warning: %v", err))
	}

	// Filter eligible files and compute accurate pending bytes for ETA.
	allEligible := FilterEligible(files, opts.Filter)
	var toProcess []device.File
	var totalPendingBytes int64
	for _, f := range allEligible {
		if completedPaths[f.Path] {
			continue
		}
		toProcess = append(toProcess, f)
		if !reg.Exists(f) {
			totalPendingBytes += f.Size
		}
	}

	totalCount := len(toProcess)
	agent := &TransferAgent{
		Client:      e.client,
		VerifyFiles: opts.VerifyFiles,
	}
	pool := NewPool(ctx, opts.Workers, agent, reg)
	pool.Start()

	fileSorter := sorter.NewSorter()
	var reservedMu sync.Mutex
	reserved := make(map[string]bool)

	go func() {
		for _, f := range toProcess {
			if ctx.Err() != nil {
				break
			}
			var relDest string
			if opts.IncludeDocs && sorter.IsDocument(f.Path) {
				relDest = fileSorter.GetDocumentDestination(f, f.SourceRoot)
			} else {
				relDest = fileSorter.GetDestination(f)
			}
			candidate := filepath.Join(opts.DestRoot, relDest)
			if !reg.Exists(f) {
				reservedMu.Lock()
				candidate = sorter.ResolveUniquePath(candidate, func(p string) bool { return reserved[p] })
				reserved[candidate] = true
				reservedMu.Unlock()
			}
			pool.AddJob(Job{
				SourcePath: f.Path,
				DestPath:   candidate,
				Size:       f.Size,
				Timestamp:  f.Timestamp,
			})
		}
		pool.Close()
	}()

	// Speed & ETA goroutine with deterministic shutdown channel.
	var bytesTransferred atomic.Int64
	startTime := time.Now()
	tickerDone := make(chan struct{})
	var tickerWG sync.WaitGroup
	tickerWG.Add(1)
	go func() {
		defer tickerWG.Done()
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		var lastBytes int64
		for {
			select {
			case <-tickerDone:
				return
			case <-ticker.C:
				current := bytesTransferred.Load()
				mbps := float64(current-lastBytes) / 1e6
				lastBytes = current
				elapsed := time.Since(startTime).Seconds()
				upd := SpeedUpdate{MBPerSec: mbps}
				if elapsed > 2 && current > 0 && totalPendingBytes > current {
					bps := float64(current) / elapsed
					upd.ETASeconds = float64(totalPendingBytes-current) / bps
					upd.HasETA = true
				} else if current > 0 {
					upd.Calculating = true
				}
				hooks.speed(upd)
			}
		}
	}()

	var summary BackupSummary
	processed := 0
	newTransfers := 0

	for res := range pool.Results() {
		if res.Error != nil {
			reservedMu.Lock()
			delete(reserved, res.Job.DestPath)
			reservedMu.Unlock()
			hooks.log(fmt.Sprintf("FAIL: %s (%v)", path.Base(filepath.ToSlash(res.Job.SourcePath)), res.Error))
			summary.Failures++
		} else if res.Skipped {
			reservedMu.Lock()
			delete(reserved, res.Job.DestPath)
			reservedMu.Unlock()
			hooks.log(fmt.Sprintf("SKIP: %s", path.Base(filepath.ToSlash(res.Job.SourcePath))))
			summary.Skipped++
		} else {
			if res.VerifyWarning != "" {
				hooks.log("WARN: " + res.VerifyWarning)
			}
			actualDest := res.Job.DestPath
			devFile := device.File{
				Path:      res.Job.SourcePath,
				Size:      res.Job.Size,
				Timestamp: res.Job.Timestamp,
			}

			// EXIF-based Year/Month relocation for images.
			if !sorter.IsDocument(res.Job.SourcePath) {
				exifRel := fileSorter.GetDestinationWithEXIF(devFile, actualDest)
				exifFull := filepath.Join(opts.DestRoot, exifRel)
				if filepath.Dir(exifFull) != filepath.Dir(actualDest) {
					reservedMu.Lock()
					target := sorter.ResolveUniquePath(exifFull, func(p string) bool { return reserved[p] })
					reserved[target] = true
					reservedMu.Unlock()

					if mkErr := os.MkdirAll(filepath.Dir(target), 0755); mkErr == nil {
						if renErr := os.Rename(actualDest, target); renErr == nil {
							reservedMu.Lock()
							delete(reserved, actualDest)
							reservedMu.Unlock()
							actualDest = target
						} else {
							reservedMu.Lock()
							delete(reserved, target)
							reservedMu.Unlock()
						}
					} else {
						reservedMu.Lock()
						delete(reserved, target)
						reservedMu.Unlock()
					}
				}
			}

			if res.Hash != "" && reg.CheckAndAddHash(res.Hash) {
				_ = os.Remove(actualDest)
				reservedMu.Lock()
				delete(reserved, actualDest)
				reservedMu.Unlock()
				hooks.log(fmt.Sprintf("SKIP: %s (hash duplicate)", filepath.Base(actualDest)))
				summary.Skipped++
			} else {
				reg.Add(devFile)
				bytesTransferred.Add(res.Job.Size)
				runState.CompletedPaths[res.Job.SourcePath] = true
				newTransfers++

				relPath, _ := filepath.Rel(opts.DestRoot, actualDest)
				backupManifest.Add(res.Job.SourcePath, relPath, res.Job.Size, res.Job.Timestamp, res.Hash)

				if newTransfers%10 == 0 {
					_ = runState.Save(opts.DestRoot)
				}
				if newTransfers%50 == 0 {
					_ = backupManifest.Save(opts.DestRoot)
				}
				summary.Succeeded++
			}
		}
		processed++
		hooks.progress(processed, totalCount, path.Base(filepath.ToSlash(res.Job.SourcePath)))
	}

	close(tickerDone)
	tickerWG.Wait()

	summary.Cancelled = pool.Cancelled() || ctx.Err() != nil

	if backupManifest.EntryCount() > 0 {
		summary.ManifestErr = backupManifest.Save(opts.DestRoot)
	}

	if summary.Cancelled || summary.Failures > 0 {
		if len(runState.CompletedPaths) > 0 {
			_ = runState.Save(opts.DestRoot)
		}
	} else {
		_ = ClearState(opts.DestRoot)
	}

	return summary
}

// RunRestore restores files either via manifest.json (to original paths with
// pre-created directories) or by pushing the folder to DefaultRemotePath.
func (e *Engine) RunRestore(ctx context.Context, opts RestoreOptions, hooks Hooks) RestoreSummary {
	if ctx == nil {
		ctx = context.Background()
	}

	m, err := manifest.Load(opts.DestRoot)
	if err != nil {
		remote := opts.DefaultRemotePath
		if remote == "" {
			remote = "/sdcard/Restored"
		}
		if pushErr := e.client.PushContext(ctx, opts.DestRoot, remote); pushErr != nil {
			return RestoreSummary{
				Failures:  1,
				Total:     1,
				Cancelled: ctx.Err() != nil,
				Err:       pushErr,
			}
		}
		return RestoreSummary{Succeeded: 1, Total: 1}
	}

	entries := m.SnapshotEntries()
	total := len(entries)
	if total == 0 {
		return RestoreSummary{UsedManifest: true}
	}

	// Pre-create parent directories on Android so adb push succeeds even after a wipe.
	dirs := make([]string, 0, total)
	for _, entry := range entries {
		dir := path.Dir(filepath.ToSlash(entry.OriginalPath))
		if dir != "" && dir != "." && dir != "/" {
			dirs = append(dirs, dir)
		}
	}
	if mkErr := e.client.MkdirAllContext(ctx, dirs); mkErr != nil {
		hooks.log(fmt.Sprintf("WARN: remote mkdir failed (%v)", mkErr))
	}

	workers := opts.Workers
	if workers <= 0 {
		workers = DefaultRestoreWorkers
	}
	pool := NewRestorePool(ctx, workers, e.client)
	pool.Start()

	go func() {
		for i, entry := range entries {
			if ctx.Err() != nil {
				break
			}
			pool.AddJob(RestoreJob{
				LocalPath:    filepath.Join(opts.DestRoot, entry.LocalPath),
				OriginalPath: entry.OriginalPath,
				Index:        i + 1,
				Total:        total,
			})
		}
		pool.Close()
	}()

	var summary RestoreSummary
	summary.UsedManifest = true
	summary.Total = total
	logInterval := max(1, total/20)
	lastLogged := 0

	for res := range pool.Results() {
		if res.Error != nil {
			hooks.log(fmt.Sprintf("FAIL: %s - %v", filepath.Base(res.Job.LocalPath), res.Error))
			summary.Failures++
		} else {
			summary.Succeeded++
		}
		processed := summary.Succeeded + summary.Failures
		hooks.progress(processed, total, filepath.Base(res.Job.LocalPath))
		if processed-lastLogged >= logInterval || processed == total {
			hooks.log(fmt.Sprintf("Progress: %d/%d", processed, total))
			lastLogged = processed
		}
	}

	summary.Cancelled = pool.Cancelled() || ctx.Err() != nil
	return summary
}
