package diag_test

import (
	"testing"

	"axion/internal/diag"
	"axion/internal/facts"
	"axion/internal/profile"
	"axion/internal/tweaks"
)

// TestLowRAMDiagnosticAppliesOutsideGaming proves that a low-RAM machine
// (e.g. 6 GB or 3.5 GB) gets an actionable RAM finding in Work/Dev/Creation
// profiles without double-counting against ram.low in gaming profiles.
func TestLowRAMDiagnosticAppliesOutsideGaming(t *testing.T) {
	const gib = uint64(1 << 30)

	f6 := &facts.Facts{
		Power: facts.PowerInfo{IsLaptop: true},
		RAM:   facts.RAMInfo{TotalBytes: 6 * gib, Type: "DDR3"},
		GPUs:  []facts.GPUInfo{{Name: "Intel HD Graphics 3000", Vendor: "Intel", Integrated: true}},
	}
	st := map[string]tweaks.State{
		"privacy.widgets": {Applicable: true, Status: "off"},
	}

	raw := diag.Build(f6, st)

	// In Work and Dev, ram.system.low must count (and ram.low must be offProfile).
	for _, profID := range []string{profile.Work, profile.Dev, profile.Creation} {
		rep := diag.Finalize(raw, profID, nil)
		checkCertainty(t, "lowram-"+profID, rep.Findings)

		sysLow := find(rep, "ram.system.low")
		if sysLow == nil || sysLow.OffProfile {
			t.Fatalf("perfil %s com 6 GB deveria contar ram.system.low ativo (achado=%+v)", profID, sysLow)
		}
		if sysLow.Severity != diag.SevWarning {
			t.Errorf("perfil %s com 6 GB: severity = %q, want %q", profID, sysLow.Severity, diag.SevWarning)
		}
		if len(sysLow.Actions) == 0 {
			t.Errorf("perfil %s: ram.system.low deveria trazer ações diretas (Inicialização / Widgets)", profID)
		}
		gameLow := find(rep, "ram.low")
		if gameLow == nil || !gameLow.OffProfile {
			t.Errorf("perfil %s: ram.low (jogos) deveria ficar fora do perfil", profID)
		}
	}

	// In Competitive, ram.low counts and ram.system.low must NOT double-count.
	repGame := diag.Finalize(raw, profile.Competitive, nil)
	if sysLow := find(repGame, "ram.system.low"); sysLow == nil || !sysLow.OffProfile {
		t.Errorf("perfil competitivo não pode somar ram.system.low junto com ram.low (achado=%+v)", sysLow)
	}
	if gameLow := find(repGame, "ram.low"); gameLow == nil || gameLow.OffProfile {
		t.Errorf("perfil competitivo deveria continuar contando ram.low")
	}

	// Below 3.9 GB (Microsoft Teams / Visual Studio 4 GB minimum) -> critical + confirmed.
	f3 := &facts.Facts{RAM: facts.RAMInfo{TotalBytes: 3*gib + gib/2}}
	rep3 := diag.Finalize(diag.Build(f3, nil), profile.Work, nil)
	sys3 := find(rep3, "ram.system.low")
	if sys3 == nil || sys3.Severity != diag.SevCritical || sys3.Certainty != diag.CertConfirmed {
		t.Errorf("3.5 GB no perfil Trabalho deveria ser critical+confirmado, obtive %+v", sys3)
	}

	// 16 GB machine -> no ram.system.low at all.
	f16 := &facts.Facts{RAM: facts.RAMInfo{TotalBytes: 16 * gib}}
	if x := find(diag.Build(f16, nil), "ram.system.low"); x != nil {
		t.Errorf("16 GB não deveria emitir ram.system.low: %+v", x)
	}
}
