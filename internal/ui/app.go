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

type controller struct {
	app         fyne.App
	win         fyne.Window
	destBinding binding.String
	logView     *LogView
	profStore   *profiles.Store

	stateMu        sync.RWMutex
	client         *adb.Client
	scannedFiles   []device_pkg.File
	postOpDestRoot string
	isBusy         bool

	cancelMu sync.Mutex
	cancelOp context.CancelFunc

	uiMu             sync.RWMutex
	t                i18n.Strings
	tabs             *container.AppTabs
	sidebar          *Sidebar
	bt               *backupTabWidgets
	gt               *galleryTabWidgets
	rt               *restoreTabWidgets
	st               *settingsTabWidgets
	progressBar      *widget.ProgressBar
	infiniteBar      *widget.ProgressBarInfinite
	currentFileLabel *widget.Label
	cancelBtn        *widget.Button
	statusBarDevice  *widget.Label
	statusBarSpeed   *widget.Label
	statusBarETA     *widget.Label
	statusBarFree    *widget.Label
	statusBarWorkers *widget.Label
	statusBarProg    *widget.Label
}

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

	destBinding := binding.NewString()
	_ = destBinding.Set(a.Preferences().StringWithFallback("dest", `C:\Backup\Android`))

	c := &controller{
		app:         a,
		win:         a.NewWindow(i18n.T().AppTitle),
		destBinding: destBinding,
		logView:     NewLogView(),
		profStore:   profiles.NewStore(a.Preferences()),
	}
	c.win.Resize(fyne.NewSize(1020, 740))

	c.buildUI(0)

	destBinding.AddListener(binding.NewDataListener(func() {
		p, _ := destBinding.Get()
		go c.updateFreeSpace(p)
		c.uiMu.RLock()
		rt := c.rt
		c.uiMu.RUnlock()
		if rt != nil {
			go rt.RefreshSummary()
		}
	}))

	go func() {
		newClient, err := adb.NewClient()
		if err != nil {
			c.uiMu.RLock()
			sb := c.sidebar
			t := c.t
			c.uiMu.RUnlock()
			sb.SetADBNotFound(t)
			c.logView.Append(t.ADBError + ": " + err.Error())
			return
		}
		c.stateMu.Lock()
		c.client = newClient
		c.stateMu.Unlock()
		c.refreshDevices()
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
				c.refreshDevices()
			}
		}
	}()

	c.win.SetOnClosed(func() {
		close(stopPolling)
		c.logView.Stop()
		c.uiMu.RLock()
		inf := c.infiniteBar
		c.uiMu.RUnlock()
		if inf != nil {
			inf.Stop()
		}
		c.cancelMu.Lock()
		fn := c.cancelOp
		c.cancelMu.Unlock()
		if fn != nil {
			fn()
		}
		if a.Preferences().BoolWithFallback("killADBOnExit", false) {
			c.stateMu.RLock()
			closingClient := c.client
			c.stateMu.RUnlock()
			if closingClient != nil {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				_ = closingClient.KillServerContext(ctx)
				cancel()
			}
		}
	})

	c.win.ShowAndRun()
}

