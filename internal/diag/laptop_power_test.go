package diag_test

import (
	"testing"

	"axion/internal/diag"
	"axion/internal/facts"
	"axion/internal/sys"
	"axion/internal/tweaks"
)

func TestLaptopPowerDiagnostics(t *testing.T) {
	// 1. Laptop running High Performance scheme should trigger power.laptop.highplan.
	fHigh := &facts.Facts{
		Power: facts.PowerInfo{
			IsLaptop:     true,
			ActiveScheme: sys.SchemeHighPerformance,
			ActiveName:   "Alto desempenho",
			Schemes: []sys.PowerScheme{
				{GUID: sys.SchemeBalanced, Name: "Equilibrado"},
				{GUID: sys.SchemeHighPerformance, Name: "Alto desempenho"},
			},
		},
	}
	st := map[string]tweaks.State{
		"power.plan.balanced": {Applicable: true, Status: "off"},
	}
	rHigh := diag.Build(fHigh, st)
	checkCertainty(t, "laptop-highplan", rHigh.Findings)
	hp := find(rHigh, "power.laptop.highplan")
	if hp == nil || hp.Severity != diag.SevWarning || hp.Certainty != diag.CertConfirmed {
		t.Fatalf("notebook em Alto desempenho deveria emitir power.laptop.highplan (warning+confirmado), obtive %+v", hp)
	}
	if len(hp.Actions) == 0 {
		t.Error("power.laptop.highplan deveria oferecer ação para voltar ao plano Equilibrado")
	}

	// Desktop on High Performance must NOT trigger laptop warning.
	fDesk := &facts.Facts{
		Power: facts.PowerInfo{IsLaptop: false, ActiveScheme: sys.SchemeHighPerformance, ActiveName: "Alto desempenho"},
	}
	if x := find(diag.Build(fDesk, st), "power.laptop.highplan"); x != nil {
		t.Errorf("desktop não deveria emitir power.laptop.highplan: %+v", x)
	}

	// 2. Laptop with Best Performance overlay on battery -> power.laptop.battery.mode.
	fBat := &facts.Facts{
		Power: facts.PowerInfo{
			IsLaptop:     true,
			OnBattery:    true,
			ActiveScheme: sys.SchemeBalanced,
			OverlayDC:    sys.OverlayBestPerformance,
		},
	}
	rBat := diag.Build(fBat, map[string]tweaks.State{
		"power.mode.battery.balanced": {Applicable: true, Status: "off"},
	})
	checkCertainty(t, "laptop-battery-mode", rBat.Findings)
	bm := find(rBat, "power.laptop.battery.mode")
	if bm == nil || bm.Severity != diag.SevInfo || bm.Certainty != diag.CertPossible {
		t.Fatalf("notebook em Melhor desempenho na bateria deveria emitir power.laptop.battery.mode, obtive %+v", bm)
	}

	// 3. Modern Standby laptop with only Balanced plan -> informational/good finding.
	fMS := &facts.Facts{
		Power: facts.PowerInfo{
			IsLaptop:          true,
			ActiveScheme:      sys.SchemeBalanced,
			Schemes:           []sys.PowerScheme{{GUID: sys.SchemeBalanced, Name: "Equilibrado"}},
			ModernStandbyRead: true,
			ModernStandby:     true,
		},
	}
	rMS := diag.Build(fMS, nil)
	checkCertainty(t, "laptop-modernstandby", rMS.Findings)
	ms := find(rMS, "power.laptop.modernstandby")
	if ms == nil || ms.Severity != diag.SevGood {
		t.Fatalf("notebook Modern Standby deveria informar power.laptop.modernstandby (good), obtive %+v", ms)
	}

	// Unread ModernStandbyRead=false must NEVER emit power.laptop.modernstandby.
	fUnread := &facts.Facts{
		Power: facts.PowerInfo{
			IsLaptop:          true,
			ActiveScheme:      sys.SchemeBalanced,
			Schemes:           []sys.PowerScheme{{GUID: sys.SchemeBalanced, Name: "Equilibrado"}},
			ModernStandbyRead: false,
			ModernStandby:     true,
		},
	}
	if x := find(diag.Build(fUnread, nil), "power.laptop.modernstandby"); x != nil {
		t.Errorf("ModernStandbyRead=false não pode emitir achado verde: %+v", x)
	}

	// Empty Schemes (failed Schemes() call) or extra OEM plan must NOT emit
	// the green Balanced-only Modern Standby finding.
	fEmptySchemes := &facts.Facts{
		Power: facts.PowerInfo{
			IsLaptop:          true,
			ActiveScheme:      sys.SchemeBalanced,
			Schemes:           nil,
			ModernStandbyRead: true,
			ModernStandby:     true,
		},
	}
	if x := find(diag.Build(fEmptySchemes, nil), "power.laptop.modernstandby"); x != nil {
		t.Errorf("Schemes vazio (falha de enumeração) não pode emitir achado verde: %+v", x)
	}
	fOEMScheme := &facts.Facts{
		Power: facts.PowerInfo{
			IsLaptop:     true,
			ActiveScheme: sys.SchemeBalanced,
			Schemes: []sys.PowerScheme{
				{GUID: sys.SchemeBalanced, Name: "Equilibrado"},
				{GUID: "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", Name: "OEM Gaming"},
			},
			ModernStandbyRead: true,
			ModernStandby:     true,
		},
	}
	if x := find(diag.Build(fOEMScheme, nil), "power.laptop.modernstandby"); x != nil {
		t.Errorf("lista com plano OEM extra não deve afirmar que só existe Equilibrado: %+v", x)
	}
}
