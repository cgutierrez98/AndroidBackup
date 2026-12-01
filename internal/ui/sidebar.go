package ui

import (
	"AndroidSafeLocal/internal/adb"
	"AndroidSafeLocal/internal/i18n"
	"context"
	"fmt"
	"image/color"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

var (
	dotColorGreen = color.RGBA{0xA6, 0xE3, 0xA1, 0xFF}
	dotColorAmber = color.RGBA{0xF9, 0xE2, 0xAF, 0xFF}
	dotColorRed   = color.RGBA{0xF3, 0x8B, 0xA8, 0xFF}
	dotColorGray  = color.RGBA{0x6C, 0x70, 0x86, 0xFF}
)

// Sidebar manages the left-hand device status, telemetry, and multi-device selector panel.
type Sidebar struct {
	Card            *widget.Card
	Container       *fyne.Container
	statusDot       *canvas.Circle
	statusLabel     *widget.Label
	androidVerLabel *widget.Label
	batteryLabel    *widget.Label
	storageLabel    *widget.Label
	deviceSelect    *widget.Select
	statusBarDevice *widget.Label
	mu              sync.Mutex
	serialByLabel   map[string]string
	deviceByLabel   map[string]adb.Device
	lastLoggedKey   string
	lastInfoSerial  string
}

// NewSidebar builds the device status sidebar with live telemetry and device selector.
func NewSidebar(t i18n.Strings, statusBarDevice *widget.Label, getClient func() *adb.Client, onRefresh func(), onLog func(string)) *Sidebar {
	sb := &Sidebar{
		statusBarDevice: statusBarDevice,
		serialByLabel:   make(map[string]string),
		deviceByLabel:   make(map[string]adb.Device),
	}

	sb.statusDot = canvas.NewCircle(dotColorGray)
	dotWrap := container.NewCenter(container.NewGridWrap(fyne.NewSize(12, 12), sb.statusDot))

	sb.statusLabel = widget.NewLabel(t.CheckingConn)
	sb.statusLabel.Wrapping = fyne.TextWrapWord

	sb.androidVerLabel = widget.NewLabel("")
	sb.batteryLabel = widget.NewLabel("")
	sb.storageLabel = widget.NewLabel("")
	sb.storageLabel.Wrapping = fyne.TextWrapWord
	sb.androidVerLabel.Hide()
	sb.batteryLabel.Hide()
	sb.storageLabel.Hide()

	sb.deviceSelect = widget.NewSelect(nil, func(selected string) {
		if selected == "" {
			return
		}
		sb.mu.Lock()
		serial := sb.serialByLabel[selected]
		dev := sb.deviceByLabel[selected]
		sb.lastInfoSerial = ""
		sb.mu.Unlock()

		c := getClient()
		if c != nil {
			c.SetSerial(serial)
		}
		sb.applyDeviceStatus(dev, c, t, onLog)
	})
	sb.deviceSelect.PlaceHolder = t.DeviceSelectLabel

	refreshBtn := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), func() {
		sb.mu.Lock()
		sb.lastInfoSerial = ""
		sb.mu.Unlock()
		if onRefresh != nil {
			go onRefresh()
		}
	})

	sb.Card = widget.NewCard(t.DeviceStatus, "", container.NewVBox(
		container.NewHBox(dotWrap, widget.NewLabelWithStyle(t.AndroidDevice, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})),
		sb.statusLabel,
		sb.androidVerLabel,
		sb.batteryLabel,
		sb.storageLabel,
		widget.NewSeparator(),
		widget.NewLabelWithStyle(t.DeviceSelectLabel, fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewBorder(nil, nil, nil, refreshBtn, sb.deviceSelect),
	))
	sb.Container = container.NewVBox(sb.Card)
	return sb
}