func (c *controller) buildUI(selectedTabIdx int) {
	t := i18n.T()

	statusBarDevice := widget.NewLabel("●  " + t.CheckingConn)
	statusBarSpeed := widget.NewLabel("")
	statusBarETA := widget.NewLabel("")
	statusBarFree := widget.NewLabel(t.StatusFreeErr)
	statusBarWorkers := widget.NewLabel("")
	statusBarProg := widget.NewLabel("")
	statusBar := container.NewHBox(
		statusBarDevice, widget.NewSeparator(),
		statusBarWorkers, widget.NewSeparator(),
		statusBarSpeed, widget.NewSeparator(),
		statusBarETA, widget.NewSeparator(),
		statusBarProg, widget.NewSeparator(),
		statusBarFree,
	)

	progressBar := widget.NewProgressBar()
	progressBar.Hide()
	infiniteBar := widget.NewProgressBarInfinite()
	infiniteBar.Stop()
	infiniteBar.Hide()
	currentFileLabel := widget.NewLabel("")
	currentFileLabel.Truncation = fyne.TextTruncateEllipsis
	currentFileLabel.Hide()

	cancelBtn := widget.NewButtonWithIcon(t.Cancel, theme.CancelIcon(), func() {
		c.cancelMu.Lock()
		fn := c.cancelOp
		c.cancelMu.Unlock()
		if fn != nil {
			fn()
			c.logView.Append(t.Cancel + "...")
		}
	})
	cancelBtn.Importance = widget.DangerImportance
	cancelBtn.Hide()

	getClient := func() *adb.Client {
		c.stateMu.RLock()
		defer c.stateMu.RUnlock()
		return c.client
	}

	var st *settingsTabWidgets
	var bt *backupTabWidgets

	gt := buildGalleryTab(c.app, c.win, t, c.destBinding, func() {
		c.runGallery()
	})
	rt := buildRestoreTab(c.win, t, c.destBinding, func() {
		c.runRestore()
	})
	st = buildSettingsTab(
		c.app, c.win, t, c.profStore, c.logView.Append, statusBarWorkers,
		func(newLang i18n.Language) {
			idx := 0
			if c.tabs != nil {
				idx = c.tabs.SelectedIndex()
			}
			i18n.SetLanguage(newLang)
			c.buildUI(idx)
			c.refreshDevices()
			dest, _ := c.destBinding.Get()
			go c.updateFreeSpace(dest)
		},
		func() {
			if bt != nil {
				bt.RefreshProfiles(c.profStore, "")
			}
		},
	)
	bt = buildBackupTab(
		c.app, c.win, t, c.destBinding, gt.openInBrowserCheck, c.profStore,
		c.logView.Append, getClient,
		func() int { return int(st.workersSlider.Value) },
		func(n int) { st.workersSlider.SetValue(float64(n)) },
		func() { c.runScan() },
		func() { c.runPreview() },
		func() { c.runBackup() },
		func() { c.openDestFolder() },
		func() { c.openDestGallery() },
	)

	tabs := container.NewAppTabs(
		container.NewTabItemWithIcon(t.TabBackup, theme.DownloadIcon(), bt.content),
		container.NewTabItemWithIcon(t.TabGallery, theme.MediaPhotoIcon(), gt.content),
		container.NewTabItemWithIcon(t.TabRestore, theme.UploadIcon(), rt.content),
		container.NewTabItemWithIcon(t.TabSettings, theme.SettingsIcon(), st.content),
	)
	tabs.SetTabLocation(container.TabLocationTop)
	if selectedTabIdx >= 0 && selectedTabIdx < len(tabs.Items) {
		tabs.SelectIndex(selectedTabIdx)
	}

	sidebar := NewSidebar(t, statusBarDevice, getClient, c.refreshDevices, c.logView.Append)

	// Log toolbar + accordion
	logFilterSelect := widget.NewSelect([]string{t.LogFilterAll, t.LogFilterErrors}, func(sel string) {
		c.logView.SetErrorsOnly(sel == t.LogFilterErrors)
	})
	logFilterSelect.SetSelected(t.LogFilterAll)

	clearLogBtn := widget.NewButtonWithIcon(t.ClearLog, theme.ContentClearIcon(), func() {
		c.logView.Clear()
	})
	saveLogBtn := widget.NewButtonWithIcon(t.ExportLog, theme.DocumentSaveIcon(), func() {
		ts := time.Now().Format("20060102-150405")
		d := dialog.NewFileSave(func(writer fyne.URIWriteCloser, err error) {
			if err != nil || writer == nil {
				return
			}
			defer writer.Close()
			if _, werr := io.WriteString(writer, c.logView.ExportText()); werr != nil {
				c.logView.Append(fmt.Sprintf(t.LogSaveFailed, werr.Error()))
				return
			}
			c.logView.Append(fmt.Sprintf(t.LogSaved, writer.URI().Path()))
		}, c.win)
		d.SetFileName("backup-log-" + ts + ".txt")
		d.Show()
	})

	logItem := widget.NewAccordionItem(t.ActivityLog, c.logView.Widget())
	logItem.Open = true
	logAccordion := widget.NewAccordion(logItem)
	logToolbar := container.NewHBox(logFilterSelect, clearLogBtn, saveLogBtn)
	logHeader := container.NewBorder(nil, nil, nil, logToolbar, logAccordion)

	progressStack := container.NewStack(progressBar, infiniteBar)
	progressRow := container.NewBorder(nil, nil, nil, cancelBtn, container.NewVBox(currentFileLabel, progressStack))
	bottomPanel := container.NewVBox(progressRow, widget.NewSeparator(), logHeader)

	split := container.NewHSplit(sidebar.Container, tabs)
	split.SetOffset(0.24)
	mainArea := container.NewBorder(nil, bottomPanel, nil, nil, split)
	root := container.NewBorder(nil, statusBar, nil, nil, mainArea)

	c.uiMu.Lock()
	if c.infiniteBar != nil {
		c.infiniteBar.Stop()
	}
	c.t = t
	c.tabs = tabs
	c.sidebar = sidebar
	c.bt = bt
	c.gt = gt
	c.rt = rt
	c.st = st
	c.progressBar = progressBar
	c.infiniteBar = infiniteBar
	c.currentFileLabel = currentFileLabel
	c.cancelBtn = cancelBtn
	c.statusBarDevice = statusBarDevice
	c.statusBarSpeed = statusBarSpeed
	c.statusBarETA = statusBarETA
	c.statusBarFree = statusBarFree
	c.statusBarWorkers = statusBarWorkers
	c.statusBarProg = statusBarProg
	c.uiMu.Unlock()

	c.win.SetTitle(t.AppTitle)
	c.win.SetContent(root)

	c.stateMu.RLock()
	busy := c.isBusy
	hasFiles := append([]device_pkg.File(nil), c.scannedFiles...)
	c.stateMu.RUnlock()
	c.setActionsEnabled(!busy)

	dest, _ := c.destBinding.Get()
	go c.updateFreeSpace(dest)
	if len(hasFiles) > 0 {
		dateFlt, _ := filter.ParseDateFilter(bt.dateFilterEntry.Text)
		go c.updateStats(hasFiles, backup.FilterOptions{
			IncludeDocs:     bt.includeDocsCheck.Checked,
			ExcludePatterns: bt.excludePatterns(),
			DateFilter:      dateFlt,
		}, dest)
	}
}

