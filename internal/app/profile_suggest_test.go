package app

import (
	"context"
	"testing"

	"axion/internal/collect"
	"axion/internal/facts"
	"axion/internal/profile"
	"axion/internal/sys"
)

// TestProfilesEndpointSuggestsByHardware proves that GET /api/profiles detects
// the hardware even before the first full scan (via QuickHardware) and returns
// a sensible profile suggestion for both a gaming desktop and a modest laptop.
func TestProfilesEndpointSuggestsByHardware(t *testing.T) {
	// Default mocksys is a gaming desktop (X3D + RTX + 240 Hz).
	_, c := setupServer(t)
	var resp struct {
		Current  string             `json:"current"`
		Chosen   bool               `json:"chosen"`
		Detected profile.Suggestion `json:"detected"`
	}
	c.json("GET", "/api/profiles", nil, &resp)
	if resp.Detected.Profile != profile.Competitive {
		t.Errorf("desktop gamer pré-scan: detected.profile = %q, esperava %q (%+v)",
			resp.Detected.Profile, profile.Competitive, resp.Detected)
	}
	if resp.Detected.MachineClass != "Desktop gamer" {
		t.Errorf("desktop gamer pré-scan: machineClass = %q, esperava %q",
			resp.Detected.MachineClass, "Desktop gamer")
	}

	// Modest laptop (iGPU + 6 GB RAM + 60 Hz) should suggest Work ("trabalho").
	m2, c2 := setupServer(t)
	m2.N.HasBattery = true
	m2.N.OnBattery = false
	m2.N.Displays = []sys.DisplayMode{{Device: `\\.\DISPLAY1`, Monitor: "Painel interno", Width: 1366, Height: 768, CurrentHz: 60, MaxHzAtRes: 60, MaxHzAny: 60, Primary: true, Internal: true}}
	m2.W.Set(`root\cimv2`, "Win32_ComputerSystem", sys.WMIRow{"Manufacturer": "Acer", "Model": "Aspire 5750", "PCSystemType": uint16(2)})
	m2.W.Set(`root\cimv2`, "Win32_Processor", sys.WMIRow{"Name": "Intel(R) Core(TM) i3-2330M CPU @ 2.20GHz", "Manufacturer": "GenuineIntel", "NumberOfCores": uint32(2), "NumberOfLogicalProcessors": uint32(4), "MaxClockSpeed": uint32(2200)})
	m2.W.Set(`root\cimv2`, "Win32_VideoController", sys.WMIRow{"Name": "Intel(R) HD Graphics 3000", "PNPDeviceID": `PCI\VEN_8086&DEV_0116`, "AdapterRAM": uint32(1073741824), "Status": "OK"})
	m2.W.Set(`root\cimv2`, "Win32_PhysicalMemory",
		sys.WMIRow{"Capacity": "4294967296", "Speed": uint32(1333), "ConfiguredClockSpeed": uint32(1333)},
		sys.WMIRow{"Capacity": "2147483648", "Speed": uint32(1333), "ConfiguredClockSpeed": uint32(1333)},
	)

	var resp2 struct {
		Detected profile.Suggestion `json:"detected"`
	}
	c2.json("GET", "/api/profiles", nil, &resp2)
	if resp2.Detected.Profile != profile.Work {
		t.Errorf("notebook modesto pré-scan: detected.profile = %q, esperava %q (%+v)",
			resp2.Detected.Profile, profile.Work, resp2.Detected)
	}
	if resp2.Detected.MachineClass != "Notebook de uso geral" {
		t.Errorf("notebook modesto pré-scan: machineClass = %q, esperava %q",
			resp2.Detected.MachineClass, "Notebook de uso geral")
	}

	// Out-of-process Collector configured without QuickCollector: pre-scan
	// /api/profiles must not run in-process probes.
	_, c3 := setupServer(t)
	c3.s.App.Collector = func(ctx context.Context, skip []string, progress collect.Progress, mark func(string, bool)) (*facts.Facts, error) {
		return nil, nil
	}
	var resp3 struct {
		Detected profile.Suggestion `json:"detected"`
	}
	c3.json("GET", "/api/profiles", nil, &resp3)
	if resp3.Detected.Profile != "" || resp3.Detected.Confidence != "baixa" {
		t.Errorf("com Collector isolado pré-scan não deveria rodar sonda in-process: %+v", resp3.Detected)
	}

	// Out-of-process Collector + QuickCollector: pre-scan uses QuickCollector
	// safely while preserving child-process isolation.
	m4, c4 := setupServer(t)
	quickCalls := 0
	c4.s.App.Collector = func(ctx context.Context, skip []string, progress collect.Progress, mark func(string, bool)) (*facts.Facts, error) {
		return nil, nil
	}
	c4.s.App.QuickCollector = func(ctx context.Context, skip []string) (*facts.Facts, error) {
		quickCalls++
		return collect.QuickHardwareWith(ctx, m4.Platform, collect.Options{}), nil
	}
	var resp4 struct {
		Detected profile.Suggestion `json:"detected"`
	}
	c4.json("GET", "/api/profiles", nil, &resp4)
	if quickCalls != 1 || resp4.Detected.Profile != profile.Competitive {
		t.Errorf("QuickCollector isolado deveria classificar na primeira chamada (calls=%d): %+v", quickCalls, resp4.Detected)
	}

	// Cancelled context on first read must NOT cache an empty snapshot.
	_, c5 := setupServer(t)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	first := c5.s.App.DetectedProfile(cancelled)
	if first.Confidence != "baixa" {
		t.Errorf("leitura cancelada deveria devolver confiança baixa, veio %+v", first)
	}
	retry := c5.s.App.DetectedProfile(context.Background())
	if retry.Profile != profile.Competitive || retry.Confidence == "baixa" {
		t.Errorf("segunda tentativa após cancelamento não deveria reutilizar cache vazio: %+v", retry)
	}
}
