package collect_test

import (
	"context"
	"errors"
	"testing"

	"axion/internal/collect"
	"axion/internal/sys"
	"axion/internal/sys/mocksys"
)

func TestCollectLaptopModernStandbyAndBatteryOverlay(t *testing.T) {
	m, err := mocksys.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m.N.HasBattery = true
	m.N.OnBattery = false
	m.W.Set(`root\cimv2`, "Win32_ComputerSystem", sys.WMIRow{"Manufacturer": "Acer", "Model": "Swift", "PCSystemType": uint16(2)})
	m.P.ModernStandbySupported = true
	const keyPower = `HKLM\SYSTEM\CurrentControlSet\Control\Power\User\PowerSchemes`
	if err := m.R.SetValue(keyPower, "ActiveOverlayDcPowerScheme", sys.SZ(sys.OverlayBestPerformance)); err != nil {
		t.Fatal(err)
	}

	f := collect.Collect(context.Background(), m.Platform, nil)
	if !f.Power.ModernStandbyRead || !f.Power.ModernStandby {
		t.Errorf("ModernStandby = (%v, read=%v), want (true, true)", f.Power.ModernStandby, f.Power.ModernStandbyRead)
	}
	if f.Power.OverlayDC != sys.OverlayBestPerformance {
		t.Errorf("OverlayDC na tomada = %q, want %q", f.Power.OverlayDC, sys.OverlayBestPerformance)
	}

	// Failed ModernStandby read must stay unread (never false-normal).
	m2, err := mocksys.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m2.P.ModernStandbyErr = errors.New("falha simulada")
	f2 := collect.Collect(context.Background(), m2.Platform, nil)
	if f2.Power.ModernStandbyRead || f2.Power.ModernStandby {
		t.Errorf("falha de leitura deixou ModernStandby=(%v, read=%v)", f2.Power.ModernStandby, f2.Power.ModernStandbyRead)
	}
}
