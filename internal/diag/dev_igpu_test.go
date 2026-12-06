package diag_test

import (
	"testing"
	"time"

	"axion/internal/diag"
	"axion/internal/facts"
	"axion/internal/profile"
)

func TestDevAndIGPUDiagnostics(t *testing.T) {
	const gib = uint64(1 << 30)

	// 1. WSL2 / VMP active on 8 GB RAM -> dev.wsl.lowram counts ONLY in Dev profile.
	fWSL := &facts.Facts{
		OS:       facts.OSInfo{IsWin11: true, Build: 26100},
		RAM:      facts.RAMInfo{TotalBytes: 8 * gib},
		Disks:    []facts.Disk{{Model: "NVMe", MediaType: "SSD", BusType: "NVMe", IsSystem: true}},
		Volumes:  []facts.Volume{{Letter: "C:", FS: "NTFS", SizeBytes: 240 * gib, FreeBytes: 120 * gib, SSD: true}},
		Security: facts.SecurityInfo{VMPEnabled: true, HypervisorFeatures: []string{"Virtual Machine Platform"}},
	}
	rawWSL := diag.Build(fWSL, nil)
	repDev := diag.Finalize(rawWSL, profile.Dev, nil)
	checkCertainty(t, "dev-wsl", repDev.Findings)
	if x := find(repDev, "dev.wsl.lowram"); x == nil || x.OffProfile || x.Severity != diag.SevWarning {
		t.Fatalf("perfil programacao deveria contar dev.wsl.lowram warning, obtive %+v", x)
	}
	if x := find(repDev, "dev.devdrive"); x == nil || x.OffProfile || x.Severity != diag.SevInfo {
		t.Fatalf("Win11 24H2 sem ReFS no perfil programacao deveria emitir dev.devdrive info, obtive %+v", x)
	}
	// In Work and Competitive, dev.* must be OffProfile.
	for _, other := range []string{profile.Work, profile.Competitive} {
		r := diag.Finalize(rawWSL, other, nil)
		if x := find(r, "dev.wsl.lowram"); x == nil || !x.OffProfile {
			t.Errorf("perfil %s não deveria contar dev.wsl.lowram: %+v", other, x)
		}
		if x := find(r, "dev.devdrive"); x == nil || !x.OffProfile {
			t.Errorf("perfil %s não deveria contar dev.devdrive: %+v", other, x)
		}
	}

	// 2. Existing ReFS volume -> dev.devdrive becomes SevGood.
	fReFS := &facts.Facts{
		OS:      facts.OSInfo{IsWin11: true, Build: 26100},
		RAM:     facts.RAMInfo{TotalBytes: 16 * gib},
		Disks:   []facts.Disk{{Model: "NVMe", MediaType: "SSD", IsSystem: true}},
		Volumes: []facts.Volume{{Letter: "D:", FS: "ReFS", SizeBytes: 100 * gib, FreeBytes: 80 * gib, SSD: true}},
	}
	repReFS := diag.Finalize(diag.Build(fReFS, nil), profile.Dev, nil)
	checkCertainty(t, "dev-refs", repReFS.Findings)
	if x := find(repReFS, "dev.devdrive"); x == nil || x.Severity != diag.SevGood {
		t.Fatalf("volume ReFS presente deveria gerar dev.devdrive good, obtive %+v", x)
	}

	// 3. Modest legacy Intel 2nd-gen iGPU + 6 GB RAM:
	//    - MUST emit gpu.igpu.sharedram (info)
	//    - MUST NOT emit gpu.igpu.driver.old (legacy Intel Gen 2 has no new drivers!)
	fLegacy := &facts.Facts{
		Power: facts.PowerInfo{IsLaptop: true},
		CPU:   facts.CPUInfo{Name: "Intel(R) Core(TM) i3-2330M CPU @ 2.20GHz", Vendor: "Intel", IntelGen: 2, Cores: 2, Threads: 4},
		RAM:   facts.RAMInfo{TotalBytes: 6 * gib},
		GPUs: []facts.GPUInfo{{
			Name:       "Intel(R) HD Graphics 3000",
			Vendor:     "Intel",
			Integrated: true,
			DriverDate: time.Date(2015, 5, 27, 0, 0, 0, 0, time.UTC),
		}},
	}
	repLegacy := diag.Build(fLegacy, nil)
	checkCertainty(t, "igpu-legacy", repLegacy.Findings)
	if x := find(repLegacy, "gpu.igpu.sharedram"); x == nil || x.Severity != diag.SevInfo {
		t.Fatalf("iGPU + 6 GB deveria emitir gpu.igpu.sharedram info, obtive %+v", x)
	}
	if x := find(repLegacy, "gpu.igpu.driver.old"); x != nil {
		t.Errorf("Intel 2ª geração legado não pode gerar alarme falso de driver antigo: %+v", x)
	}

	// 4. Modern AMD Ryzen iGPU with 2-year-old driver -> MUST emit gpu.igpu.driver.old (info).
	fModern := &facts.Facts{
		CPU: facts.CPUInfo{Name: "AMD Ryzen 7 7840U", Vendor: "AMD", Cores: 8, Threads: 16},
		RAM: facts.RAMInfo{TotalBytes: 16 * gib},
		GPUs: []facts.GPUInfo{{
			Name:          "AMD Radeon 780M Graphics",
			Vendor:        "AMD",
			Integrated:    true,
			DriverVersion: "31.0.14000.1",
			DriverDate:    time.Now().Add(-600 * 24 * time.Hour),
		}},
	}
	repModern := diag.Build(fModern, nil)
	checkCertainty(t, "igpu-modern", repModern.Findings)
	if x := find(repModern, "gpu.igpu.driver.old"); x == nil || x.Severity != diag.SevInfo {
		t.Fatalf("Ryzen iGPU moderno com driver > 18 meses deveria emitir gpu.igpu.driver.old info, obtive %+v", x)
	}
	if x := find(repModern, "gpu.igpu.sharedram"); x != nil {
		t.Errorf("16 GB RAM não deveria emitir gpu.igpu.sharedram: %+v", x)
	}

	// 5. Unread/nil Volumes must NEVER claim "nenhum volume ReFS encontrado".
	fNoVols := &facts.Facts{
		OS:    facts.OSInfo{IsWin11: true, Build: 26100},
		RAM:   facts.RAMInfo{TotalBytes: 16 * gib},
		Disks: []facts.Disk{{Model: "NVMe", MediaType: "SSD", IsSystem: true}},
	}
	if x := find(diag.Finalize(diag.Build(fNoVols, nil), profile.Dev, nil), "dev.devdrive"); x != nil {
		t.Errorf("Volumes vazio/não lido não pode afirmar ausência de ReFS: %+v", x)
	}

	// 6. Skipping StepSecurity marks both AreaSeguranca and AreaDesempenho Unread.
	fUnreadSec := &facts.Facts{Unread: []string{facts.StepSecurity}}
	repUnreadSec := diag.Build(fUnreadSec, nil)
	markedPerf := false
	for _, s := range repUnreadSec.Scores {
		if s.Area == diag.AreaDesempenho && s.Unread {
			markedPerf = true
		}
	}
	if !markedPerf {
		t.Errorf("StepSecurity não lido deveria marcar %q como Unread: %+v", diag.AreaDesempenho, repUnreadSec.Scores)
	}
}
