package catalog_test

import (
	"context"
	"strings"
	"testing"

	"axion/internal/facts"
	"axion/internal/sys"
	"axion/internal/tweaks"
)

// TestBatteryPowerModeApplyAndUndoNeedsBattery mirrors TestPowerModeUndoNeedsAC:
// power.mode.battery.balanced applies only on battery, restores the exact
// previous battery mode on undo, and refuses to undo while plugged into AC.
func TestBatteryPowerModeApplyAndUndoNeedsBattery(t *testing.T) {
	m, f, e := setup(t)
	m.N.HasBattery = true
	m.N.OnBattery = true
	if err := m.P.SetActiveOverlay(sys.OverlayBestPerformance); err != nil {
		t.Fatal(err)
	}
	f.Power = facts.PowerInfo{
		IsLaptop:     true,
		OnBattery:    true,
		ActiveScheme: sys.SchemeBalanced,
		OverlayDC:    sys.OverlayBestPerformance,
	}

	r := e.Apply(context.Background(), f, []string{"power.mode.battery.balanced"}, tweaks.ApplyOpts{})
	if len(r) == 0 || r[0].Outcome != tweaks.OutApplied {
		t.Fatalf("aplicar modo Equilibrado na bateria: %+v", r)
	}
	if o, _ := m.P.ActiveOverlay(); o != "" {
		t.Fatalf("esperava overlay Equilibrado (vazio), obtive %q", o)
	}

	// Plugging into AC must refuse undo so the AC overlay is not overwritten.
	m.N.OnBattery = false
	r = e.RevertTweaks(context.Background(), f, []string{"power.mode.battery.balanced"}, tweaks.RevertOpts{})
	if r[0].Outcome == tweaks.OutReverted || !strings.Contains(r[0].Message, "bateria") {
		t.Fatalf("desfazer na tomada deveria exigir bateria: %+v", r[0])
	}

	// Back on battery: undo must restore OverlayBestPerformance exactly.
	m.N.OnBattery = true
	r = e.RevertTweaks(context.Background(), f, []string{"power.mode.battery.balanced"}, tweaks.RevertOpts{})
	if r[0].Outcome != tweaks.OutReverted {
		t.Fatalf("desfazer na bateria: %+v", r[0])
	}
	if o, _ := m.P.ActiveOverlay(); o != sys.OverlayBestPerformance {
		t.Fatalf("modo na bateria após desfazer = %q, esperava %q", o, sys.OverlayBestPerformance)
	}
}
