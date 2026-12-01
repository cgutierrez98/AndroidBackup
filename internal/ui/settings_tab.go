package ui

import (
	"AndroidSafeLocal/internal/i18n"
	"AndroidSafeLocal/internal/profiles"
	"fmt"
	"io"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type settingsTabWidgets struct {
	content       fyne.CanvasObject
	workersSlider *widget.Slider
	workersLabel  *widget.Label
	killADBCheck  *widget.Check
}

func buildSettingsTab(
	a fyne.App,
	w fyne.Window,
	t i18n.Strings,
	profStore *profiles.Store,
	logAppend func(string),
	statusBarWorkers *widget.Label,
	onLanguageChange func(i18n.Language),
	onProfilesImported func(),
) *settingsTabWidgets {
	prefs := a.Preferences()
	st := &settingsTabWidgets{}

	workersVal := prefs.IntWithFallback("workers", 5)
	st.workersLabel = widget.NewLabel(fmt.Sprintf(t.StatusWorkers, workersVal))
	st.workersSlider = widget.NewSlider(1, 10)
	st.workersSlider.Step = 1
	st.workersSlider.SetValue(float64(workersVal))
	st.workersSlider.OnChanged = func(v float64) {
		n := int(v)
		prefs.SetInt("workers", n)
		st.workersLabel.SetText(fmt.Sprintf(t.StatusWorkers, n))
		statusBarWorkers.SetText(fmt.Sprintf(t.StatusWorkers, n))
	}
	statusBarWorkers.SetText(fmt.Sprintf(t.StatusWorkers, workersVal))

	st.killADBCheck = widget.NewCheck(t.KillADBOnExit, func(checked bool) {
		prefs.SetBool("killADBOnExit", checked)
	})
	st.killADBCheck.SetChecked(prefs.BoolWithFallback("killADBOnExit", false))

	currentLangSel := "English"
	if i18n.GetLanguage() == i18n.Spanish {
		currentLangSel = "Español"
	}
	langSelect := widget.NewSelect([]string{"English", "Español"}, nil)
	langSelect.SetSelected(currentLangSel)
	langSelect.OnChanged = func(selected string) {
		if selected == currentLangSel {
			return
		}
		newLang := i18n.English
		if selected == "Español" {
			newLang = i18n.Spanish
		}
		prefs.SetString("language", string(newLang))
		if onLanguageChange != nil {
			onLanguageChange(newLang)
		}
	}

	exportBtn := widget.NewButtonWithIcon(t.ProfileExport, theme.UploadIcon(), func() {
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

	importBtn := widget.NewButtonWithIcon(t.ProfileImport, theme.DownloadIcon(), func() {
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
			logAppend(fmt.Sprintf(t.ProfileImportDone, count))
			if onProfilesImported != nil {
				onProfilesImported()
			}
		}, w)
	})

	card := widget.NewCard(t.TabSettings, "", container.NewVBox(
		container.NewHBox(
			widget.NewLabelWithStyle(t.WorkersLabel, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			st.workersLabel,
		),
		st.workersSlider,
		widget.NewSeparator(),
		st.killADBCheck,
		widget.NewSeparator(),
		widget.NewLabelWithStyle(t.Language, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		langSelect,
		widget.NewSeparator(),
		widget.NewLabelWithStyle(t.ProfileLabel, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewHBox(exportBtn, importBtn),
	))

	st.content = container.NewVScroll(container.NewVBox(card))
	return st
}
