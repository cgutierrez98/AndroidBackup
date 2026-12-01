package ui

import (
	"AndroidSafeLocal/internal/backup"
	"AndroidSafeLocal/internal/i18n"
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

func showDryRunDialog(t i18n.Strings, res backup.DryRunResult, w fyne.Window) {
	header := widget.NewLabelWithStyle(
		fmt.Sprintf(t.DryRunHeader, len(res.Items), float64(res.TotalBytes)/1e6, res.SkipCount),
		fyne.TextAlignLeading,
		fyne.TextStyle{Bold: true},
	)

	if len(res.Items) == 0 {
		dialog.ShowInformation(t.DryRunTitle, t.DryRunEmpty, w)
		return
	}

	filtered := append([]backup.DryRunItem(nil), res.Items...)

	table := widget.NewTableWithHeaders(
		func() (int, int) {
			return len(filtered), 3
		},
		func() fyne.CanvasObject {
			lbl := widget.NewLabel("")
			lbl.Truncation = fyne.TextTruncateEllipsis
			return lbl
		},
		func(id widget.TableCellID, obj fyne.CanvasObject) {
			lbl := obj.(*widget.Label)
			if id.Row < 0 || id.Row >= len(filtered) {
				lbl.SetText("")
				return
			}
			it := filtered[id.Row]
			switch id.Col {
			case 0:
				lbl.SetText(it.Name)
			case 1:
				lbl.SetText(fmt.Sprintf("%.1f MB", float64(it.Size)/1e6))
			case 2:
				lbl.SetText(it.SourcePath)
			}
		},
	)
	table.ShowHeaderColumn = false
	table.ShowHeaderRow = true
	table.CreateHeader = func() fyne.CanvasObject {
		return widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	}
	table.UpdateHeader = func(id widget.TableCellID, obj fyne.CanvasObject) {
		lbl := obj.(*widget.Label)
		switch id.Col {
		case 0:
			lbl.SetText(t.ColFile)
		case 1:
			lbl.SetText(t.ColSize)
		case 2:
			lbl.SetText(t.ColPath)
		}
	}
	table.SetColumnWidth(0, 220)
	table.SetColumnWidth(1, 90)
	table.SetColumnWidth(2, 330)

	searchEntry := widget.NewEntry()
	searchEntry.SetPlaceHolder(t.DryRunSearch)
	searchEntry.OnChanged = func(q string) {
		q = strings.ToLower(strings.TrimSpace(q))
		if q == "" {
			filtered = append([]backup.DryRunItem(nil), res.Items...)
		} else {
			filtered = filtered[:0]
			for _, it := range res.Items {
				if strings.Contains(strings.ToLower(it.Name), q) ||
					strings.Contains(strings.ToLower(it.SourcePath), q) {
					filtered = append(filtered, it)
				}
			}
		}
		table.Refresh()
		table.ScrollToTop()
	}

	body := container.NewBorder(
		container.NewVBox(header, searchEntry),
		nil, nil, nil,
		table,
	)

	d := dialog.NewCustom(t.DryRunTitle, t.Cancel, body, w)
	d.Resize(fyne.NewSize(700, 500))
	d.Show()
}