func (sb *Sidebar) applyDeviceStatus(d adb.Device, client *adb.Client, t i18n.Strings, onLog func(string)) {
	model := d.Model
	if model == "" {
		model = d.Serial
	}
	var labelText, barText string
	var dotColor color.Color = dotColorGray

	switch d.State {
	case "device":
		labelText = fmt.Sprintf("%s:\n%s\n%s", t.Connected, model, d.Serial)
		barText = fmt.Sprintf("●  %s (%s)", model, d.Serial)
		dotColor = dotColorGreen
	case "unauthorized":
		labelText = fmt.Sprintf("%s\n(%s)", t.DeviceUnauthorized, d.Serial)
		barText = fmt.Sprintf("⚠  %s (unauthorized)", d.Serial)
		dotColor = dotColorAmber
	case "offline":
		labelText = fmt.Sprintf("%s\n(%s)", t.DeviceOffline, d.Serial)
		barText = fmt.Sprintf("○  %s (offline)", d.Serial)
		dotColor = dotColorGray
	default:
		labelText = fmt.Sprintf("%s (%s)\n%s", model, d.State, d.Serial)
		barText = fmt.Sprintf("○  %s (%s)", d.Serial, d.State)
		dotColor = dotColorGray
	}

	sb.mu.Lock()
	logKey := d.Serial + "|" + d.State
	shouldLog := sb.lastLoggedKey != logKey && d.State == "device"
	if shouldLog {
		sb.lastLoggedKey = logKey
	}
	shouldFetchInfo := d.State == "device" && client != nil && sb.lastInfoSerial != d.Serial
	if shouldFetchInfo {
		sb.lastInfoSerial = d.Serial
	}
	sb.mu.Unlock()

	if shouldLog && onLog != nil {
		onLog(t.DeviceConnected + ": " + d.Serial)
	}

	fyne.Do(func() {
		sb.statusDot.FillColor = dotColor
		sb.statusDot.Refresh()
		sb.statusLabel.SetText(labelText)
		sb.statusBarDevice.SetText(barText)
		if d.State != "device" {
			sb.androidVerLabel.Hide()
			sb.batteryLabel.Hide()
			sb.storageLabel.Hide()
		}
	})

	if shouldFetchInfo {
		go func(c *adb.Client) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			info := c.DeviceInfoContext(ctx)
			sb.UpdateDeviceInfo(info, t)
		}(client)
	}
}

// UpdateDeviceInfo displays Android version, battery, and storage telemetry.
func (sb *Sidebar) UpdateDeviceInfo(info adb.DeviceInfo, t i18n.Strings) {
	fyne.Do(func() {
		if info.AndroidVersion != "" {
			sb.androidVerLabel.SetText(fmt.Sprintf(t.DeviceAndroid, info.AndroidVersion))
			sb.androidVerLabel.Show()
		} else {
			sb.androidVerLabel.Hide()
		}
		if info.BatteryLevel >= 0 {
			sb.batteryLabel.SetText(fmt.Sprintf(t.DeviceBattery, info.BatteryLevel))
			sb.batteryLabel.Show()
		} else {
			sb.batteryLabel.Hide()
		}
		if info.StorageSummary != "" {
			sb.storageLabel.SetText(fmt.Sprintf(t.DeviceStorage, info.StorageSummary))
			sb.storageLabel.Show()
		} else {
			sb.storageLabel.Hide()
		}
	})
}

// SetADBNotFound updates UI status when adb is unavailable in PATH.
func (sb *Sidebar) SetADBNotFound(t i18n.Strings) {
	fyne.Do(func() {
		sb.statusDot.FillColor = dotColorRed
		sb.statusDot.Refresh()
		sb.statusLabel.SetText(t.ADBNotFound)
		sb.statusBarDevice.SetText("✕  " + t.ADBNotFound)
		sb.androidVerLabel.Hide()
		sb.batteryLabel.Hide()
		sb.storageLabel.Hide()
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
		sb.lastInfoSerial = ""
		sb.mu.Unlock()

		fyne.Do(func() {
			sb.statusDot.FillColor = dotColorGray
			sb.statusDot.Refresh()
			sb.statusLabel.SetText(t.NoDevice)
			sb.statusBarDevice.SetText("○  " + t.NoDevice)
			sb.androidVerLabel.Hide()
			sb.batteryLabel.Hide()
			sb.storageLabel.Hide()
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
	sb.applyDeviceStatus(matchedDev, client, t, onLog)
}
