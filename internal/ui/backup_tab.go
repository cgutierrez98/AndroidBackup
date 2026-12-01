package ui

import (
	"AndroidSafeLocal/internal/filter"
	"AndroidSafeLocal/internal/i18n"
	"AndroidSafeLocal/internal/profiles"
	"fmt"
	"io"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/data/binding"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type backupTabWidgets struct {
	content             fyne.CanvasObject
	sourceEntry         *widget.Entry
	destEntry           *widget.Entry
	workersSlider       *widget.Slider
	workersLabel        *widget.Label
	includeDocsCheck    *widget.Check
	verifyCheck         *widget.Check
	killADBCheck        *widget.Check
	dateFilterEntry     *widget.Entry
	excludePresetChecks *widget.CheckGroup
	excludeCustomEntry  *widget.Entry
	presetLabelToID     map[string]string
	presetIDToLabel     map[string]string

	scanBtn             *widget.Button
	previewBtn          *widget.Button
	backupBtn           *widget.Button
	statsNewLabel       *widget.Label
	statsSkipLabel      *widget.Label
	statsMBLabel        *widget.Label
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
	statusBarWorkers *widget.Label,
	onScan func(),
	onPreview func(),
	onBackup func(),
	onOpenFolder func(),
	onOpenGallery func(),
) *backupTabWidgets {
	prefs := a.Preferences()
	bt := &backupTabWidgets{
		presetLabelToID: make(map[string]string, len(filter.ExcludePresets)),
		presetIDToLabel: make(map[string]string, len(filter.ExcludePresets)),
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
	}, func(s string) {
		if s != "" {
			bt.sourceEntry.SetText(s)
		}
	})
	sourceSelect.PlaceHolder = t.QuickSelect

	bt.destEntry = widget.NewEntryWithData(destBinding)
	destRow := newFolderBrowseRow(bt.destEntry, destBinding, t.BrowseFolder, w)

	workersVal := prefs.IntWithFallback("workers", 5)
	bt.workersLabel = widget.NewLabel(fmt.Sprintf(t.StatusWorkers, workersVal))
	bt.workersSlider = widget.NewSlider(1, 10)
	bt.workersSlider.Step = 1
	bt.workersSlider.SetValue(float64(workersVal))
	bt.workersSlider.OnChanged = func(v float64) {
		n := int(v)
		bt.workersLabel.SetText(fmt.Sprintf(t.StatusWorkers, n))
		statusBarWorkers.SetText(fmt.Sprintf(t.StatusWorkers, n))
	}
	statusBarWorkers.SetText(fmt.Sprintf(t.StatusWorkers, workersVal))

	bt.includeDocsCheck = widget.NewCheck(t.IncludeDocs, nil)
	bt.includeDocsCheck.SetChecked(prefs.BoolWithFallback("includeDocs", false))

	bt.verifyCheck = widget.NewCheck(t.VerifyFiles, nil)
	bt.verifyCheck.SetChecked(prefs.BoolWithFallback("verifyFiles", false))

	bt.killADBCheck = widget.NewCheck(t.KillADBOnExit, func(checked bool) {
		prefs.SetBool("killADBOnExit", checked)
	})
	bt.killADBCheck.SetChecked(prefs.BoolWithFallback("killADBOnExit", false))

	bt.dateFilterEntry = widget.NewEntry()
	bt.dateFilterEntry.SetPlaceHolder(t.DateFilterHint)
	bt.dateFilterEntry.SetText(prefs.StringWithFallback("dateFilter", ""))

	presetLabels := make([]string, len(filter.ExcludePresets))
	for i, p := range filter.ExcludePresets {
		lbl := i18n.PresetLabel(t, p.ID)
		presetLabels[i] = lbl
		bt.presetLabelToID[lbl] = p.ID
		bt.presetIDToLabel[p.ID] = lbl
	}
	bt.excludePresetChecks = widget.NewCheckGroup(presetLabels, nil)
	bt.excludePresetChecks.Horizontal = false
	if saved := prefs.StringWithFallback("excludePresetsSel", ""); saved != "" {
		ids := filter.NormalizePresetIDs(strings.Split(saved, "|"))
		var selectedLabels []string
		for _, id := range ids {
			if lbl, ok := bt.presetIDToLabel[id]; ok {
				selectedLabels = append(selectedLabels, lbl)
			}
		}
		bt.excludePresetChecks.Selected = selectedLabels
	}

	bt.excludeCustomEntry = widget.NewEntry()
	bt.excludeCustomEntry.SetPlaceHolder(t.ExcludePlaceholder)
	bt.excludeCustomEntry.SetText(prefs.StringWithFallback("excludeCustom", ""))

	// Language selector
	currentLangSel := "English"
	if i18n.GetLanguage() == i18n.Spanish {
		currentLangSel = "Español"
	}
	langSelect := widget.NewSelect([]string{"English", "Español"}, func(selected string) {
		if selected == currentLangSel {
			return
		}
		currentLangSel = selected
		newLang := i18n.English
		if selected == "Español" {
			newLang = i18n.Spanish
		}
		prefs.SetString("language", string(newLang))
		dialog.ShowInformation(t.Language,
			"Please restart the application to apply the new language.\n"+
				"Por favor, reinicia la aplicación para aplicar el nuevo idioma.", w)
	})
	langSelect.SetSelected(currentLangSel)

	// Profiles UI
	profileSelect := widget.NewSelect(profStore.Names(), nil)
	profileSelect.PlaceHolder = t.ProfileLabel
	if len(profileSelect.Options) > 0 {
		profileSelect.SetSelected(profileSelect.Options[0])
	}

	applyProfile := func(p profiles.Profile) {
		bt.sourceEntry.SetText(p.Src)
		_ = destBinding.Set(p.Dst)
		if p.Workers > 0 {
			bt.workersSlider.SetValue(float64(p.Workers))
		}
		bt.includeDocsCheck.SetChecked(p.Docs)
		bt.verifyCheck.SetChecked(p.VerifyFiles)
		openInBrowserCheck.SetChecked(p.OpenInBrowser)
		bt.dateFilterEntry.SetText(p.DateFilter)

		var labels []string
		for _, id := range filter.NormalizePresetIDs(p.ExclPresets) {
			if lbl, ok := bt.presetIDToLabel[id]; ok {
				labels = append(labels, lbl)
			}
		}
		bt.excludePresetChecks.Selected = labels
		bt.excludePresetChecks.Refresh()
		bt.excludeCustomEntry.SetText(p.ExclCustom)
	}

	profileSelect.OnChanged = func(name string) {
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
					Workers:       int(bt.workersSlider.Value),
					Docs:          bt.includeDocsCheck.Checked,
					VerifyFiles:   bt.verifyCheck.Checked,
					OpenInBrowser: openInBrowserCheck.Checked,
					DateFilter:    bt.dateFilterEntry.Text,
					ExclPresets:   bt.selectedPresetIDs(),
					ExclCustom:    bt.excludeCustomEntry.Text,
				})
				logAppend(t.ProfileSaved)
				profileSelect.Options = profStore.Names()
				profileSelect.SetSelected(name)
				profileSelect.Refresh()
			}, w).Show()
	})

	deleteProfileBtn := widget.NewButtonWithIcon(t.ProfileDelete, theme.DeleteIcon(), func() {
		name := profileSelect.Selected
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
				profileSelect.Options = profStore.Names()
				profileSelect.ClearSelected()
				profileSelect.Refresh()
				logAppend(fmt.Sprintf(t.ProfileDeleted, name))
			}, w,
		).Show()
	})

	exportProfilesBtn := widget.NewButtonWithIcon(t.ProfileExport, theme.UploadIcon(), func() {
		dlg := dialog.NewFileSave(func(uc fyne.URIWriteCloser, err error) {
			if err != nil || uc == nil {
				return
			}
			defer uc.Close()
			b, mErr := profStore.ExportJSON()
			if mErr != nil {
				logAppend(fmt.Sprintf(t.ProfileImportErr, mErr.Error()))
				return
			}
			if _, wErr := uc.Write(b); wErr != nil {
				logAppend(fmt.Sprintf(t.ProfileImportErr, wErr.Error()))
				return
			}
			logAppend(fmt.Sprintf(t.ProfileExportDone, uc.URI().Name()))
		}, w)
		dlg.SetFileName("profiles.json")
		dlg.Show()
	})

	importProfilesBtn := widget.NewButtonWithIcon(t.ProfileImport, theme.DownloadIcon(), func() {
		dialog.ShowFileOpen(func(uc fyne.URIReadCloser, err error) {
			if err != nil || uc == nil {
				return
			}
			defer uc.Close()
			data, rErr := io.ReadAll(uc)
			if rErr != nil {
				logAppend(fmt.Sprintf(t.ProfileImportErr, rErr.Error()))
				return
			}
			count, iErr := profStore.ImportJSON(data)
			if iErr != nil {
				logAppend(fmt.Sprintf(t.ProfileImportErr, iErr.Error()))
				return
			}
			profileSelect.Options = profStore.Names()
			profileSelect.Refresh()
			logAppend(fmt.Sprintf(t.ProfileImportDone, count))
		}, w)
	})

	configCard := widget.NewCard(t.Configuration, "", container.NewVBox(
		widget.NewLabelWithStyle(t.SourcePath, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewBorder(nil, nil, nil, sourceSelect, bt.sourceEntry),
		widget.NewLabelWithStyle(t.DestPath, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		destRow,
		widget.NewSeparator(),
		widget.NewLabelWithStyle(t.FileTypes, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		bt.includeDocsCheck,
		bt.verifyCheck,
		bt.killADBCheck,
		widget.NewLabelWithStyle(t.DateFilterLabel, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		bt.dateFilterEntry,
		widget.NewSeparator(),
		widget.NewLabelWithStyle(t.ExcludeLabel, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewLabelWithStyle(t.ExcludePresets, fyne.TextAlignLeading, fyne.TextStyle{Italic: true}),
		bt.excludePresetChecks,
		widget.NewLabelWithStyle(t.ExcludeCustom, fyne.TextAlignLeading, fyne.TextStyle{Italic: true}),
		bt.excludeCustomEntry,
		widget.NewSeparator(),
		container.NewHBox(
			widget.NewLabelWithStyle(t.WorkersLabel, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			bt.workersLabel,
		),
		bt.workersSlider,
		widget.NewSeparator(),
		widget.NewLabelWithStyle(t.Language, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		langSelect,
		widget.NewSeparator(),
		container.NewHBox(
			widget.NewLabelWithStyle(t.ProfileLabel, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			profileSelect,
			saveProfileBtn,
			deleteProfileBtn,
			exportProfilesBtn,
			importProfilesBtn,
		),
	))

	bt.scanBtn = widget.NewButtonWithIcon(t.ScanFiles, theme.SearchIcon(), onScan)
	bt.previewBtn = widget.NewButtonWithIcon(t.DryRun, theme.VisibilityIcon(), onPreview)
	bt.backupBtn = widget.NewButtonWithIcon(t.StartBackup, theme.DownloadIcon(), onBackup)

	bt.statsNewLabel = widget.NewLabel("")
	bt.statsSkipLabel = widget.NewLabel("")
	bt.statsMBLabel = widget.NewLabel("")
	statsBox := container.NewHBox(bt.statsNewLabel, bt.statsSkipLabel, bt.statsMBLabel)

	bt.postOpOpenFolderBtn = widget.NewButtonWithIcon(t.OpenFolder, theme.FolderOpenIcon(), onOpenFolder)
	bt.postOpOpenGallBtn = widget.NewButtonWithIcon(t.OpenGallery, theme.MediaPhotoIcon(), onOpenGallery)
	bt.postOpRow = container.NewHBox(bt.postOpOpenFolderBtn, bt.postOpOpenGallBtn)
	bt.postOpRow.Hide()

	actionsCard := widget.NewCard(t.Actions, "", container.NewVBox(
		container.NewGridWithColumns(3, bt.scanBtn, bt.previewBtn, bt.backupBtn),
		statsBox,
		bt.postOpRow,
	))

	bt.content = container.NewVScroll(container.NewVBox(configCard, actionsCard))
	return bt
}

func (bt *backupTabWidgets) selectedPresetIDs() []string {
	var ids []string
	for _, lbl := range bt.excludePresetChecks.Selected {
		if id, ok := bt.presetLabelToID[lbl]; ok {
			ids = append(ids, id)
		}
	}
	return ids
}

func (bt *backupTabWidgets) excludePatterns() []string {
	return filter.BuildExcludePatterns(bt.selectedPresetIDs(), bt.excludeCustomEntry.Text)
}
