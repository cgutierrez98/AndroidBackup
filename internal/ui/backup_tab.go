package ui

import (
	"AndroidSafeLocal/internal/adb"
	"AndroidSafeLocal/internal/filter"
	"AndroidSafeLocal/internal/i18n"
	"AndroidSafeLocal/internal/profiles"
	"context"
	"errors"
	"fmt"
	"image/color"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/data/binding"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type backupTabWidgets struct {
	content            fyne.CanvasObject
	sourceEntry        *widget.Entry
	destEntry          *widget.Entry
	includeDocsCheck   *widget.Check
	verifyCheck        *widget.Check
	dateFilterEntry    *widget.Entry
	presetChecks       map[string]*widget.Check
	excludeCustomEntry *widget.Entry
	profileSelect      *widget.Select

	scanBtn             *widget.Button
	previewBtn          *widget.Button
	backupBtn           *widget.Button
	statsNewText        *canvas.Text
	statsSkipText       *canvas.Text
	statsMBText         *canvas.Text
	postOpRow           *fyne.Container
	postOpOpenFolderBtn *widget.Button
	postOpOpenGallBtn   *widget.Button
}

func newFolderBrowseRow(entry *widget.Entry, destBinding binding.String, browseLabel string, w fyne.Window) *fyne.Container {
	browseBtn := widget.NewButtonWithIcon(browseLabel, theme.FolderOpenIcon(), func() {
		dialog.ShowFolderOpen(func(lu fyne.ListableURI, err error) {
			if err != nil || lu == nil {
				return
			}
			_ = destBinding.Set(lu.Path())
		}, w)
	})
	return container.NewBorder(nil, nil, nil, browseBtn, entry)
}

