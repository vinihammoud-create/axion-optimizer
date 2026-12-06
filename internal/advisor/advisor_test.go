package advisor_test

import (
	"strings"
	"testing"
	"time"

	"axion/internal/advisor"
	"axion/internal/catalog"
	"axion/internal/diag"
	"axion/internal/facts"
	"axion/internal/profile"
	"axion/internal/sys"
	"axion/internal/tweaks"
)

func buildStates(t *testing.T, cat *tweaks.Catalog, f *facts.Facts, overrides map[string]tweaks.State) map[string]tweaks.State {
	t.Helper()
	out := map[string]tweaks.State{}
	for _, tw := range cat.All() {
		ok := true
		why := ""
		if tw.Applicable != nil {
			ok, why = tw.Applicable(f)
		}
		rec := tweaks.Rec(tweaks.RecNeutral, "")
		if tw.Recommend != nil {
			rec = tw.Recommend(f)
		}
		st := tweaks.State{
			ID:         tw.ID,
			Title:      tw.Title,
			Applicable: ok,
			NAReason:   why,
			Status:     "off",
			Rec:        rec,
		}
		if !ok {
			st.Status = "na"
		}
		out[tw.ID] = st
	}
	for id, ov := range overrides {
		out[id] = ov
	}
	return out
}

func hasItem(items []advisor.PlanItem, id string) (advisor.PlanItem, bool) {
	for _, it := range items {
		if it.ID == id {
			return it, true
		}
	}
	return advisor.PlanItem{}, false
}

func hasGuardrail(gs []advisor.Guardrail, id string) bool {
	for _, g := range gs {
		if g.ID == id {
			return true
		}
	}
	return false
}

func hasBottleneck(bs []advisor.Bottleneck, axis string) bool {
	for _, b := range bs {
		if b.Axis == axis {
			return true
		}
	}
	return false
}

func hasGuided(gs []advisor.GuidedAction, id string) bool {
	for _, g := range gs {
		if g.ID == id {
			return true
		}
	}
	return false
}