func (c *controller) setActionsEnabled(enabled bool) {
	c.uiMu.RLock()
	bt, gt, rt := c.bt, c.gt, c.rt
	c.uiMu.RUnlock()

	fyne.Do(func() {
		var btns []*widget.Button
		if bt != nil {
			btns = append(btns, bt.scanBtn, bt.previewBtn, bt.backupBtn)
		}
		if gt != nil {
			btns = append(btns, gt.galleryBtn)
		}
		if rt != nil {
			btns = append(btns, rt.restoreBtn)
		}
		for _, btn := range btns {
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

func (c *controller) showInfiniteProgress() {
	c.uiMu.RLock()
	pb, inf, lbl := c.progressBar, c.infiniteBar, c.currentFileLabel
	c.uiMu.RUnlock()
	if pb == nil || inf == nil || lbl == nil {
		return
	}
	fyne.Do(func() {
		pb.Hide()
		lbl.SetText("")
		lbl.Hide()
		inf.Show()
		inf.Start()
	})
}

func (c *controller) showDeterminateProgress(maxVal float64) {
	c.uiMu.RLock()
	pb, inf, lbl := c.progressBar, c.infiniteBar, c.currentFileLabel
	c.uiMu.RUnlock()
	if pb == nil || inf == nil || lbl == nil {
		return
	}
	fyne.Do(func() {
		inf.Stop()
		inf.Hide()
		pb.SetValue(0)
		pb.Max = maxVal
		pb.Show()
		lbl.SetText("")
		lbl.Hide()
	})
}

func (c *controller) hideAllProgress() {
	c.uiMu.RLock()
	pb, inf, lbl := c.progressBar, c.infiniteBar, c.currentFileLabel
	c.uiMu.RUnlock()
	if pb == nil || inf == nil || lbl == nil {
		return
	}
	fyne.Do(func() {
		inf.Stop()
		inf.Hide()
		pb.Hide()
		lbl.SetText("")
		lbl.Hide()
	})
}

func (c *controller) backgroundOp(action func(ctx context.Context)) {
	c.stateMu.Lock()
	c.isBusy = true
	c.stateMu.Unlock()
	c.setActionsEnabled(false)

	ctx, cancel := context.WithCancel(context.Background())
	c.cancelMu.Lock()
	c.cancelOp = cancel
	c.cancelMu.Unlock()

	c.uiMu.RLock()
	cancelBtn := c.cancelBtn
	c.uiMu.RUnlock()
	fyne.Do(func() { cancelBtn.Show() })

	go func() {
		defer func() {
			c.cancelMu.Lock()
			fn := c.cancelOp
			c.cancelOp = nil
			c.cancelMu.Unlock()
			if fn != nil {
				fn()
			}
			c.stateMu.Lock()
			c.isBusy = false
			c.stateMu.Unlock()
			c.uiMu.RLock()
			cb := c.cancelBtn
			c.uiMu.RUnlock()
			fyne.Do(func() { cb.Hide() })
			c.setActionsEnabled(true)
		}()
		action(ctx)
	}()
}

func (c *controller) refreshDevices() {
	c.stateMu.RLock()
	cl := c.client
	c.stateMu.RUnlock()
	if cl == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	devices, err := cl.DevicesContext(ctx)

	c.uiMu.RLock()
	sb := c.sidebar
	t := c.t
	c.uiMu.RUnlock()
	if sb == nil {
		return
	}
	sb.UpdateDevices(devices, err, cl, t, c.logView.Append)
}

func (c *controller) updateFreeSpace(destPath string) {
	free, err := platform.DiskFreeGB(destPath)
	c.uiMu.RLock()
	lbl := c.statusBarFree
	t := c.t
	c.uiMu.RUnlock()
	if lbl == nil {
		return
	}

	fyne.Do(func() {
		if err != nil {
			lbl.SetText(t.StatusFreeErr)
		} else {
			lbl.SetText(fmt.Sprintf(t.StatusFreeGB, free))
		}
	})
}

func (c *controller) updateStats(files []device_pkg.File, flt backup.FilterOptions, destRoot string) {
	st := backup.NewEngine(nil).ComputeStats(files, flt, destRoot)
	c.uiMu.RLock()
	bt := c.bt
	t := c.t
	c.uiMu.RUnlock()
	if bt == nil {
		return
	}

	fyne.Do(func() {
		bt.statsNewText.Text = fmt.Sprintf(t.StatsNew, st.NewCount)
		bt.statsNewText.Refresh()
		bt.statsSkipText.Text = fmt.Sprintf(t.StatsSkipped, st.SkipCount)
		bt.statsSkipText.Refresh()
		bt.statsMBText.Text = fmt.Sprintf(t.StatsMB, float64(st.PendingBytes)/1e6)
		bt.statsMBText.Refresh()
	})
}

func (c *controller) runScan() {
	c.stateMu.RLock()
	cl := c.client
	c.stateMu.RUnlock()

	c.uiMu.RLock()
	bt, t := c.bt, c.t
	c.uiMu.RUnlock()

	if cl == nil {
		dialog.ShowError(errors.New(t.ADBNotInitialized), c.win)
		return
	}
	sources := filter.SplitSources(bt.sourceEntry.Text)
	if len(sources) == 0 {
		sources = []string{"/sdcard/DCIM"}
	}
	includeDocs := bt.includeDocsCheck.Checked
	exclPatterns := bt.excludePatterns()
	dateFlt, _ := filter.ParseDateFilter(bt.dateFilterEntry.Text)
	destRoot, _ := c.destBinding.Get()

	c.logView.Append(t.Scanning + " " + strings.Join(sources, ", ") + "...")
	c.showInfiniteProgress()

	c.backgroundOp(func(ctx context.Context) {
		result, err := backup.NewEngine(cl).Scan(ctx, sources)
		if err != nil {
			c.logView.Append(t.ScanFailed + ": " + err.Error())
			c.hideAllProgress()
			return
		}
		c.stateMu.Lock()
		c.scannedFiles = result
		c.stateMu.Unlock()
		c.logView.Append(fmt.Sprintf(t.FoundFiles, len(result)))
		c.hideAllProgress()

		go c.updateFreeSpace(destRoot)
		go c.updateStats(result, backup.FilterOptions{
			IncludeDocs:     includeDocs,
			ExcludePatterns: exclPatterns,
			DateFilter:      dateFlt,
		}, destRoot)
	})
}

func (c *controller) runPreview() {
	c.stateMu.RLock()
	localFiles := append([]device_pkg.File(nil), c.scannedFiles...)
	c.stateMu.RUnlock()

	c.uiMu.RLock()
	bt, t := c.bt, c.t
	c.uiMu.RUnlock()

	if len(localFiles) == 0 {
		dialog.ShowInformation(t.InfoTitle, t.ScanFirst, c.win)
		return
	}
	dateFlt, dateErr := filter.ParseDateFilter(bt.dateFilterEntry.Text)
	if dateErr != nil {
		dialog.ShowInformation(t.InfoTitle, t.DateFilterErr, c.win)
		return
	}
	destRoot, _ := c.destBinding.Get()
	res := backup.NewEngine(nil).DryRun(localFiles, backup.FilterOptions{
		IncludeDocs:     bt.includeDocsCheck.Checked,
		ExcludePatterns: bt.excludePatterns(),
		DateFilter:      dateFlt,
	}, destRoot)

	showDryRunDialog(t, res, c.win)
}

func (c *controller) runBackup() {
	c.stateMu.RLock()
	localFiles := append([]device_pkg.File(nil), c.scannedFiles...)
	cl := c.client
	c.stateMu.RUnlock()

	c.uiMu.RLock()
	bt, st, t := c.bt, c.st, c.t
	c.uiMu.RUnlock()

	if cl == nil {
		dialog.ShowError(errors.New(t.ADBNotInitialized), c.win)
		return
	}
	if len(localFiles) == 0 {
		dialog.ShowInformation(t.InfoTitle, t.ScanFirst, c.win)
		return
	}
	dateFlt, dateErr := filter.ParseDateFilter(bt.dateFilterEntry.Text)
	if dateErr != nil {
		dialog.ShowInformation(t.InfoTitle, t.DateFilterErr, c.win)
		return
	}

	sourceText := bt.sourceEntry.Text
	destRoot, _ := c.destBinding.Get()
	workers := int(st.workersSlider.Value)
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
				c.logView.Append(t.Resuming)
			}
			c.logView.Append(t.StartingBackup)
			c.showDeterminateProgress(float64(max(1, len(localFiles))))

			c.backgroundOp(func(ctx context.Context) {
				sum := backup.NewEngine(cl).RunBackup(ctx, localFiles, backup.BackupOptions{
					DestRoot:    destRoot,
					Workers:     workers,
					IncludeDocs: includeDocs,
					VerifyFiles: verifyFiles,
					Resume:      resume,
					Filter:      fltOpts,
				}, backup.Hooks{
					Log: c.logView.Append,
					Progress: func(p backup.ProgressUpdate) {
						c.uiMu.RLock()
						pb, lbl, progLbl := c.progressBar, c.currentFileLabel, c.statusBarProg
						c.uiMu.RUnlock()
						fyne.Do(func() {
							pb.Max = float64(max(1, p.Total))
							pb.SetValue(float64(p.Processed))
							progLbl.SetText(fmt.Sprintf(t.StatusFiles, p.Processed, p.Total))
							if p.CurrentFile != "" {
								lbl.SetText(fmt.Sprintf(t.CurrentFilePrefix, p.CurrentFile))
								lbl.Show()
							}
						})
					},
					Speed: func(s backup.SpeedUpdate) {
						c.uiMu.RLock()
						spLbl, etaLbl := c.statusBarSpeed, c.statusBarETA
						c.uiMu.RUnlock()
						fyne.Do(func() {
							if s.MBPerSec > 0 {
								spLbl.SetText(fmt.Sprintf(t.StatusSpeed, s.MBPerSec))
							}
							if s.HasETA {
								etaLbl.SetText(fmt.Sprintf(t.StatusETA, formatETA(s.ETASeconds)))
							} else if s.Calculating {
								etaLbl.SetText(t.StatusETACalc)
							}
						})
					},
				})

				if sum.Cancelled {
					c.logView.Append(t.BackupCancelled)
				} else {
					c.logView.Append(fmt.Sprintf(t.Finished, sum.Succeeded+sum.Skipped, sum.Failures))
				}
				if sum.ManifestErr != nil {
					c.logView.Append(t.ManifestSaveFail + ": " + sum.ManifestErr.Error())
				} else {
					c.logView.Append(t.ManifestSaved)
				}

				c.stateMu.Lock()
				c.postOpDestRoot = destRoot
				c.stateMu.Unlock()

				c.hideAllProgress()
				c.uiMu.RLock()
				spLbl, etaLbl, progLbl, postRow, rtRef := c.statusBarSpeed, c.statusBarETA, c.statusBarProg, c.bt.postOpRow, c.rt
				c.uiMu.RUnlock()
				fyne.Do(func() {
					spLbl.SetText("")
					etaLbl.SetText("")
					progLbl.SetText("")
					postRow.Show()
				})

				go c.updateFreeSpace(destRoot)
				go c.updateStats(localFiles, fltOpts, destRoot)
				if rtRef != nil {
					go rtRef.RefreshSummary()
				}

				if !sum.Cancelled {
					c.app.SendNotification(&fyne.Notification{
						Title:   t.NotifyTitle,
						Content: fmt.Sprintf(t.NotifyBackup, sum.Succeeded),
					})
				}

				prefs := c.app.Preferences()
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
				func(resume bool) { launch(resume) }, c.win,
			).Show()
		} else {
			launch(false)
		}
	}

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
					}, c.win,
				).Show()
				return
			}
		}
	}
	runWithResumePrompt()
}