func buildBackupTab(
	a fyne.App,
	w fyne.Window,
	t i18n.Strings,
	destBinding binding.String,
	openInBrowserCheck *widget.Check,
	profStore *profiles.Store,
	logAppend func(string),
	getClient func() *adb.Client,
	getWorkers func() int,
	setWorkers func(int),
	onScan func(),
	onPreview func(),
	onBackup func(),
	onOpenFolder func(),
	onOpenGallery func(),
) *backupTabWidgets {
	prefs := a.Preferences()
	bt := &backupTabWidgets{
		presetChecks: make(map[string]*widget.Check, len(filter.ExcludePresets)),
	}

	bt.sourceEntry = widget.NewEntry()
	bt.sourceEntry.SetPlaceHolder(t.SourceHint)
	bt.sourceEntry.SetText(prefs.StringWithFallback("source", "/sdcard/DCIM"))

	sourceSelect := widget.NewSelect([]string{
		"/sdcard",
		"/sdcard/DCIM",
		"/sdcard/Download",
		"/sdcard/Downloads",
		"/sdcard/Pictures",
		"/sdcard/Music",
		"/sdcard/Movies",
		"/sdcard/Podcasts",
		"/sdcard/WhatsApp/Media",
		"/sdcard/Telegram",
		"/sdcard/Signal",
		"/sdcard/Instagram",
		"/storage/emulated/0",
		"/storage/emulated/0/DCIM",
		"/storage/emulated/0/Pictures",
		"/storage/emulated/0/Downloads",
		"/storage/sdcard1",
		"/storage/sdcard1/DCIM",
	}, nil)
	sourceSelect.PlaceHolder = t.QuickSelect

	appendSource := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		existing := filter.SplitSources(bt.sourceEntry.Text)
		for _, ex := range existing {
			if ex == p {
				return
			}
		}
		existing = append(existing, p)
		bt.sourceEntry.SetText(strings.Join(existing, ", "))
	}

	addSourceBtn := widget.NewButtonWithIcon(t.AddFolder, theme.ContentAddIcon(), func() {
		if sourceSelect.Selected != "" {
			appendSource(sourceSelect.Selected)
		}
	})

	deviceFoldersBtn := widget.NewButtonWithIcon(t.BrowseDevice, theme.FolderOpenIcon(), func() {
		c := getClient()
		if c == nil {
			dialog.ShowError(errors.New(t.ADBNotInitialized), w)
			return
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			dirs, err := c.ListDirsContext(ctx, "/sdcard")
			fyne.Do(func() {
				if err != nil {
					dialog.ShowError(err, w)
					return
				}
				if len(dirs) == 0 {
					dialog.ShowInformation(t.SelectDeviceFolders, t.NoDeviceFolders, w)
					return
				}
				cg := widget.NewCheckGroup(dirs, nil)
				current := filter.SplitSources(bt.sourceEntry.Text)
				currentSet := make(map[string]bool, len(current))
				for _, s := range current {
					currentSet[s] = true
				}
				var preselected []string
				for _, d := range dirs {
					if currentSet[d] {
						preselected = append(preselected, d)
					}
				}
				cg.Selected = preselected

				d := dialog.NewCustomConfirm(
					t.SelectDeviceFolders, t.Apply, t.Cancel,
					container.NewVScroll(cg),
					func(ok bool) {
						if !ok {
							return
						}
						if len(cg.Selected) > 0 {
							bt.sourceEntry.SetText(strings.Join(cg.Selected, ", "))
						}
					}, w,
				)
				d.Resize(fyne.NewSize(460, 420))
				d.Show()
			})
		}()
	})

	bt.destEntry = widget.NewEntryWithData(destBinding)
	destRow := newFolderBrowseRow(bt.destEntry, destBinding, t.BrowseFolder, w)

	bt.includeDocsCheck = widget.NewCheck(t.IncludeDocs, nil)
	bt.includeDocsCheck.SetChecked(prefs.BoolWithFallback("includeDocs", false))

	bt.verifyCheck = widget.NewCheck(t.VerifyFiles, nil)
	bt.verifyCheck.SetChecked(prefs.BoolWithFallback("verifyFiles", false))

	bt.dateFilterEntry = widget.NewEntry()
	bt.dateFilterEntry.SetPlaceHolder(t.DateFilterHint)
	bt.dateFilterEntry.SetText(prefs.StringWithFallback("dateFilter", ""))

	// Exclusion presets in a compact 2-column grid
	savedSet := make(map[string]bool)
	if saved := prefs.StringWithFallback("excludePresetsSel", ""); saved != "" {
		for _, id := range filter.NormalizePresetIDs(strings.Split(saved, "|")) {
			savedSet[id] = true
		}
	}
	presetGrid := container.NewGridWithColumns(2)
	for _, p := range filter.ExcludePresets {
		chk := widget.NewCheck(i18n.PresetLabel(t, p.ID), nil)
		chk.SetChecked(savedSet[p.ID])
		bt.presetChecks[p.ID] = chk
		presetGrid.Add(chk)
	}

	bt.excludeCustomEntry = widget.NewEntry()
	bt.excludeCustomEntry.SetPlaceHolder(t.ExcludePlaceholder)
	bt.excludeCustomEntry.SetText(prefs.StringWithFallback("excludeCustom", ""))

	exclAccordion := widget.NewAccordion(
		widget.NewAccordionItem(t.ExcludeLabel, container.NewVBox(
			widget.NewLabelWithStyle(t.ExcludePresets, fyne.TextAlignLeading, fyne.TextStyle{Italic: true}),
			presetGrid,
			widget.NewLabelWithStyle(t.ExcludeCustom, fyne.TextAlignLeading, fyne.TextStyle{Italic: true}),
			bt.excludeCustomEntry,
		)),
	)

	// Profiles quick bar
	bt.profileSelect = widget.NewSelect(profStore.Names(), nil)
	bt.profileSelect.PlaceHolder = t.ProfileLabel
	if len(bt.profileSelect.Options) > 0 {
		bt.profileSelect.SetSelected(bt.profileSelect.Options[0])
	}

	applyProfile := func(p profiles.Profile) {
		bt.sourceEntry.SetText(p.Src)
		_ = destBinding.Set(p.Dst)
		if p.Workers > 0 && setWorkers != nil {
			setWorkers(p.Workers)
		}
		bt.includeDocsCheck.SetChecked(p.Docs)
		bt.verifyCheck.SetChecked(p.VerifyFiles)
		openInBrowserCheck.SetChecked(p.OpenInBrowser)
		bt.dateFilterEntry.SetText(p.DateFilter)

		selectedIDs := make(map[string]bool)
		for _, id := range filter.NormalizePresetIDs(p.ExclPresets) {
			selectedIDs[id] = true
		}
		for id, chk := range bt.presetChecks {
			chk.SetChecked(selectedIDs[id])
		}
		bt.excludeCustomEntry.SetText(p.ExclCustom)
	}

	bt.profileSelect.OnChanged = func(name string) {
		if name == "" {
			return
		}
		if p, ok := profStore.Get(name); ok {
			applyProfile(p)
		}
	}

	saveProfileBtn := widget.NewButtonWithIcon(t.ProfileSave, theme.DocumentSaveIcon(), func() {
		nameEntry := widget.NewEntry()
		nameEntry.SetPlaceHolder(t.ProfileNew)
		dialog.NewForm(
			t.ProfileSave, t.ProfileSave, t.Cancel,
			[]*widget.FormItem{widget.NewFormItem(t.ProfileNew, nameEntry)},
			func(ok bool) {
				name := strings.TrimSpace(nameEntry.Text)
				if !ok || name == "" {
					return
				}
				dst, _ := destBinding.Get()
				_ = profStore.Save(profiles.Profile{
					Name:          name,
					Src:           bt.sourceEntry.Text,
					Dst:           dst,
					Workers:       getWorkers(),
					Docs:          bt.includeDocsCheck.Checked,
					VerifyFiles:   bt.verifyCheck.Checked,
					OpenInBrowser: openInBrowserCheck.Checked,
					DateFilter:    bt.dateFilterEntry.Text,
					ExclPresets:   bt.selectedPresetIDs(),
					ExclCustom:    bt.excludeCustomEntry.Text,
				})
				logAppend(t.ProfileSaved)
				bt.RefreshProfiles(profStore, name)
			}, w).Show()
	})

	deleteProfileBtn := widget.NewButtonWithIcon(t.ProfileDelete, theme.DeleteIcon(), func() {
		name := bt.profileSelect.Selected
		if name == "" {
			return
		}
		dialog.NewCustomConfirm(
			t.ProfileDelete, t.ProfileDelete, t.Cancel,
			widget.NewLabel(fmt.Sprintf(t.ProfileConfirmDelete, name)),
			func(confirmed bool) {
				if !confirmed {
					return
				}
				_ = profStore.Delete(name)
				bt.RefreshProfiles(profStore, "")
				logAppend(fmt.Sprintf(t.ProfileDeleted, name))
			}, w,
		).Show()
	})
	deleteProfileBtn.Importance = widget.DangerImportance

	profileRow := container.NewBorder(
		nil, nil,
		widget.NewLabelWithStyle(t.ProfileLabel, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewHBox(saveProfileBtn, deleteProfileBtn),
		bt.profileSelect,
	)

	configCard := widget.NewCard(t.Configuration, "", container.NewVBox(
		profileRow,
		widget.NewSeparator(),
		widget.NewLabelWithStyle(t.SourcePath, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		bt.sourceEntry,
		container.NewBorder(nil, nil, nil, container.NewHBox(addSourceBtn, deviceFoldersBtn), sourceSelect),
		widget.NewLabelWithStyle(t.DestPath, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		destRow,
		widget.NewSeparator(),
		widget.NewLabelWithStyle(t.FileTypes, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewGridWithColumns(2, bt.includeDocsCheck, bt.verifyCheck),
		widget.NewLabelWithStyle(t.DateFilterLabel, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		bt.dateFilterEntry,
		widget.NewSeparator(),
		exclAccordion,
	))

	// Pinned Actions & Stats bar at the bottom of the Backup tab
	bt.scanBtn = widget.NewButtonWithIcon(t.ScanFiles, theme.SearchIcon(), onScan)
	bt.previewBtn = widget.NewButtonWithIcon(t.DryRun, theme.VisibilityIcon(), onPreview)
	bt.backupBtn = widget.NewButtonWithIcon(t.StartBackup, theme.DownloadIcon(), onBackup)
	bt.backupBtn.Importance = widget.HighImportance

	bt.statsNewText = canvas.NewText("", color.RGBA{0xA6, 0xE3, 0xA1, 0xFF})
	bt.statsNewText.TextStyle = fyne.TextStyle{Bold: true}
	bt.statsSkipText = canvas.NewText("", color.RGBA{0x93, 0x99, 0xB2, 0xFF})
	bt.statsMBText = canvas.NewText("", color.RGBA{0x89, 0xB4, 0xFA, 0xFF})
	bt.statsMBText.TextStyle = fyne.TextStyle{Bold: true}
	statsBox := container.NewHBox(bt.statsNewText, widget.NewLabel(" "), bt.statsSkipText, widget.NewLabel(" "), bt.statsMBText)

	bt.postOpOpenFolderBtn = widget.NewButtonWithIcon(t.OpenFolder, theme.FolderOpenIcon(), onOpenFolder)
	bt.postOpOpenGallBtn = widget.NewButtonWithIcon(t.OpenGallery, theme.MediaPhotoIcon(), onOpenGallery)
	bt.postOpRow = container.NewHBox(bt.postOpOpenFolderBtn, bt.postOpOpenGallBtn)
	bt.postOpRow.Hide()

	actionsCard := widget.NewCard("", "", container.NewVBox(
		container.NewGridWithColumns(3, bt.scanBtn, bt.previewBtn, bt.backupBtn),
		container.NewBorder(nil, nil, statsBox, bt.postOpRow),
	))

	bt.content = container.NewBorder(nil, actionsCard, nil, nil, container.NewVScroll(configCard))
	return bt
}

func (bt *backupTabWidgets) RefreshProfiles(profStore *profiles.Store, selectName string) {
	bt.profileSelect.Options = profStore.Names()
	if selectName != "" {
		bt.profileSelect.SetSelected(selectName)
	} else {
		bt.profileSelect.ClearSelected()
	}
	bt.profileSelect.Refresh()
}

func (bt *backupTabWidgets) selectedPresetIDs() []string {
	var ids []string
	for _, p := range filter.ExcludePresets {
		if chk, ok := bt.presetChecks[p.ID]; ok && chk.Checked {
			ids = append(ids, p.ID)
		}
	}
	return ids
}

func (bt *backupTabWidgets) excludePatterns() []string {
	return filter.BuildExcludePatterns(bt.selectedPresetIDs(), bt.excludeCustomEntry.Text)
}
