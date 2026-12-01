package ui

import (
	"AndroidSafeLocal/internal/adb"
	"AndroidSafeLocal/internal/backup"
	device_pkg "AndroidSafeLocal/internal/device"
	"AndroidSafeLocal/internal/filter"
	"AndroidSafeLocal/internal/gallery"
	"AndroidSafeLocal/internal/i18n"
	"AndroidSafeLocal/internal/manifest"
	"AndroidSafeLocal/internal/platform"
	"AndroidSafeLocal/internal/profiles"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/data/binding"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Run initializes and executes the AndroidSafeLocal Fyne GUI application.
func Run() {
	a := app.NewWithID("com.androidsafelocal.app")
	a.Settings().SetTheme(&MidnightTheme{})

	savedLang := a.Preferences().StringWithFallback("language", "en")
	if savedLang == string(i18n.Spanish) {
		i18n.SetLanguage(i18n.Spanish)
	} else {
		i18n.SetLanguage(i18n.English)
	}
	t := i18n.T()

	w := a.NewWindow(t.AppTitle)
	w.Resize(fyne.NewSize(980, 720))

	// Shared destination path binding across Backup, Gallery, and Restore tabs.
	destBinding := binding.NewString()
	_ = destBinding.Set(a.Preferences().StringWithFallback("dest", `C:\Backup\Android`))

	// Status bar widgets
	statusBarDevice := widget.NewLabel("●  " + t.CheckingConn)
	statusBarSpeed := widget.NewLabel("")
	statusBarETA := widget.NewLabel("")
	statusBarFree := widget.NewLabel(t.StatusFreeErr)
	statusBarWorkers := widget.NewLabel("")
	statusBarProgress := widget.NewLabel("")
	statusBar := container.NewHBox(
		statusBarDevice, widget.NewSeparator(),
		statusBarWorkers, widget.NewSeparator(),
		statusBarSpeed, widget.NewSeparator(),
		statusBarETA, widget.NewSeparator(),
		statusBarProgress, widget.NewSeparator(),
		statusBarFree,
	)

	// Shared application state
	var stateMu sync.RWMutex
	var client *adb.Client
	var scannedFiles []device_pkg.File
	var postOpDestRoot string

	logView := NewLogView()
	progressBar := widget.NewProgressBar()
	progressBar.Hide()

	var cancelMu sync.Mutex
	var cancelOp context.CancelFunc
	var bt *backupTabWidgets
	var gt *galleryTabWidgets
	var rt *restoreTabWidgets

	cancelBtn := widget.NewButtonWithIcon(t.Cancel, theme.CancelIcon(), func() {
		cancelMu.Lock()
		fn := cancelOp
		cancelMu.Unlock()
		if fn != nil {
			fn()
			logView.Append(t.Cancel + "...")
		}
	})
	cancelBtn.Hide()

	setActionsEnabled := func(enabled bool) {
		fyne.Do(func() {
			for _, btn := range []*widget.Button{bt.scanBtn, bt.previewBtn, bt.backupBtn, gt.galleryBtn, rt.restoreBtn} {
				if btn == nil {
					continue
				}
				if enabled {
					btn.Enable()
				} else {
					btn.Disable()
				}
			}
		})
	}

	beginCancellableOp := func() context.Context {
		ctx, cancel := context.WithCancel(context.Background())
		cancelMu.Lock()
		cancelOp = cancel
		cancelMu.Unlock()
		fyne.Do(func() { cancelBtn.Show() })
		return ctx
	}

	endCancellableOp := func() {
		cancelMu.Lock()
		fn := cancelOp
		cancelOp = nil
		cancelMu.Unlock()
		if fn != nil {
			fn()
		}
		fyne.Do(func() { cancelBtn.Hide() })
	}

	backgroundOp := func(action func(ctx context.Context)) {
		setActionsEnabled(false)
		ctx := beginCancellableOp()
		go func() {
			defer endCancellableOp()
			defer setActionsEnabled(true)
			action(ctx)
		}()
	}

	updateFreeSpace := func(destPath string) {
		free, err := platform.DiskFreeGB(destPath)
		fyne.Do(func() {
			if err != nil {
				statusBarFree.SetText(t.StatusFreeErr)
			} else {
				statusBarFree.SetText(fmt.Sprintf(t.StatusFreeGB, free))
			}
		})
	}
	destBinding.AddListener(binding.NewDataListener(func() {
		p, _ := destBinding.Get()
		go updateFreeSpace(p)
	}))

	updateStats := func(files []device_pkg.File, flt backup.FilterOptions, destRoot string) {
		eng := backup.NewEngine(nil)
		st := eng.ComputeStats(files, flt, destRoot)
		fyne.Do(func() {
			bt.statsNewLabel.SetText(fmt.Sprintf(t.StatsNew, st.NewCount))
			bt.statsSkipLabel.SetText(fmt.Sprintf(t.StatsSkipped, st.SkipCount))
			bt.statsMBLabel.SetText(fmt.Sprintf(t.StatsMB, float64(st.PendingBytes)/1e6))
		})
	}

	profStore := profiles.NewStore(a.Preferences())

	// Build Gallery and Restore tabs first so openInBrowserCheck is ready for Backup tab profiles.
	gt = buildGalleryTab(a, w, t, destBinding, func() {
		dest, _ := destBinding.Get()
		openWhenDone := gt.openInBrowserCheck.Checked
		logView.Append(t.GeneratingGallery)
		fyne.Do(func() {
			progressBar.SetValue(0)
			progressBar.Max = 1
			progressBar.Show()
		})

		backgroundOp(func(ctx context.Context) {
			gen := gallery.NewGenerator()
			count, err := gen.GenerateContext(ctx, dest, func(current, total int) {
				fyne.Do(func() {
					progressBar.Max = float64(total)
					progressBar.SetValue(float64(current))
				})
			})
			if err != nil {
				if errors.Is(err, context.Canceled) {
					logView.Append(t.GalleryCancelled)
				} else if count > 0 {
					logView.Append(fmt.Sprintf(t.GalleryIncomplete, count, err.Error()))
				} else {
					logView.Append(t.GalleryError + ": " + err.Error())
				}
			} else if count == 0 {
				logView.Append(t.NoMediaFiles)
			} else {
				logView.Append(fmt.Sprintf(t.GalleryCreated, count))
				if openWhenDone {
					_ = platform.OpenPath(filepath.Join(dest, "index.html"))
				}
				stateMu.Lock()
				postOpDestRoot = dest
				stateMu.Unlock()
				fyne.Do(func() { bt.postOpRow.Show() })
				a.SendNotification(&fyne.Notification{
					Title:   t.NotifyTitle,
					Content: fmt.Sprintf(t.NotifyGallery, count),
				})
			}
			fyne.Do(func() { progressBar.Hide() })
		})
	})

	rt = buildRestoreTab(w, t, destBinding, func() {
		stateMu.RLock()
		c := client
		stateMu.RUnlock()
		if c == nil {
			dialog.ShowError(errors.New(t.ADBNotInitialized), w)
			return
		}
		destRoot, _ := destBinding.Get()
		workers := int(bt.workersSlider.Value)

		m, err := manifest.Load(destRoot)
		if err != nil {
			const defaultRestorePath = "/sdcard/Restored"
			dialog.NewCustomConfirm(
				t.ConfirmRestore, t.RestoreNow, t.Cancel,
				widget.NewLabel(fmt.Sprintf(t.NoManifestMsg, defaultRestorePath)),
				func(confirmed bool) {
					if !confirmed {
						logView.Append(t.RestoreCancelled)
						return
					}
					logView.Append(t.RestoringTo + " " + defaultRestorePath + "...")
					fyne.Do(func() {
						progressBar.SetValue(0)
						progressBar.Max = 1
						progressBar.Show()
					})
					backgroundOp(func(ctx context.Context) {
						eng := backup.NewEngine(c)
						sum := eng.RunRestore(ctx, backup.RestoreOptions{
							DestRoot:          destRoot,
							DefaultRemotePath: defaultRestorePath,
							Workers:           workers,
						}, backup.Hooks{Log: logView.Append})
						if sum.Cancelled {
							logView.Append(t.RestoreCancelled)
						} else if sum.Err != nil {
							logView.Append(t.RestoreFailed + ": " + sum.Err.Error())
						} else {
							logView.Append(fmt.Sprintf(t.RestoreComplete, sum.Succeeded, sum.Failures) + " " + defaultRestorePath)
						}
						fyne.Do(func() { progressBar.Hide() })
					})
				}, w).Show()
			return
		}

		dialog.NewCustomConfirm(
			t.ConfirmRestore, t.RestoreToOriginal, t.Cancel,
			widget.NewLabel(fmt.Sprintf(t.ManifestFoundMsg, m.EntryCount())),
			func(confirmed bool) {
				if !confirmed {
					logView.Append(t.RestoreCancelled)
					return
				}
				logView.Append(t.RestoringToOriginal)
				fyne.Do(func() {
					progressBar.SetValue(0)
					progressBar.Max = float64(max(1, m.EntryCount()))
					progressBar.Show()
				})
				backgroundOp(func(ctx context.Context) {
					eng := backup.NewEngine(c)
					sum := eng.RunRestore(ctx, backup.RestoreOptions{
						DestRoot: destRoot,
						Workers:  workers,
					}, backup.Hooks{
						Log: logView.Append,
						Progress: func(p backup.ProgressUpdate) {
							fyne.Do(func() {
								progressBar.Max = float64(max(1, p.Total))
								progressBar.SetValue(float64(p.Processed))
							})
						},
					})
					if sum.Cancelled {
						logView.Append(t.RestoreCancelled)
					} else {
						logView.Append(fmt.Sprintf(t.RestoreComplete, sum.Succeeded, sum.Failures))
					}
					fyne.Do(func() { progressBar.Hide() })
				})
			}, w).Show()
	})

	// Build Backup tab
	bt = buildBackupTab(
		a, w, t, destBinding, gt.openInBrowserCheck, profStore, logView.Append, statusBarWorkers,
		// onScan
		func() {
			stateMu.RLock()
			c := client
			stateMu.RUnlock()
			if c == nil {
				dialog.ShowError(errors.New(t.ADBNotInitialized), w)
				return
			}
			sources := filter.SplitSources(bt.sourceEntry.Text)
			if len(sources) == 0 {
				sources = []string{"/sdcard/DCIM"}
			}
			includeDocs := bt.includeDocsCheck.Checked
			exclPatterns := bt.excludePatterns()
			dateFlt, _ := filter.ParseDateFilter(bt.dateFilterEntry.Text)
			destRoot, _ := destBinding.Get()

			logView.Append(t.Scanning + " " + strings.Join(sources, ", ") + "...")
			fyne.Do(func() {
				progressBar.SetValue(0)
				progressBar.Max = 1
				progressBar.Show()
			})
			backgroundOp(func(ctx context.Context) {
				eng := backup.NewEngine(c)
				result, err := eng.Scan(ctx, sources)
				if err != nil {
					logView.Append(t.ScanFailed + ": " + err.Error())
					fyne.Do(func() { progressBar.Hide() })
					return
				}
				stateMu.Lock()
				scannedFiles = result
				stateMu.Unlock()
				logView.Append(fmt.Sprintf(t.FoundFiles, len(result)))
				fyne.Do(func() { progressBar.Hide() })
				go updateFreeSpace(destRoot)
				go updateStats(result, backup.FilterOptions{
					IncludeDocs:     includeDocs,
					ExcludePatterns: exclPatterns,
					DateFilter:      dateFlt,
				}, destRoot)
			})
		},
		// onPreview
		func() {
			stateMu.RLock()
			localFiles := append([]device_pkg.File(nil), scannedFiles...)
			stateMu.RUnlock()
			if len(localFiles) == 0 {
				dialog.ShowInformation(t.InfoTitle, t.ScanFirst, w)
				return
			}
			dateFlt, dateErr := filter.ParseDateFilter(bt.dateFilterEntry.Text)
			if dateErr != nil {
				dialog.ShowInformation(t.InfoTitle, t.DateFilterErr, w)
				return
			}
			destRoot, _ := destBinding.Get()
			eng := backup.NewEngine(nil)
			res := eng.DryRun(localFiles, backup.FilterOptions{
				IncludeDocs:     bt.includeDocsCheck.Checked,
				ExcludePatterns: bt.excludePatterns(),
				DateFilter:      dateFlt,
			}, destRoot)

			var content string
			if len(res.Items) == 0 {
				content = t.DryRunEmpty
			} else {
				limit := min(200, len(res.Items))
				lines := make([]string, limit)
				for i := 0; i < limit; i++ {
					it := res.Items[i]
					lines[i] = fmt.Sprintf("%-40s  %.1f MB", it.Name, float64(it.Size)/1e6)
				}
				more := ""
				if len(res.Items) > limit {
					more = "\n\n" + fmt.Sprintf(t.MoreItems, len(res.Items)-limit)
				}
				content = fmt.Sprintf(t.DryRunHeader, len(res.Items), float64(res.TotalBytes)/1e6, res.SkipCount) +
					"\n\n" + strings.Join(lines, "\n") + more
			}

			previewArea := widget.NewMultiLineEntry()
			previewArea.SetText(content)
			previewArea.Disable()
			previewArea.SetMinRowsVisible(15)
			d := dialog.NewCustom(t.DryRunTitle, t.Cancel, container.NewVScroll(previewArea), w)
			d.Resize(fyne.NewSize(560, 440))
			d.Show()
		},
		// onBackup
		func() {
			stateMu.RLock()
			localFiles := append([]device_pkg.File(nil), scannedFiles...)
			c := client
			stateMu.RUnlock()
			if c == nil {
				dialog.ShowError(errors.New(t.ADBNotInitialized), w)
				return
			}
			if len(localFiles) == 0 {
				dialog.ShowInformation(t.InfoTitle, t.ScanFirst, w)
				return
			}

			dateFlt, dateErr := filter.ParseDateFilter(bt.dateFilterEntry.Text)
			if dateErr != nil {
				dialog.ShowInformation(t.InfoTitle, t.DateFilterErr, w)
				return
			}

			// Snapshot all widget values on the UI thread before launching goroutines.
			sourceText := bt.sourceEntry.Text
			destRoot, _ := destBinding.Get()
			workers := int(bt.workersSlider.Value)
			includeDocs := bt.includeDocsCheck.Checked
			verifyFiles := bt.verifyCheck.Checked
			exclPresetIDs := bt.selectedPresetIDs()
			exclCustom := bt.excludeCustomEntry.Text
			exclPatterns := bt.excludePatterns()
			dateFilterText := bt.dateFilterEntry.Text

			fltOpts := backup.FilterOptions{
				IncludeDocs:     includeDocs,
				ExcludePatterns: exclPatterns,
				DateFilter:      dateFlt,
			}

			runWithResumePrompt := func() {
				launch := func(resume bool) {
					if resume {
						logView.Append(t.Resuming)
					}
					logView.Append(t.StartingBackup)
					fyne.Do(func() {
						progressBar.SetValue(0)
						progressBar.Max = float64(max(1, len(localFiles)))
						progressBar.Show()
					})

					backgroundOp(func(ctx context.Context) {
						eng := backup.NewEngine(c)
						sum := eng.RunBackup(ctx, localFiles, backup.BackupOptions{
							DestRoot:    destRoot,
							Workers:     workers,
							IncludeDocs: includeDocs,
							VerifyFiles: verifyFiles,
							Resume:      resume,
							Filter:      fltOpts,
						}, backup.Hooks{
							Log: logView.Append,
							Progress: func(p backup.ProgressUpdate) {
								fyne.Do(func() {
									progressBar.Max = float64(max(1, p.Total))
									progressBar.SetValue(float64(p.Processed))
									statusBarProgress.SetText(fmt.Sprintf(t.StatusFiles, p.Processed, p.Total))
								})
							},
							Speed: func(s backup.SpeedUpdate) {
								fyne.Do(func() {
									if s.MBPerSec > 0 {
										statusBarSpeed.SetText(fmt.Sprintf(t.StatusSpeed, s.MBPerSec))
									}
									if s.HasETA {
										statusBarETA.SetText(fmt.Sprintf(t.StatusETA, formatETA(s.ETASeconds)))
									} else if s.Calculating {
										statusBarETA.SetText(t.StatusETACalc)
									}
								})
							},
						})

						if sum.Cancelled {
							logView.Append(t.BackupCancelled)
						} else {
							logView.Append(fmt.Sprintf(t.Finished, sum.Succeeded+sum.Skipped, sum.Failures))
						}
						if sum.ManifestErr != nil {
							logView.Append(t.ManifestSaveFail + ": " + sum.ManifestErr.Error())
						} else {
							logView.Append(t.ManifestSaved)
						}

						stateMu.Lock()
						postOpDestRoot = destRoot
						stateMu.Unlock()

						fyne.Do(func() {
							statusBarSpeed.SetText("")
							statusBarETA.SetText("")
							statusBarProgress.SetText("")
							progressBar.Hide()
							bt.postOpRow.Show()
						})

						go updateFreeSpace(destRoot)
						go updateStats(localFiles, fltOpts, destRoot)

						if !sum.Cancelled {
							a.SendNotification(&fyne.Notification{
								Title:   t.NotifyTitle,
								Content: fmt.Sprintf(t.NotifyBackup, sum.Succeeded),
							})
						}

						prefs := a.Preferences()
						prefs.SetString("source", sourceText)
						prefs.SetString("dest", destRoot)
						prefs.SetInt("workers", workers)
						prefs.SetBool("includeDocs", includeDocs)
						prefs.SetString("excludePresetsSel", strings.Join(exclPresetIDs, "|"))
						prefs.SetString("excludeCustom", exclCustom)
						prefs.SetBool("verifyFiles", verifyFiles)
						prefs.SetString("dateFilter", dateFilterText)
					})
				}

				if backup.StateExists(destRoot) {
					dialog.NewCustomConfirm(
						t.ResumeTitle, t.ResumeYes, t.ResumeNo,
						widget.NewLabel(t.ResumeMsg),
						func(resume bool) { launch(resume) }, w,
					).Show()
				} else {
					launch(false)
				}
			}

			// Pre-check available disk space before starting transfer.
			stats := backup.NewEngine(nil).ComputeStats(localFiles, fltOpts, destRoot)
			if stats.PendingBytes > 0 {
				if freeGB, fErr := platform.DiskFreeGB(destRoot); fErr == nil {
					needGB := float64(stats.PendingBytes) / 1e9
					if needGB > freeGB {
						dialog.NewCustomConfirm(
							t.LowDiskTitle, t.StartBackup, t.Cancel,
							widget.NewLabel(fmt.Sprintf(t.LowDiskMsg, needGB, freeGB)),
							func(ok bool) {
								if ok {
									runWithResumePrompt()
								}
							}, w,
						).Show()
						return
					}
				}
			}
			runWithResumePrompt()
		},
		// onOpenFolder
		func() {
			stateMu.RLock()
			dir := postOpDestRoot
			stateMu.RUnlock()
			if dir == "" {
				dir, _ = destBinding.Get()
			}
			_ = platform.OpenPath(dir)
		},
		// onOpenGallery
		func() {
			stateMu.RLock()
			dir := postOpDestRoot
			stateMu.RUnlock()
			if dir == "" {
				dir, _ = destBinding.Get()
			}
			_ = platform.OpenPath(filepath.Join(dir, "index.html"))
		},
	)

	// Log accordion + Save Log button
	logItem := widget.NewAccordionItem(t.ActivityLog, logView.Entry)
	logItem.Open = true
	logAccordion := widget.NewAccordion(logItem)

	saveLogBtn := widget.NewButtonWithIcon(t.ExportLog, theme.DocumentSaveIcon(), func() {
		ts := time.Now().Format("20060102-150405")
		d := dialog.NewFileSave(func(writer fyne.URIWriteCloser, err error) {
			if err != nil || writer == nil {
				return
			}
			defer writer.Close()
			if _, werr := io.WriteString(writer, logView.ExportText()); werr != nil {
				logView.Append(fmt.Sprintf(t.LogSaveFailed, werr.Error()))
				return
			}
			logView.Append(fmt.Sprintf(t.LogSaved, writer.URI().Path()))
		}, w)
		d.SetFileName("backup-log-" + ts + ".txt")
		d.Show()
	})

	tabs := container.NewAppTabs(
		container.NewTabItemWithIcon(t.TabBackup, theme.DownloadIcon(), bt.content),
		container.NewTabItemWithIcon(t.TabGallery, theme.MediaPhotoIcon(), gt.content),
		container.NewTabItemWithIcon(t.TabRestore, theme.UploadIcon(), rt.content),
	)
	tabs.SetTabLocation(container.TabLocationTop)

	var sidebar *Sidebar
	refreshDevices := func() {
		stateMu.RLock()
		c := client
		stateMu.RUnlock()
		if c == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		devices, err := c.DevicesContext(ctx)
		sidebar.UpdateDevices(devices, err, c, t, logView.Append)
	}

	sidebar = NewSidebar(
		t,
		statusBarDevice,
		func() *adb.Client {
			stateMu.RLock()
			defer stateMu.RUnlock()
			return client
		},
		refreshDevices,
		logView.Append,
	)

	split := container.NewHSplit(sidebar.Container, tabs)
	split.SetOffset(0.25)

	progressRow := container.NewBorder(nil, nil, nil, cancelBtn, progressBar)
	logHeader := container.NewBorder(nil, nil, nil, saveLogBtn, logAccordion)
	bottomPanel := container.NewVBox(progressRow, widget.NewSeparator(), logHeader)
	mainArea := container.NewBorder(nil, bottomPanel, nil, nil, split)
	root := container.NewBorder(nil, statusBar, nil, nil, mainArea)
	w.SetContent(root)

	// Initialize ADB client and start polling
	go func() {
		newClient, err := adb.NewClient()
		if err != nil {
			sidebar.SetADBNotFound(t)
			logView.Append(t.ADBError + ": " + err.Error())
			return
		}
		stateMu.Lock()
		client = newClient
		stateMu.Unlock()
		refreshDevices()
	}()

	stopPolling := make(chan struct{})
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopPolling:
				return
			case <-ticker.C:
				refreshDevices()
			}
		}
	}()

	w.SetOnClosed(func() {
		close(stopPolling)
		logView.Stop()
		cancelMu.Lock()
		fn := cancelOp
		cancelMu.Unlock()
		if fn != nil {
			fn()
		}
		if a.Preferences().BoolWithFallback("killADBOnExit", false) {
			stateMu.RLock()
			closingClient := client
			stateMu.RUnlock()
			if closingClient != nil {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				_ = closingClient.KillServerContext(ctx)
				cancel()
			}
		}
	})

	w.ShowAndRun()
}

func formatETA(secs float64) string {
	if secs < 0 {
		secs = 0
	}
	d := time.Duration(int64(secs)) * time.Second
	if d >= time.Hour {
		return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}
