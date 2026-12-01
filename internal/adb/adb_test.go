package adb

import (
	"fmt"
	"sync"
	"testing"
)

func TestParseDevicesOutput(t *testing.T) {
	out := `* daemon not running; starting now at tcp:5037
* daemon started successfully
List of devices attached
RFCW401234A            device product:gts8 model:SM_X700 transport_id:1
emulator-5554          unauthorized transport_id:2
192.168.1.50:5555      offline product:pixel model:Pixel_7 transport_id:3
`
	devices := parseDevicesOutput(out)
	if len(devices) != 3 {
		t.Fatalf("expected 3 devices, got %d: %+v", len(devices), devices)
	}
	if devices[0].Serial != "RFCW401234A" || devices[0].State != "device" || devices[0].Model != "SM_X700" {
		t.Errorf("unexpected first device: %+v", devices[0])
	}
	if devices[1].Serial != "emulator-5554" || devices[1].State != "unauthorized" || devices[1].Model != "" {
		t.Errorf("unexpected second device: %+v", devices[1])
	}
	if devices[2].Serial != "192.168.1.50:5555" || devices[2].State != "offline" || devices[2].Model != "Pixel_7" {
		t.Errorf("unexpected third device: %+v", devices[2])
	}
}

func TestParseDevicesOutput_Empty(t *testing.T) {
	devices := parseDevicesOutput("List of devices attached\n\n")
	if len(devices) != 0 {
		t.Fatalf("expected 0 devices, got %d", len(devices))
	}
}

func TestShellQuote(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"/sdcard/DCIM", "'/sdcard/DCIM'"},
		{"/sdcard/My Photos/img 1.jpg", "'/sdcard/My Photos/img 1.jpg'"},
		{"/sdcard/it's/a;test$var", `'/sdcard/it'\''s/a;test$var'`},
	}
	for _, tc := range cases {
		if got := ShellQuote(tc.in); got != tc.want {
			t.Errorf("ShellQuote(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestClientSerialConcurrency(t *testing.T) {
	c := &Client{Path: "adb"}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func(id int) {
			defer wg.Done()
			c.SetSerial(fmt.Sprintf("SER-%d", id))
		}(i)
		go func() {
			defer wg.Done()
			_ = c.Serial()
		}()
	}
	wg.Wait()
}

func TestParseHashToken(t *testing.T) {
	sha := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	if got := parseHashToken(sha+"  /sdcard/a.jpg\n", 64); got != sha {
		t.Errorf("got %q, want %q", got, sha)
	}
	if got := parseHashToken("not-a-hash /sdcard/a.jpg", 64); got != "" {
		t.Errorf("expected empty on invalid hash, got %q", got)
	}
}

func TestParseDeviceTelemetryAndDirs(t *testing.T) {
	batt := "Current Battery Service state:\n  AC powered: false\n  level: 84\n  scale: 100\n"
	if got := parseBatteryLevel(batt); got != 84 {
		t.Errorf("parseBatteryLevel = %d, want 84", got)
	}
	if got := parseBatteryLevel("nothing here"); got != -1 {
		t.Errorf("parseBatteryLevel empty = %d, want -1", got)
	}

	df := "Filesystem      Size  Used Avail Use% Mounted on\n/dev/fuse       109G   42G   67G  39% /storage/emulated\n"
	wantDf := "42G / 109G (67G free, 39%)"
	if got := parseDfOutput(df); got != wantDf {
		t.Errorf("parseDfOutput = %q, want %q", got, wantDf)
	}

	ls := "DCIM/\nDownload/\nWhatsApp/\nnotes.txt\n"
	dirs := parseDirList(ls, "/sdcard")
	if len(dirs) != 3 || dirs[0] != "/sdcard/DCIM" || dirs[2] != "/sdcard/WhatsApp" {
		t.Errorf("parseDirList = %v", dirs)
	}
}
