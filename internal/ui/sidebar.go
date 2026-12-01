package ui

import (
	"AndroidSafeLocal/internal/adb"
	"AndroidSafeLocal/internal/i18n"
	"fmt"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Sidebar manages the left-hand device status and multi-device selector panel.
type Sidebar struct {
	Card            *widget.Card
	Container       *fyne.Container
	statusLabel     *widget.Label
	deviceSelect    *widget.Select
	statusBarDevice *widget.Label
	mu              sync.Mutex
	serialByLabel   map[string]string
	deviceByLabel   map[string]adb.Device
	lastLoggedKey   string
}

// NewSidebar builds the device status sidebar and wires device selection callbacks.
func NewSidebar(t i18n.Strings, statusBarDevice *widget.Label, getClient func() *adb.Client, onRefresh func(), onLog func(string)) *Sidebar {
	sb := &Sidebar{
		statusBarDevice: statusBarDevice,
		serialByLabel:   make(map[string]string),
		deviceByLabel:   make(map[string]adb.Device),
	}

	sb.statusLabel = widget.NewLabel(t.CheckingConn)
	sb.statusLabel.Wrapping = fyne.TextWrapWord

	sb.deviceSelect = widget.NewSelect(nil, func(selected string) {
		if selected == "" {
			return
		}
		sb.mu.Lock()
		serial := sb.serialByLabel[selected]
		dev := sb.deviceByLabel[selected]
		sb.mu.Unlock()

		if c := getClient(); c != nil {
			c.SetSerial(serial)
		}
		sb.applyDeviceStatus(dev, t, onLog)
	})
	sb.deviceSelect.PlaceHolder = t.DeviceSelectLabel

	refreshBtn := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() {
		if onRefresh != nil {
			go onRefresh()
		}
	})

	deviceIcon := widget.NewIcon(theme.ComputerIcon())
	sb.Card = widget.NewCard(t.DeviceStatus, "", container.NewVBox(
		container.NewHBox(deviceIcon, widget.NewLabel(t.AndroidDevice)),
		sb.statusLabel,
		widget.NewLabelWithStyle(t.DeviceSelectLabel, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewBorder(nil, nil, nil, refreshBtn, sb.deviceSelect),
	))
	sb.Container = container.NewVBox(sb.Card, widget.NewSeparator())
	return sb
}

func (sb *Sidebar) applyDeviceStatus(d adb.Device, t i18n.Strings, onLog func(string)) {
	model := d.Model
	if model == "" {
		model = d.Serial
	}
	var labelText, barText string
	switch d.State {
	case "device":
		labelText = fmt.Sprintf("%s:\n%s\n%s", t.Connected, model, d.Serial)
		barText = fmt.Sprintf("●  %s (%s)", model, d.Serial)
	case "unauthorized":
		labelText = fmt.Sprintf("%s\n(%s)", t.DeviceUnauthorized, d.Serial)
		barText = fmt.Sprintf("⚠  %s (unauthorized)", d.Serial)
	case "offline":
		labelText = fmt.Sprintf("%s\n(%s)", t.DeviceOffline, d.Serial)
		barText = fmt.Sprintf("○  %s (offline)", d.Serial)
	default:
		labelText = fmt.Sprintf("%s (%s)\n%s", model, d.State, d.Serial)
		barText = fmt.Sprintf("○  %s (%s)", d.Serial, d.State)
	}

	sb.mu.Lock()
	logKey := d.Serial + "|" + d.State
	shouldLog := sb.lastLoggedKey != logKey && d.State == "device"
	if shouldLog {
		sb.lastLoggedKey = logKey
	}
	sb.mu.Unlock()

	if shouldLog && onLog != nil {
		onLog(t.DeviceConnected + ": " + d.Serial)
	}

	fyne.Do(func() {
		sb.statusLabel.SetText(labelText)
		sb.statusBarDevice.SetText(barText)
	})
}

// SetADBNotFound updates UI status when adb is unavailable in PATH.
func (sb *Sidebar) SetADBNotFound(t i18n.Strings) {
	fyne.Do(func() {
		sb.statusLabel.SetText(t.ADBNotFound)
		sb.statusBarDevice.SetText("✕  " + t.ADBNotFound)
	})
}

// UpdateDevices updates the device dropdown and status labels safely from any goroutine.
func (sb *Sidebar) UpdateDevices(devices []adb.Device, err error, client *adb.Client, t i18n.Strings, onLog func(string)) {
	if err != nil || len(devices) == 0 {
		if client != nil {
			client.SetSerial("")
		}
		sb.mu.Lock()
		sb.serialByLabel = make(map[string]string)
		sb.deviceByLabel = make(map[string]adb.Device)
		sb.lastLoggedKey = ""
		sb.mu.Unlock()

		fyne.Do(func() {
			sb.statusLabel.SetText(t.NoDevice)
			sb.statusBarDevice.SetText("○  " + t.NoDevice)
			sb.deviceSelect.Options = nil
			sb.deviceSelect.ClearSelected()
			sb.deviceSelect.Refresh()
		})
		return
	}

	newSerials := make(map[string]string, len(devices))
	newDevices := make(map[string]adb.Device, len(devices))
	options := make([]string, len(devices))
	for i, d := range devices {
		label := d.Serial
		if d.Model != "" {
			label = fmt.Sprintf("%s (%s)", d.Model, d.Serial)
		}
		if d.State != "" && d.State != "device" {
			label = fmt.Sprintf("%s [%s]", label, d.State)
		}
		options[i] = label
		newSerials[label] = d.Serial
		newDevices[label] = d
	}

	sb.mu.Lock()
	sb.serialByLabel = newSerials
	sb.deviceByLabel = newDevices
	sb.mu.Unlock()

	currentSerial := ""
	if client != nil {
		currentSerial = client.Serial()
	}

	var matchedLabel string
	var matchedDev adb.Device
	for _, label := range options {
		if newSerials[label] == currentSerial {
			matchedLabel = label
			matchedDev = newDevices[label]
			break
		}
	}

	if matchedLabel == "" {
		// Prefer first authorized ("device") device if available.
		bestIdx := 0
		for i, d := range devices {
			if d.State == "device" {
				bestIdx = i
				break
			}
		}
		matchedLabel = options[bestIdx]
		matchedDev = devices[bestIdx]
		if client != nil {
			client.SetSerial(matchedDev.Serial)
		}
	}

	fyne.Do(func() {
		sb.deviceSelect.Options = options
		if sb.deviceSelect.Selected != matchedLabel {
			sb.deviceSelect.SetSelected(matchedLabel)
		}
		sb.deviceSelect.Refresh()
	})
	sb.applyDeviceStatus(matchedDev, t, onLog)
}