func (c *controller) runGallery() {
	c.uiMu.RLock()
	gt, t := c.gt, c.t
	c.uiMu.RUnlock()

	dest, _ := c.destBinding.Get()
	openWhenDone := gt.openInBrowserCheck.Checked
	c.logView.Append(t.GeneratingGallery)
	c.showDeterminateProgress(1)

	c.backgroundOp(func(ctx context.Context) {
		count, err := gallery.NewGenerator().GenerateContext(ctx, dest, func(current, total int) {
			c.uiMu.RLock()
			pb := c.progressBar
			c.uiMu.RUnlock()
			fyne.Do(func() {
				pb.Max = float64(max(1, total))
				pb.SetValue(float64(current))
			})
		})
		if err != nil {
			if errors.Is(err, context.Canceled) {
				c.logView.Append(t.GalleryCancelled)
			} else if count > 0 {
				c.logView.Append(fmt.Sprintf(t.GalleryIncomplete, count, err.Error()))
			} else {
				c.logView.Append(t.GalleryError + ": " + err.Error())
			}
		} else if count == 0 {
			c.logView.Append(t.NoMediaFiles)
		} else {
			c.logView.Append(fmt.Sprintf(t.GalleryCreated, count))
			if openWhenDone {
				_ = platform.OpenPath(filepath.Join(dest, "index.html"))
			}
			c.stateMu.Lock()
			c.postOpDestRoot = dest
			c.stateMu.Unlock()
			c.uiMu.RLock()
			postRow := c.bt.postOpRow
			c.uiMu.RUnlock()
			fyne.Do(func() { postRow.Show() })
			c.app.SendNotification(&fyne.Notification{
				Title:   t.NotifyTitle,
				Content: fmt.Sprintf(t.NotifyGallery, count),
			})
		}
		c.hideAllProgress()
	})
}

