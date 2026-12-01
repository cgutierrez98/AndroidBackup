package ui

import (
	"AndroidSafeLocal/internal/i18n"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/data/binding"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type galleryTabWidgets struct {
	content            fyne.CanvasObject
	openInBrowserCheck *widget.Check
	galleryBtn         *widget.Button
}

func buildGalleryTab(
	a fyne.App,
	w fyne.Window,
	t i18n.Strings,
	destBinding binding.String,
	onGenerate func(),
) *galleryTabWidgets {
	destEntry := widget.NewEntryWithData(destBinding)
	destRow := newFolderBrowseRow(destEntry, destBinding, t.BrowseFolder, w)

	openInBrowserCheck := widget.NewCheck(t.OpenInBrowser, func(checked bool) {
		a.Preferences().SetBool("openInBrowser", checked)
	})
	openInBrowserCheck.SetChecked(a.Preferences().BoolWithFallback("openInBrowser", false))

	galleryBtn := widget.NewButtonWithIcon(t.GenerateGallery, theme.MediaPhotoIcon(), onGenerate)
	galleryBtn.Importance = widget.HighImportance

	card := widget.NewCard(t.GenerateGallery, "", container.NewVBox(
		widget.NewLabelWithStyle(t.DestPath, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		destRow,
		openInBrowserCheck,
		galleryBtn,
	))

	return &galleryTabWidgets{
		content:            container.NewVBox(card),
		openInBrowserCheck: openInBrowserCheck,
		galleryBtn:         galleryBtn,
	}
}
