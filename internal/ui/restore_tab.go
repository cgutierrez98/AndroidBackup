package ui

import (
	"AndroidSafeLocal/internal/i18n"
	"AndroidSafeLocal/internal/manifest"
	"fmt"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/data/binding"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type restoreTabWidgets struct {
	content       fyne.CanvasObject
	restoreBtn    *widget.Button
	manifestText  *canvas.Text
	destBinding   binding.String
	translations  i18n.Strings
}

func buildRestoreTab(
	w fyne.Window,
	t i18n.Strings,
	destBinding binding.String,
	onRestore func(),
) *restoreTabWidgets {
	rt := &restoreTabWidgets{
		destBinding:  destBinding,
		translations: t,
	}

	destEntry := widget.NewEntryWithData(destBinding)
	destRow := newFolderBrowseRow(destEntry, destBinding, t.BrowseFolder, w)

	rt.manifestText = canvas.NewText(t.ManifestMissing, color.RGBA{0x93, 0x99, 0xB2, 0xFF})
	rt.manifestText.TextSize = 13

	rt.restoreBtn = widget.NewButtonWithIcon(t.Restore, theme.UploadIcon(), onRestore)
	rt.restoreBtn.Importance = widget.HighImportance

	card := widget.NewCard(t.Restore, "", container.NewVBox(
		widget.NewLabelWithStyle(t.DestPath, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		destRow,
		widget.NewSeparator(),
		rt.manifestText,
		widget.NewSeparator(),
		rt.restoreBtn,
	))

	rt.content = container.NewVBox(card)
	go rt.RefreshSummary()
	return rt
}

// RefreshSummary inspects destBinding for manifest.json and updates the summary label.
func (rt *restoreTabWidgets) RefreshSummary() {
	dest, _ := rt.destBinding.Get()
	if dest == "" {
		return
	}
	m, err := manifest.Load(dest)
	if err != nil {
		fyne.Do(func() {
			rt.manifestText.Text = rt.translations.ManifestMissing
			rt.manifestText.Color = color.RGBA{0xF9, 0xE2, 0xAF, 0xFF}
			rt.manifestText.Refresh()
		})
		return
	}
	entries := m.SnapshotEntries()
	var totalBytes int64
	for _, e := range entries {
		totalBytes += e.Size
	}
	fyne.Do(func() {
		rt.manifestText.Text = fmt.Sprintf(rt.translations.ManifestReady, len(entries), float64(totalBytes)/1e6)
		rt.manifestText.Color = color.RGBA{0xA6, 0xE3, 0xA1, 0xFF}
		rt.manifestText.Refresh()
	})
}