func TestAdvisorAdaptsToEachMachineAndGoal(t *testing.T) {
	const gib = uint64(1 << 30)
	cat, err := tweaks.NewCatalog(catalog.All())
	if err != nil {
		t.Fatal(err)
	}

	t.Run("desktop gamer X3D 2CCD com monitor em 60Hz, HPET e FACEIT", func(t *testing.T) {
		f := &facts.Facts{
			OS:       facts.OSInfo{Caption: "Windows 11 Pro", Edition: "Professional", Build: 26100, IsWin11: true, SystemDrive: "C:"},
			CPU:      facts.CPUInfo{Name: "AMD Ryzen 9 7950X3D", Vendor: "AMD", Cores: 16, Threads: 32, IsX3D: true, IsDualCCDX3D: true},
			GPUs:     []facts.GPUInfo{{Name: "NVIDIA GeForce RTX 4070", Vendor: "NVIDIA", VRAMMiB: 12288, PNPDeviceID: `PCI\VEN_10DE&DEV_2786`}},
			RAM:      facts.RAMInfo{TotalBytes: 32 * gib, Type: "DDR5", ConfiguredMTs: 6000},
			Disks:    []facts.Disk{{Model: "Samsung 990 Pro", MediaType: "SSD", BusType: "NVMe", IsSystem: true, Health: "Healthy"}},
			Volumes:  []facts.Volume{{Letter: "C:", FS: "NTFS", SizeBytes: 1000 * gib, FreeBytes: 600 * gib, SSD: true}},
			Displays: []sys.DisplayMode{{Device: `\\.\DISPLAY1`, Monitor: "BenQ 240", Width: 1920, Height: 1080, CurrentHz: 60, MaxHzAtRes: 240, MaxHzAny: 240, Primary: true}},
			Adapters: []facts.Adapter{{Name: "Ethernet", Kind: "Ethernet", Up: true, HasGateway: true, LinkSpeedMbps: 1000}},
			Power:    facts.PowerInfo{ActiveScheme: sys.SchemeHighPerformance, ActiveName: "Alto desempenho", Schemes: []sys.PowerScheme{{GUID: sys.SchemeBalanced, Name: "Equilibrado"}, {GUID: sys.SchemeHighPerformance, Name: "Alto desempenho"}}},
			Boot:     facts.BootInfo{Readable: true, UsePlatformClock: "Yes"},
			Gaming:   facts.GamingInfo{AntiCheats: []string{"FACEIT"}, GameModeOn: false, HistoricalRecord: true},
			Security: facts.SecurityInfo{DeviceGuardRead: true, VBSRunning: true, HVCIRunning: true},
		}
		st := buildStates(t, cat, f, nil)
		rep := diag.Finalize(diag.Build(f, st), profile.Competitive, nil)
		plan := advisor.Synthesize(f, rep, st, cat, advisor.Context{
			ProfileID: profile.Competitive,
			Goal:      advisor.GoalPerformance,
			Games:     []string{"Valorant"},
		})

		if plan.Machine.FormFactor != "desktop" || plan.Machine.GPUTopology != "dedicada" {
			t.Errorf("anatomia incorreta: %+v", plan.Machine)
		}
		if !hasGuardrail(plan.Guardrails, "cpu.x3d.dual") || !hasGuardrail(plan.Guardrails, "anticheat.vbs") {
			t.Errorf("esperava proteções X3D 2-CCD e FACEIT VBS, obtive: %+v", plan.Guardrails)
		}
		ref, okRef := hasItem(plan.Recommended, "game.refresh")
		hpet, okHpet := hasItem(plan.Recommended, "game.hpet.fix")
		ext, okExt := hasItem(plan.Recommended, "ui.fileext")
		if !okRef || !okHpet {
			t.Fatalf("esperava game.refresh e game.hpet.fix nos recomendados; rec=%+v", plan.Recommended)
		}
		if okExt && (ref.Score <= ext.Score || hpet.Score <= ext.Score) {
			t.Errorf("correções críticas (refresh=%d, hpet=%d) deveriam ter prioridade maior que ui.fileext (%d)", ref.Score, hpet.Score, ext.Score)
		}
		if _, bad := hasItem(plan.Recommended, "power.coreparking"); bad {
			t.Error("power.coreparking não pode entrar nos recomendados em X3D 2-CCD")
		}
		if _, bad := hasItem(plan.Recommended, "adv.vbs.off"); bad {
			t.Error("adv.vbs.off não pode entrar nos recomendados com FACEIT")
		}
		// Verification should adapt to detected game ("Valorant"), not blindly hardcode CS2.
		var mentionsValorant bool
		for _, v := range plan.Verify {
			if strings.Contains(v.Detail, "Valorant") {
				mentionsValorant = true
			}
		}
		if !mentionsValorant {
			t.Errorf("verificação deveria citar o jogo detectado (Valorant): %+v", plan.Verify)
		}
	})

	t.Run("notebook gamer hibrido Optimus quente protege contra thermal throttling", func(t *testing.T) {
		f := &facts.Facts{
			OS:       facts.OSInfo{Caption: "Windows 11 Home", Edition: "Core", Build: 26100, IsWin11: true, SystemDrive: "C:"},
			CPU:      facts.CPUInfo{Name: "Intel Core i7-13700H", Vendor: "Intel", Cores: 14, Threads: 20, IntelGen: 13, IsIntelHybrid: true},
			GPUs:     []facts.GPUInfo{{Name: "Intel Iris Xe Graphics", Vendor: "Intel", Integrated: true}, {Name: "NVIDIA GeForce RTX 4060 Laptop GPU", Vendor: "NVIDIA", VRAMMiB: 8192, PNPDeviceID: `PCI\VEN_10DE&DEV_28A0`}},
			RAM:      facts.RAMInfo{TotalBytes: 16 * gib, Type: "DDR5", ConfiguredMTs: 4800},
			Disks:    []facts.Disk{{Model: "NVMe", MediaType: "SSD", BusType: "NVMe", IsSystem: true, Health: "Healthy"}},
			Power:    facts.PowerInfo{IsLaptop: true, OnBattery: false, ActiveScheme: sys.SchemeBalanced, ActiveName: "Equilibrado", Schemes: []sys.PowerScheme{{GUID: sys.SchemeBalanced, Name: "Equilibrado"}}},
			Thermal:  facts.ThermalInfo{ZonesRead: true, Zones: []facts.ThermalZone{{Name: "THRM", TempC: 92, PassiveLimitRead: true, PassiveLimitPct: 75, Reasons: facts.ThrottleThermal}}},
			Displays: []sys.DisplayMode{{Device: `\\.\DISPLAY1`, Monitor: "Interno", Width: 1920, Height: 1080, CurrentHz: 144, MaxHzAtRes: 144, MaxHzAny: 144, Primary: true, Internal: true}},
		}
		st := buildStates(t, cat, f, nil)
		rep := diag.Finalize(diag.Build(f, st), profile.Competitive, nil)
		plan := advisor.Synthesize(f, rep, st, cat, advisor.Context{
			ProfileID: profile.Competitive,
			Goal:      advisor.GoalAuto,
		})

		if plan.Machine.FormFactor != "notebook" || plan.Machine.GPUTopology != "hibrida_optimus" || plan.Machine.ThermalState != "quente" {
			t.Errorf("anatomia notebook híbrido quente incorreta: %+v", plan.Machine)
		}
		if !hasGuardrail(plan.Guardrails, "laptop.thermal") || !hasGuardrail(plan.Guardrails, "gpu.hybrid") || !hasGuardrail(plan.Guardrails, "cpu.intel.hybrid") {
			t.Errorf("proteções esperadas ausentes: %+v", plan.Guardrails)
		}
		if _, inRec := hasItem(plan.Recommended, "power.mode.best"); inRec {
			t.Error("notebook em thermal throttling não deveria auto-recomendar power.mode.best")
		}
		if _, inOpt := hasItem(plan.Optional, "power.mode.best"); !inOpt {
			t.Error("power.mode.best deveria ser rebaixado para opcional com aviso térmico")
		}
		if !hasGuided(plan.Guided, "guided.hybrid_gpu") || !hasGuided(plan.Guided, "guided.thermal") {
			t.Errorf("ações guiadas deveriam incluir GPU híbrida e térmica: %+v", plan.Guided)
		}
	})

	t.Run("notebook trabalho com objetivo autonomia desliga itens de maior consumo", func(t *testing.T) {
		f := &facts.Facts{
			OS:    facts.OSInfo{Caption: "Windows 11 Pro", Edition: "Professional", Build: 26100, IsWin11: true, SystemDrive: "C:"},
			CPU:   facts.CPUInfo{Name: "Intel Core i5-1335U", Vendor: "Intel", Cores: 10, Threads: 12, IntelGen: 13, IsIntelHybrid: true},
			GPUs:  []facts.GPUInfo{{Name: "Intel Iris Xe Graphics", Vendor: "Intel", Integrated: true}},
			RAM:   facts.RAMInfo{TotalBytes: 16 * gib},
			Disks: []facts.Disk{{Model: "NVMe", MediaType: "SSD", BusType: "NVMe", IsSystem: true, Health: "Healthy"}},
			Power: facts.PowerInfo{IsLaptop: true, OnBattery: false, ActiveScheme: sys.SchemeBalanced, Schemes: []sys.PowerScheme{{GUID: sys.SchemeBalanced, Name: "Equilibrado"}}},
		}
		st := buildStates(t, cat, f, nil)
		rep := diag.Finalize(diag.Build(f, st), profile.Work, nil)
		plan := advisor.Synthesize(f, rep, st, cat, advisor.Context{
			ProfileID: profile.Work,
			Goal:      advisor.GoalEfficiency,
		})

		if !hasGuardrail(plan.Guardrails, "goal.efficiency") {
			t.Errorf("esperava proteção de objetivo autonomia: %+v", plan.Guardrails)
		}
		if _, inRec := hasItem(plan.Recommended, "power.mode.best"); inRec {
			t.Error("objetivo autonomia não pode recomendar power.mode.best")
		}
	})

	t.Run("notebook modesto HDD 4GB com pressao de RAM e inicializacao pesada", func(t *testing.T) {
		f := &facts.Facts{
			OS:        facts.OSInfo{Caption: "Windows 10 Pro", Edition: "Professional", Build: 19045, SystemDrive: "C:"},
			CPU:       facts.CPUInfo{Name: "Intel(R) Core(TM) i3-2330M CPU @ 2.20GHz", Vendor: "Intel", Cores: 2, Threads: 4, IntelGen: 2},
			GPUs:      []facts.GPUInfo{{Name: "Intel(R) HD Graphics 3000", Vendor: "Intel", Integrated: true}},
			RAM:       facts.RAMInfo{TotalBytes: 4 * gib, Type: "DDR3"},
			Memory:    sys.MemoryLists{Total: 4 * gib, InUse: 3500 << 20, Avail: 500 << 20, Source: "ntquery"},
			Disks:     []facts.Disk{{Model: "WDC WD5000", MediaType: "HDD", BusType: "SATA", IsSystem: true, Health: "Healthy"}},
			Volumes:   []facts.Volume{{Letter: "C:", FS: "NTFS", SizeBytes: 465 * gib, FreeBytes: 40 * gib, SSD: false}},
			Power:     facts.PowerInfo{IsLaptop: true, ActiveScheme: sys.SchemeBalanced},
			Startup:   facts.StartupSummary{Enabled: 11},
			TempBytes: 3 * gib,
			Health: facts.HealthInfo{Boot: facts.BootHealth{
				Read:     true,
				SlowRead: true,
				Samples:  []facts.BootSample{{At: time.Now(), TotalMs: 112000, MainMs: 52000, Degraded: true}},
				Slow:     []facts.BootApp{{Name: "Updater.exe", Boots: 3, WorstMs: 9200}},
			}},
		}
		st := buildStates(t, cat, f, nil)
		rep := diag.Finalize(diag.Build(f, st), profile.Work, nil)
		plan := advisor.Synthesize(f, rep, st, cat, advisor.Context{
			ProfileID:      profile.Work,
			Goal:           advisor.GoalAuto,
			StartupSuggest: 5,
		})

		if plan.Machine.RAMTier != "critica" || plan.Machine.StorageTier != "hdd" || plan.Machine.LiveRAMUsePct < 80 {
			t.Errorf("anatomia modesta incorreta: %+v", plan.Machine)
		}
		if !hasBottleneck(plan.Bottlenecks, "memoria") || !hasBottleneck(plan.Bottlenecks, "armazenamento") || !hasBottleneck(plan.Bottlenecks, "inicializacao") {
			t.Errorf("gargalos esperados ausentes: %+v", plan.Bottlenecks)
		}
		if !hasGuided(plan.Guided, "guided.startup") || !hasGuided(plan.Guided, "guided.cleanup") || !hasGuided(plan.Guided, "guided.hdd_upgrade") {
			t.Errorf("ações guiadas esperadas ausentes: %+v", plan.Guided)
		}
		w, okW := hasItem(plan.Recommended, "privacy.widgets")
		ext, okExt := hasItem(plan.Recommended, "ui.fileext")
		if okW && okExt && w.Score <= ext.Score {
			t.Errorf("com pressão de RAM, privacy.widgets (%d) deveria ter prioridade maior que ui.fileext (%d)", w.Score, ext.Score)
		}
	})

	t.Run("PC corporativo com leitura incompleta e item em erro nunca entra no plano", func(t *testing.T) {
		f := &facts.Facts{
			OS:         facts.OSInfo{Caption: "Windows 11 Enterprise", Edition: "Enterprise", Build: 26100, IsWin11: true},
			Management: facts.ManagementInfo{DomainRead: true, Domain: true},
			Unread:     []string{facts.StepSecurity},
		}
		st := buildStates(t, cat, f, map[string]tweaks.State{
			"privacy.ads": {ID: "privacy.ads", Title: "Anúncios", Applicable: true, Status: "error", Rec: tweaks.Rec(tweaks.RecYes, "x")},
		})
		rep := diag.Finalize(diag.Build(f, st), profile.Work, nil)
		plan := advisor.Synthesize(f, rep, st, cat, advisor.Context{
			ProfileID: profile.Work,
			Goal:      advisor.GoalStability,
		})

		if !hasGuardrail(plan.Guardrails, "env.managed") || !hasGuardrail(plan.Guardrails, "scan.unread") {
			t.Errorf("esperava proteções corporativa e leitura incompleta: %+v", plan.Guardrails)
		}
		if plan.Machine.CPUTier != "nao_lido" || plan.Machine.RAMTier != "nao_lida" || plan.Machine.GPUTopology != "nao_lida" {
			t.Errorf("hardware não lido deve ficar marcado como nao_lido: %+v", plan.Machine)
		}
		if _, bad := hasItem(plan.Recommended, "privacy.ads"); bad {
			t.Error("item com status error nunca pode entrar em Recommended")
		}
		if _, bad := hasItem(plan.Optional, "privacy.ads"); bad {
			t.Error("item com status error nunca pode entrar em Optional")
		}
	})

	t.Run("hibrida Optimus com dGPU em display.inf e zona termica com TempC=-1 nao vira normal", func(t *testing.T) {
		f := &facts.Facts{
			OS:  facts.OSInfo{Caption: "Windows 11 Home", Build: 26100, IsWin11: true, SystemDrive: "C:"},
			CPU: facts.CPUInfo{Name: "Intel Core i5-12450H", Vendor: "Intel", Cores: 8, Threads: 12, IntelGen: 12},
			GPUs: []facts.GPUInfo{
				{Name: "Intel UHD Graphics", Vendor: "Intel", Integrated: true},
				{Name: "Microsoft Basic Display Adapter (NVIDIA)", Vendor: "NVIDIA", Integrated: false, BasicDriver: true},
			},
			RAM:     facts.RAMInfo{TotalBytes: 16 * gib},
			Power:   facts.PowerInfo{IsLaptop: true, ActiveScheme: sys.SchemeBalanced},
			Thermal: facts.ThermalInfo{ZonesRead: true, Zones: []facts.ThermalZone{{Name: "TZ0", TempC: -1, PassiveLimitRead: false}}},
		}
		st := buildStates(t, cat, f, nil)
		rep := diag.Finalize(diag.Build(f, st), profile.Competitive, nil)
		plan := advisor.Synthesize(f, rep, st, cat, advisor.Context{
			ProfileID: profile.Competitive,
			Goal:      advisor.GoalAuto,
		})

		if !plan.Machine.DriverBasic || plan.Machine.GPUTopology != "hibrida_optimus" {
			t.Errorf("deveria preservar hibrida_optimus com DriverBasic=true: %+v", plan.Machine)
		}
		if plan.Machine.ThermalState != "nao_lido" {
			t.Errorf("zona térmica TempC=-1 sem leitura de limite não pode virar normal: %q", plan.Machine.ThermalState)
		}
		if !hasBottleneck(plan.Bottlenecks, "video") {
			t.Errorf("esperava gargalo crítico de driver básico mesmo em topologia híbrida: %+v", plan.Bottlenecks)
		}
		if !hasGuided(plan.Guided, "guided.driver") {
			t.Errorf("esperava ação guided.driver mesmo em topologia híbrida: %+v", plan.Guided)
		}
	})
}
