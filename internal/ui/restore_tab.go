package ui

import (
	"AndroidSafeLocal/internal/i18n"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/data/binding"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type restoreTabWidgets struct {
	content    fyne.CanvasObject
	restoreBtn *widget.Button
}

func buildRestoreTab(
	w fyne.Window,
	t i18n.Strings,
	destBinding binding.String,
	onRestore func(),
) *restoreTabWidgets {
	destEntry := widget.NewEntryWithData(destBinding)
	destRow := newFolderBrowseRow(destEntry, destBinding, t.BrowseFolder, w)
	restoreBtn := widget.NewButtonWithIcon(t.Restore, theme.UploadIcon(), onRestore)

	card := widget.NewCard(t.Restore, "", container.NewVBox(
		widget.NewLabelWithStyle(t.DestPath, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		destRow,
		restoreBtn,
	))

	return &restoreTabWidgets{
		content:    container.NewVBox(card),
		restoreBtn: restoreBtn,
	}
}