func (c *controller) runRestore() {
	c.stateMu.RLock()
	cl := c.client
	c.stateMu.RUnlock()

	c.uiMu.RLock()
	st, t := c.st, c.t
	c.uiMu.RUnlock()

	if cl == nil {
		dialog.ShowError(errors.New(t.ADBNotInitialized), c.win)
		return
	}
	destRoot, _ := c.destBinding.Get()
	workers := int(st.workersSlider.Value)

	m, err := manifest.Load(destRoot)
	if err != nil {
		const defaultRestorePath = "/sdcard/Restored"
		dialog.NewCustomConfirm(
			t.ConfirmRestore, t.RestoreNow, t.Cancel,
			widget.NewLabel(fmt.Sprintf(t.NoManifestMsg, defaultRestorePath)),
			func(confirmed bool) {
				if !confirmed {
					c.logView.Append(t.RestoreCancelled)
					return
				}
				c.logView.Append(t.RestoringTo + " " + defaultRestorePath + "...")
				c.showInfiniteProgress()
				c.backgroundOp(func(ctx context.Context) {
					sum := backup.NewEngine(cl).RunRestore(ctx, backup.RestoreOptions{
						DestRoot:          destRoot,
						DefaultRemotePath: defaultRestorePath,
						Workers:           workers,
					}, backup.Hooks{Log: c.logView.Append})
					if sum.Cancelled {
						c.logView.Append(t.RestoreCancelled)
					} else if sum.Err != nil {
						c.logView.Append(t.RestoreFailed + ": " + sum.Err.Error())
					} else {
						c.logView.Append(fmt.Sprintf(t.RestoreComplete, sum.Succeeded, sum.Failures) + " " + defaultRestorePath)
					}
					c.hideAllProgress()
				})
			}, c.win).Show()
		return
	}

	dialog.NewCustomConfirm(
		t.ConfirmRestore, t.RestoreToOriginal, t.Cancel,
		widget.NewLabel(fmt.Sprintf(t.ManifestFoundMsg, m.EntryCount())),
		func(confirmed bool) {
			if !confirmed {
				c.logView.Append(t.RestoreCancelled)
				return
			}
			c.logView.Append(t.RestoringToOriginal)
			c.showDeterminateProgress(float64(max(1, m.EntryCount())))
			c.backgroundOp(func(ctx context.Context) {
				sum := backup.NewEngine(cl).RunRestore(ctx, backup.RestoreOptions{
					DestRoot: destRoot,
					Workers:  workers,
				}, backup.Hooks{
					Log: c.logView.Append,
					Progress: func(p backup.ProgressUpdate) {
						c.uiMu.RLock()
						pb, lbl := c.progressBar, c.currentFileLabel
						c.uiMu.RUnlock()
						fyne.Do(func() {
							pb.Max = float64(max(1, p.Total))
							pb.SetValue(float64(p.Processed))
							if p.CurrentFile != "" {
								lbl.SetText(fmt.Sprintf(t.CurrentFilePrefix, p.CurrentFile))
								lbl.Show()
							}
						})
					},
				})
				if sum.Cancelled {
					c.logView.Append(t.RestoreCancelled)
				} else {
					c.logView.Append(fmt.Sprintf(t.RestoreComplete, sum.Succeeded, sum.Failures))
				}
				c.hideAllProgress()
			})
		}, c.win).Show()
}

func (c *controller) openDestFolder() {
	c.stateMu.RLock()
	dir := c.postOpDestRoot
	c.stateMu.RUnlock()
	if dir == "" {
		dir, _ = c.destBinding.Get()
	}
	_ = platform.OpenPath(dir)
}

func (c *controller) openDestGallery() {
	c.stateMu.RLock()
	dir := c.postOpDestRoot
	c.stateMu.RUnlock()
	if dir == "" {
		dir, _ = c.destBinding.Get()
	}
	_ = platform.OpenPath(filepath.Join(dir, "index.html"))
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
