package advisor

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"axion/internal/diag"
	"axion/internal/facts"
	"axion/internal/profile"
	"axion/internal/sys"
	"axion/internal/tweaks"
)

// Synthesize inspects the machine facts, diagnostic findings, tweak states and
// user context (profile + goal) to build a tailored optimization plan.
func Synthesize(f *facts.Facts, rep *diag.Report, states map[string]tweaks.State, cat *tweaks.Catalog, ctx Context) Report {
	prof := profile.Get(ctx.ProfileID)
	goal := GetGoal(ctx.Goal)

	out := Report{
		GeneratedAt: time.Now(),
		Profile:     prof,
		Goal:        goal,
		Goals:       Goals,
		Machine:     analyzeMachine(f),
	}

	out.Bottlenecks = detectBottlenecks(f, rep, out.Machine, ctx)
	out.Guardrails = buildGuardrails(f, out.Machine, prof, goal)

	if cat != nil && f != nil {
		out.Recommended, out.Optional, out.Protected = scoreTweaks(f, states, cat, out.Machine, out.Bottlenecks, prof, goal)
	}
	for _, it := range out.Recommended {
		if it.Reboot == tweaks.RebootRestart.String() {
			out.RebootNeeded = true
			break
		}
	}

	out.Guided = buildGuided(f, out.Machine, out.Bottlenecks, prof, ctx)
	out.Verify = buildVerify(out.Machine, prof, ctx)
	out.Summary = buildSummary(out)
	return out
}

func analyzeMachine(f *facts.Facts) MachineProfile {
	mp := MachineProfile{
		FormFactor:   "nao_lido",
		CPUTier:      "nao_lido",
		GPUTopology:  "nao_lida",
		RAMTier:      "nao_lida",
		StorageTier:  "nao_lido",
		NetworkMode:  "nao_lida",
		ThermalState: "nao_lido",
	}
	if f == nil {
		return mp
	}

	switch {
	case f.IsLaptop():
		mp.FormFactor = "notebook"
	case f.Board.FormFactor() == "desktop" || f.CPU.Cores > 0 || f.RAM.TotalBytes > 0 || len(f.GPUs) > 0:
		mp.FormFactor = "desktop"
	}

	// CPU tier and special scheduling traits.
	threads := f.CPU.Threads
	if threads == 0 {
		threads = f.CPU.Cores
	}
	switch {
	case threads >= 12 || f.CPU.IsX3D:
		mp.CPUTier = "alto"
	case threads >= 6:
		mp.CPUTier = "medio"
	case threads > 0:
		mp.CPUTier = "modesto"
	}
	var specials []string
	if f.CPU.IsDualCCDX3D {
		specials = append(specials, "Ryzen X3D (2 CCDs)")
	} else if f.CPU.IsX3D {
		specials = append(specials, "Ryzen X3D")
	}
	if f.CPU.IsIntelHybrid {
		specials = append(specials, "Intel híbrida (P/E-cores)")
	} else if f.CPU.IntelGen > 0 && f.CPU.IntelGen <= 4 {
		specials = append(specials, fmt.Sprintf("Intel %dª geração (legado)", f.CPU.IntelGen))
	}
	if f.CPU.IsRaptorLakeDesktop() {
		specials = append(specials, "Raptor Lake desktop")
	}
	mp.CPUSpecial = strings.Join(specials, " · ")

	// GPU topology: separate hybrid laptops (iGPU + dGPU) from single GPU, while
	// detecting missing drivers independently so hybrid basic-driver setups still flag.
	var hasIGPU, hasDGPU, hasBasicDriver bool
	for _, g := range f.GPUs {
		if g.Virtual() {
			continue
		}
		if g.BasicDriver {
			hasBasicDriver = true
		}
		if g.Integrated {
			hasIGPU = true
		} else {
			hasDGPU = true
		}
	}
	primary := f.PrimaryGPU()
	mp.DriverBasic = hasBasicDriver || (primary != nil && primary.BasicDriver)
	switch {
	case hasIGPU && hasDGPU:
		mp.GPUTopology = "hibrida_optimus"
	case primary != nil && primary.BasicDriver:
		mp.GPUTopology = "sem_driver"
	case hasDGPU:
		mp.GPUTopology = "dedicada"
	case hasIGPU:
		mp.GPUTopology = "integrada"
	case hasBasicDriver:
		mp.GPUTopology = "sem_driver"
	}

	// RAM capacity and live memory pressure.
	if f.RAM.TotalBytes > 0 {
		gb := float64(f.RAM.TotalBytes) / (1 << 30)
		switch {
		case gb >= 31.5:
			mp.RAMTier = "folgada"
		case gb >= 15.5:
			mp.RAMTier = "adequada"
		case gb >= 7.5:
			mp.RAMTier = "apertada"
		default:
			mp.RAMTier = "critica"
		}
	}
	if f.Memory.Total > 0 && f.Memory.InUse > 0 {
		pct := int(float64(f.Memory.InUse) * 100 / float64(f.Memory.Total))
		if pct > 100 {
			pct = 100
		}
		if pct < 0 {
			pct = 0
		}
		mp.LiveRAMUsePct = pct
	}

	// Storage tier & free space on system volume.
	if d := f.SystemDisk(); d != nil {
		switch {
		case strings.EqualFold(d.BusType, "NVMe"):
			mp.StorageTier = "nvme"
		case strings.EqualFold(d.MediaType, "SSD"):
			mp.StorageTier = "sata_ssd"
		case strings.EqualFold(d.MediaType, "HDD"):
			mp.StorageTier = "hdd"
		}
	}
	if v := f.SystemVolume(); v != nil && v.SizeBytes > 0 {
		lowPct := float64(v.FreeBytes)/float64(v.SizeBytes) < 0.15
		lowAbs := v.FreeBytes < 25*(1<<30)
		if lowPct || lowAbs {
			mp.LowFreeSpace = true
		}
	}

	// Active network link.
	if act := f.ActiveAdapter(); act != nil {
		switch {
		case act.Kind == "Ethernet" && act.LinkSpeedMbps >= 1000:
			mp.NetworkMode = "cabo_gbe"
		case act.Kind == "Ethernet" && act.LinkSpeedMbps > 0:
			mp.NetworkMode = "cabo_100m"
		case act.Kind == "Ethernet":
			mp.NetworkMode = "cabo_gbe"
		case act.Kind == "Wi-Fi":
			mp.NetworkMode = "wifi"
		}
	}

	// Thermal state: only "normal" when a sensor or zone actually gave a valid reading.
	hotZone := false
	hasValidZone := false
	for _, z := range f.Thermal.Zones {
		if z.TempC >= 0 || z.PassiveLimitRead {
			hasValidZone = true
		}
		if z.TempC >= 85 {
			hotZone = true
		}
	}
	switch {
	case len(f.Thermal.ThrottledNow()) > 0 || hotZone || f.Nvidia.TempC >= 83:
		mp.ThermalState = "quente"
	case (f.Thermal.ZonesRead && hasValidZone) || f.Thermal.LimitRead || f.Nvidia.TempC > 0:
		mp.ThermalState = "normal"
	}

	return mp
}

func detectBottlenecks(f *facts.Facts, rep *diag.Report, mp MachineProfile, ctx Context) []Bottleneck {
	if f == nil {
		return nil
	}
	var out []Bottleneck

	// 1. Residues & boot clock traps from third-party optimizers.
	if f.Boot.Readable && (f.Boot.On(f.Boot.UsePlatformClock) || f.Boot.On(f.Boot.DisableDynamicTick) || f.Boot.On(f.Boot.UsePlatformTick)) {
		out = append(out, Bottleneck{
			Axis:     "correcoes",
			Title:    "Parâmetros de relógio/boot forçados no BCD",
			Severity: "critico",
			Evidence: "Parâmetros não padrão (HPET/tick periódico) ativos no boot do Windows.",
			Impact:   "Aumentam latência de leitura de tempo ou consumo em repouso sem ganho comprovado.",
		})
	} else if f.Residue.Readable && (f.Residue.UACOff || f.Residue.LargeSystemCache || f.Residue.PowerThrottlingOff || f.Residue.SpectreOverride || len(f.Residue.DisabledServices) > 0) {
		out = append(out, Bottleneck{
			Axis:     "correcoes",
			Title:    "Resíduos de otimizações anteriores no Windows",
			Severity: "atencao",
			Evidence: "Configurações críticas alteradas fora do padrão suportado pela Microsoft.",
			Impact:   "Podem causar instabilidade, perda de proteção ou regressão de energia/rede.",
		})
	}

	// 2. Display refresh rate left lower than panel capacity.
	for _, d := range f.Displays {
		if d.CurrentHz > 0 && d.MaxHzAtRes >= d.CurrentHz+5 && float64(d.MaxHzAtRes) >= float64(d.CurrentHz)*1.04 {
			sev := "atencao"
			if d.MaxHzAtRes >= 120 && (mp.FormFactor != "notebook" || !f.Power.OnBattery) {
				sev = "critico"
			}
			out = append(out, Bottleneck{
				Axis:     "video",
				Title:    fmt.Sprintf("Tela operando abaixo da taxa máxima (%d Hz de %d Hz)", d.CurrentHz, d.MaxHzAtRes),
				Severity: sev,
				Evidence: fmt.Sprintf("%s em %dx%d a %d Hz (suporta %d Hz).", d.Monitor, d.Width, d.Height, d.CurrentHz, d.MaxHzAtRes),
				Impact:   "Reduz diretamente a fluidez percebida e aumenta o tempo de quadro na tela.",
			})
			break
		}
	}
	if mp.DriverBasic || mp.GPUTopology == "sem_driver" {
		out = append(out, Bottleneck{
			Axis:     "video",
			Title:    "Placa de vídeo com driver básico do Windows",
			Severity: "critico",
			Evidence: "Adaptador de vídeo usando display.inf sem aceleração do fabricante.",
			Impact:   "Sem aceleração 3D adequada nem suporte completo a taxas de atualização.",
		})
	}

	// 3. Storage bottleneck (HDD or low free space).
	if mp.StorageTier == "hdd" {
		out = append(out, Bottleneck{
			Axis:     "armazenamento",
			Title:    "Sistema instalado em disco rígido mecânico (HDD)",
			Severity: "critico",
			Evidence: "Unidade do sistema identificada como HDD (sem SSD para o Windows).",
			Impact:   "É o principal gargalo de boot, abertura de programas e paginação quando a RAM aperta.",
		})
	}
	if mp.LowFreeSpace {
		if v := f.SystemVolume(); v != nil {
			out = append(out, Bottleneck{
				Axis:     "armazenamento",
				Title:    "Pouco espaço livre na unidade do sistema (" + v.Letter + ")",
				Severity: "atencao",
				Evidence: fmt.Sprintf("%.1f GB livres de %.0f GB em %s.", float64(v.FreeBytes)/(1<<30), float64(v.SizeBytes)/(1<<30), v.Letter),
				Impact:   "Prejudica atualizações, arquivo de paginação e desempenho de escrita em SSD.",
			})
		}
	}

	// 4. Memory capacity / live memory pressure.
	if mp.RAMTier == "critica" || mp.RAMTier == "apertada" || mp.LiveRAMUsePct >= 80 {
		sev := "atencao"
		if mp.RAMTier == "critica" || mp.LiveRAMUsePct >= 85 {
			sev = "critico"
		}
		ev := fmt.Sprintf("RAM total: %.0f GB", float64(f.RAM.TotalBytes)/(1<<30))
		if mp.LiveRAMUsePct > 0 {
			ev += fmt.Sprintf(" · uso atual de %d%%", mp.LiveRAMUsePct)
		}
		out = append(out, Bottleneck{
			Axis:     "memoria",
			Title:    "Pressão de memória RAM para o uso conjunto",
			Severity: sev,
			Evidence: ev + ".",
			Impact:   "Quando a RAM enche, o Windows recorre ao disco (pagefile), gerando engasgos.",
		})
	}

	// 5. Startup & slow boot.
	slowBoot := f.Health.Boot.Read && len(f.Health.Boot.Samples) > 0 &&
		(f.Health.Boot.Samples[0].TotalMs > 60000 || f.Health.Boot.Samples[0].Degraded)
	if f.Startup.Enabled >= 9 || ctx.StartupSuggest >= 3 || slowBoot {
		ev := fmt.Sprintf("%d itens ativos na inicialização", f.Startup.Enabled)
		if ctx.StartupSuggest > 0 {
			ev += fmt.Sprintf(" (%d sugeridos para desativar)", ctx.StartupSuggest)
		}
		if slowBoot {
			ev += fmt.Sprintf(" · último boot em %.1f s", float64(f.Health.Boot.Samples[0].TotalMs)/1000.0)
		}
		out = append(out, Bottleneck{
			Axis:     "inicializacao",
			Title:    "Inicialização pesada e processos em segundo plano",
			Severity: "atencao",
			Evidence: ev + ".",
			Impact:   "Consome memória e CPU antes mesmo de abrir o jogo ou aplicativo principal.",
		})
	}

	// 6. Thermal / power mismatch.
	if mp.ThermalState == "quente" {
		out = append(out, Bottleneck{
			Axis:     "energia",
			Title:    "Limite térmico ativo neste momento",
			Severity: "critico",
			Evidence: "Sensores ou zonas térmicas indicam redução de clock por temperatura.",
			Impact:   "Forçar modos de alta energia em carga sustentada piora quedas de clock.",
		})
	} else if mp.FormFactor == "notebook" && isHighPlan(f.Power) {
		out = append(out, Bottleneck{
			Axis:     "energia",
			Title:    "Notebook em plano de alto consumo",
			Severity: "atencao",
			Evidence: "Plano ativo: " + nonEmpty(f.Power.ActiveName, f.Power.ActiveScheme) + ".",
			Impact:   "Eleva calor e gasto de bateria sem ganho sobre Equilibrado + Melhor desempenho na tomada.",
		})
	}

	// 7. Network speed / Wi-Fi / TCP state.
	if mp.NetworkMode == "cabo_100m" || (f.Net.Readable && strings.EqualFold(f.Net.TCPAutoTuning, "disabled")) {
		out = append(out, Bottleneck{
			Axis:     "rede",
			Title:    "Gargalo na configuração ou enlace de rede",
			Severity: "atencao",
			Evidence: "Enlace em 100 Mb/s ou TCP Auto-Tuning desativado.",
			Impact:   "Limita vazão de downloads/uploads e estabilidade sob carga.",
		})
	} else if mp.NetworkMode == "wifi" && profile.Get(ctx.ProfileID).Gaming {
		out = append(out, Bottleneck{
			Axis:     "rede",
			Title:    "Jogando via Wi-Fi",
			Severity: "info",
			Evidence: "Interface ativa com gateway é Wi-Fi.",
			Impact:   "Sujeito a variação de jitter; cabo Ethernet reduz oscilação em partidas competitivas.",
		})
	}

	// 8. Critical diagnostic alerts not already summarized (e.g., disk health, stability).
	if rep != nil {
		for _, fn := range rep.Findings {
			if fn.OffProfile || fn.Dismissed || fn.Severity != diag.SevCritical {
				continue
			}
			if strings.HasPrefix(fn.ID, "disk.health.") || strings.HasPrefix(fn.ID, "stab.") {
				out = append(out, Bottleneck{
					Axis:     "estabilidade",
					Title:    fn.Title,
					Severity: "critico",
					Evidence: fn.Evidence,
					Impact:   "Estabilidade física do hardware ou do sistema precisa de atenção antes de qualquer ajuste fino.",
				})
				break
			}
		}
	}

	sevRank := map[string]int{"critico": 0, "atencao": 1, "info": 2}
	sort.SliceStable(out, func(i, j int) bool { return sevRank[out[i].Severity] < sevRank[out[j].Severity] })
	return out
}

func buildGuardrails(f *facts.Facts, mp MachineProfile, prof profile.Info, goal GoalInfo) []Guardrail {
	if f == nil {
		return nil
	}
	var out []Guardrail

	if len(f.Unread) > 0 {
		out = append(out, Guardrail{
			ID:     "scan.unread",
			Title:  "Leitura incompleta respeitada",
			Reason: fmt.Sprintf("%d etapa(s) não puderam ser lidas neste PC.", len(f.Unread)),
			Rule:   "O Axion nunca trata dado não lido como normal nem inclui itens com erro no plano automático.",
		})
	}
	if mp.FormFactor == "notebook" {
		out = append(out, Guardrail{
			ID:     "laptop.base",
			Title:  "Proteção de notebook ativa",
			Reason: "Chassis portátil / bateria detectados.",
			Rule:   "Plano Desempenho Máximo (Ultimate) bloqueado, hibernação preservada e Core Parking mantido para evitar calor excessivo.",
		})
	}
	if mp.FormFactor == "notebook" && f.Power.OnBattery {
		out = append(out, Guardrail{
			ID:     "laptop.battery",
			Title:  "Notebook operando na bateria",
			Reason: "Carregador desconectado no momento da análise.",
			Rule:   "Ajustes exclusivos da tomada são pulados para não gravar a sobreposição errada na bateria.",
		})
	}
	if mp.FormFactor == "notebook" && mp.ThermalState == "quente" {
		out = append(out, Guardrail{
			ID:     "laptop.thermal",
			Title:  "Freio térmico em notebook",
			Reason: "Sensores mostram redução de clock ou temperatura elevada.",
			Rule:   "Modo de energia \"Melhor desempenho\" é rebaixado para opcional para evitar agravar thermal throttling.",
		})
	}
	if mp.GPUTopology == "hibrida_optimus" {
		out = append(out, Guardrail{
			ID:     "gpu.hybrid",
			Title:  "Notebook com GPU híbrida (iGPU + dedicada)",
			Reason: "Gráficos integrados e placa dedicada coexistem no sistema.",
			Rule:   "O Axion não mexe em chaves ocultas de driver e orienta verificar MUX/GPU preferida no painel gráfico.",
		})
	}
	if f.CPU.IsDualCCDX3D {
		out = append(out, Guardrail{
			ID:     "cpu.x3d.dual",
			Title:  "Proteção Ryzen X3D de 2 CCDs",
			Reason: f.CPU.Name + " usa estacionamento de núcleos para direcionar jogos ao CCD com 3D V-Cache.",
			Rule:   "Desativar Core Parking fica bloqueado; Equilibrado + Modo de Jogo ficam priorizados.",
		})
	}
	if f.CPU.IsIntelHybrid {
		out = append(out, Guardrail{
			ID:     "cpu.intel.hybrid",
			Title:  "Proteção Intel híbrida (P-cores / E-cores)",
			Reason: f.CPU.Name + " depende do Thread Director / estacionamento entre núcleos eficientes e de desempenho.",
			Rule:   "Não força afinidade fixa por núcleo nem desativa o estacionamento padrão.",
		})
	}
	if f.RequiresVBS() {
		out = append(out, Guardrail{
			ID:     "anticheat.vbs",
			Title:  "Proteção de anti-cheat (VBS / HVCI)",
			Reason: "FACEIT/Vanguard detectado ou estado de anti-cheats não lido.",
			Rule:   "Desligar VBS ou Integridade de Memória permanece bloqueado para não impedir o acesso às partidas.",
		})
	}
	if f.Management.Managed() {
		out = append(out, Guardrail{
			ID:     "env.managed",
			Title:  "Ambiente gerenciado (Domínio / MDM)",
			Reason: "Políticas corporativas ou escolares ativas.",
			Rule:   "Políticas de rede, Windows Update e segurança corporativa nunca são sobrescritas à força.",
		})
	}
	if prof.ID == profile.Dev || f.Security.VMPEnabled {
		out = append(out, Guardrail{
			ID:     "dev.virtualization",
			Title:  "Preservação de WSL 2 / Hyper-V",
			Reason: "Virtual Machine Platform ativo ou perfil Programação selecionado.",
			Rule:   "Recursos de virtualização nunca são desativados pelo plano automático.",
		})
	}
	switch goal.ID {
	case GoalEfficiency:
		out = append(out, Guardrail{
			ID:     "goal.efficiency",
			Title:  "Objetivo: silêncio, temperatura e bateria",
			Reason: "Filtro de objetivo selecionado pelo usuário.",
			Rule:   "Ajustes que mantêm energia de barramento/CPU/GPU elevada são retirados do plano automático.",
		})
	case GoalStability:
		out = append(out, Guardrail{
			ID:     "goal.stability",
			Title:  "Objetivo: estabilidade, limpeza e correções",
			Reason: "Filtro de objetivo selecionado pelo usuário.",
			Rule:   "Apenas correções de resíduos, segurança, privacidade e plano de energia exigido pelo hardware entram no plano.",
		})
	}
	return out
}

func scoreTweaks(
	f *facts.Facts,
	states map[string]tweaks.State,
	cat *tweaks.Catalog,
	mp MachineProfile,
	bottlenecks []Bottleneck,
	prof profile.Info,
	goal GoalInfo,
) (rec []PlanItem, opt []PlanItem, prot []ProtectedItem) {
	bSet := map[string]bool{}
	for _, b := range bottlenecks {
		bSet[b.Axis] = true
	}

	powerCostIDs := map[string]bool{
		"power.mode.best":     true,
		"power.pcie.aspm":     true,
		"power.usb.suspend":   true,
		"power.plan.high":     true,
		"power.plan.ultimate": true,
		"power.coreparking":   true,
	}
	stabilityCategories := map[string]bool{
		"correcoes":   true,
		"privacidade": true,
		"update":      true,
	}

	for _, tw := range cat.All() {
		st, ok := states[tw.ID]
		if !ok || !st.Applicable || st.Status == "on" || st.Status == "na" || st.Status == "error" {
			continue
		}

		// Record blocked or non-recommended items transparently in Protected.
		if st.Rec.Level == tweaks.RecBlocked {
			prot = append(prot, ProtectedItem{ID: tw.ID, Title: tw.Title, Reason: st.Rec.Reason, Status: "bloqueado"})
			continue
		}
		if st.Rec.Level == tweaks.RecNo {
			prot = append(prot, ProtectedItem{ID: tw.ID, Title: tw.Title, Reason: st.Rec.Reason, Status: "nao_recomendado"})
			continue
		}

		axis, base := baseAxisAndScore(tw, st, f, mp, bSet, goal)
		why := st.Rec.Reason

		// Goal: Efficiency suppresses power-raising tweaks on every machine.
		if goal.ID == GoalEfficiency && powerCostIDs[tw.ID] {
			prot = append(prot, ProtectedItem{
				ID:     tw.ID,
				Title:  tw.Title,
				Reason: "retirado pelo objetivo \"Silêncio, temperatura e bateria\" para evitar aumento de consumo e calor",
				Status: "protegido",
			})
			continue
		}

		// Goal: Stability keeps only fixes, privacy, safe updates, file extensions
		// and hardware-required Balanced plan.
		if goal.ID == GoalStability {
			keep := stabilityCategories[tw.Category] || tw.ID == "ui.fileext" ||
				(tw.ID == "power.plan.balanced" && (f.CPU.IsDualCCDX3D || mp.FormFactor == "notebook"))
			if !keep {
				prot = append(prot, ProtectedItem{
					ID:     tw.ID,
					Title:  tw.Title,
					Reason: "fora do objetivo \"Estabilidade, limpeza e correções\"",
					Status: "protegido",
				})
				continue
			}
		}

		// Thermal guardrail: on hot laptops, downgrade Best Performance mode to optional.
		thermalDowngrade := mp.FormFactor == "notebook" && mp.ThermalState == "quente" && tw.ID == "power.mode.best"
		if thermalDowngrade {
			why = "rebaixado para opcional: sensores indicam aquecimento/limite térmico neste notebook; ative apenas se as temperaturas estiverem controladas"
			opt = append(opt, makePlanItem(tw, st, true, base-25, axis, why))
			continue
		}

		// Profile gate (mirrors app.recommendedFor).
		if informedWhy := prof.Informed(tw.ID); informedWhy != "" {
			if tw.OptionalEligible() {
				opt = append(opt, makePlanItem(tw, st, true, base-15, axis, informedWhy))
			}
			continue
		}
		if !prof.TweakCounts(tw.ID, tw.Category) {
			if tw.OptionalEligible() {
				whyOff := "só faz diferença em jogo, por isso fica opcional no perfil " + prof.Title + "; marque apenas se jogar neste PC"
				opt = append(opt, makePlanItem(tw, st, true, base-20, axis, whyOff))
			}
			continue
		}

		if tw.Recommendable() && st.Rec.Level == tweaks.RecYes {
			rec = append(rec, makePlanItem(tw, st, false, base, axis, why))
		} else if tw.OptionalEligible() && st.Rec.Level == tweaks.RecNeutral {
			opt = append(opt, makePlanItem(tw, st, true, base, axis, why))
		}
	}

	sortItems(rec)
	sortItems(opt)
	sort.SliceStable(prot, func(i, j int) bool { return prot[i].Title < prot[j].Title })
	return rec, opt, prot
}

func baseAxisAndScore(tw *tweaks.Tweak, st tweaks.State, f *facts.Facts, mp MachineProfile, bSet map[string]bool, goal GoalInfo) (string, int) {
	axis := "sistema"
	score := 55
	switch tw.Category {
	case "correcoes":
		axis, score = "correcoes", 92
	case "jogo", "gpu":
		axis, score = "video", 72
	case "energia":
		axis, score = "energia", 68
	case "entrada":
		axis, score = "latencia", 66
	case "rede":
		axis, score = "rede", 65
	case "privacidade", "servicos":
		axis, score = "memoria", 62
	case "interface":
		axis, score = "interface", 54
	case "update":
		axis, score = "estabilidade", 64
	}

	// Machine-specific boosts tied directly to detected bottlenecks.
	switch tw.ID {
	case "game.hpet.fix", "game.boottick.fix", "fix.trim.on":
		score = 99
	case "game.refresh":
		axis = "video"
		score = 97
	case "game.dvr.history":
		axis = "video"
		if f.Gaming.HistoricalRecord {
			score = 91
		} else {
			score = 78
		}
	case "power.plan.balanced":
		axis = "energia"
		if isHighPlan(f.Power) && (mp.FormFactor == "notebook" || f.CPU.IsDualCCDX3D) {
			score = 94
		}
	case "privacy.widgets":
		axis = "memoria"
		if mp.RAMTier == "critica" || mp.RAMTier == "apertada" || mp.LiveRAMUsePct >= 75 || bSet["memoria"] {
			score = 88
		} else {
			score = 68
		}
	case "ui.transparency.off":
		axis = "video"
		if mp.GPUTopology == "integrada" || mp.RAMTier == "critica" || mp.RAMTier == "apertada" {
			score = 64
		}
	case "privacy.ads", "privacy.telemetry", "privacy.websearch":
		if bSet["memoria"] || bSet["inicializacao"] {
			score += 6
		}
	}

	if bSet[axis] && score < 88 {
		score += 10
	}
	if goal.ID == GoalPerformance && (axis == "video" || axis == "latencia" || axis == "energia" || axis == "rede") {
		score += 6
	}
	if tw.Evidence == tweaks.EvHigh {
		score += 3
	}
	if score > 100 {
		score = 100
	}
	if st.Rec.Level == tweaks.RecNeutral && score > 74 {
		score = 74
	}
	return axis, score
}

func makePlanItem(tw *tweaks.Tweak, st tweaks.State, optional bool, score int, axis, why string) PlanItem {
	prio := "Recomendado"
	switch {
	case optional:
		prio = "Opcional"
	case score >= 88:
		prio = "Prioridade alta"
	}
	return PlanItem{
		ID:            tw.ID,
		Title:         tw.Title,
		Summary:       tw.Summary,
		Category:      tw.Category,
		CategoryTitle: categoryTitle(tw.Category),
		Rec:           st.Rec.Level.String(),
		Reason:        why,
		Evidence:      tw.Evidence.String(),
		Risk:          tw.Risk.String(),
		Reboot:        tw.Reboot.String(),
		Optional:      optional,
		Checked:       !optional,
		Score:         score,
		Priority:      prio,
		Axis:          axis,
		WhyThisPC:     why,
	}
}

func sortItems(items []PlanItem) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Score != items[j].Score {
			return items[i].Score > items[j].Score
		}
		return items[i].ID < items[j].ID
	})
}

func buildGuided(f *facts.Facts, mp MachineProfile, bottlenecks []Bottleneck, prof profile.Info, ctx Context) []GuidedAction {
	if f == nil {
		return nil
	}
	var out []GuidedAction

	if mp.DriverBasic || mp.GPUTopology == "sem_driver" {
		out = append(out, GuidedAction{
			ID:      "guided.driver",
			Title:   "Instalar driver oficial da placa de vídeo",
			Summary: "O Windows está no adaptador básico. Sem o driver do fabricante não há aceleração nem taxa máxima.",
			Page:    "drivers",
			Label:   "Abrir Drivers",
		})
	}
	if mp.GPUTopology == "hibrida_optimus" && prof.Gaming {
		out = append(out, GuidedAction{
			ID:      "guided.hybrid_gpu",
			Title:   "Confirmar GPU dedicada nos jogos (Optimus / MUX)",
			Summary: "Este notebook tem GPU integrada + dedicada. Verifique nos Elementos gráficos do Windows / painel da GPU se seus jogos usam a placa de alto desempenho.",
			Page:    "diagnostico",
			Label:   "Ver diagnóstico de vídeo",
		})
	}
	if mp.ThermalState == "quente" {
		out = append(out, GuidedAction{
			ID:      "guided.thermal",
			Title:   "Controlar temperatura antes de forçar energia",
			Summary: "Sensores detectaram limite térmico ativo. Limpe saídas de ar, use base elevada e avalie na página Desempenho antes de elevar carga.",
			Page:    "desempenho",
			Label:   "Ver sensores térmicos",
		})
	}

	bSet := map[string]bool{}
	for _, b := range bottlenecks {
		bSet[b.Axis] = true
	}

	if bSet["inicializacao"] || bSet["memoria"] || ctx.StartupSuggest > 0 {
		out = append(out, GuidedAction{
			ID:      "guided.startup",
			Title:   "Enxugar programas na inicialização",
			Summary: "Com memória apertada ou boot lento, desativar atualizadores e apps ociosos libera RAM real sem risco (reversível a qualquer momento).",
			Page:    "inicializacao",
			Label:   "Abrir Inicialização",
		})
	}
	if mp.StorageTier == "hdd" {
		out = append(out, GuidedAction{
			ID:      "guided.hdd_upgrade",
			Title:   "Windows em HDD mecânico: maior ganho é hardware (SSD)",
			Summary: "Nenhum ajuste de Registro compensa a latência de leitura de um HDD; usar SSD para o sistema e pagefile reduz drasticamente travamentos.",
			Page:    "saude",
			Label:   "Ver saúde dos discos",
		})
	}
	if mp.LowFreeSpace || f.TempBytes >= 1*(1<<30) {
		out = append(out, GuidedAction{
			ID:      "guided.cleanup",
			Title:   fmt.Sprintf("Liberar arquivos temporários (%.1f GB detectados)", float64(f.TempBytes)/(1<<30)),
			Summary: "Limpar temporários seguros e checar o Sensor de Armazenamento mantém espaço livre para atualizações e memória virtual.",
			Page:    "limpeza",
			Label:   "Abrir Limpeza",
		})
	}
	if !f.IsLaptop() && f.RAM.ConfiguredMTs > 0 && len(f.RAM.Modules) > 0 && (f.RAM.Type == "DDR4" && f.RAM.ConfiguredMTs <= 2666 || f.RAM.Type == "DDR5" && f.RAM.ConfiguredMTs <= 4800) && (prof.Gaming || prof.Perf) {
		out = append(out, GuidedAction{
			ID:      "guided.bios_xmp",
			Title:   "Conferir perfil XMP/EXPO na BIOS",
			Summary: fmt.Sprintf("Memória %s operando a %d MT/s; confira no Guia de BIOS se o kit possui perfil mais rápido.", f.RAM.Type, f.RAM.ConfiguredMTs),
			Page:    "bios",
			Label:   "Ver guia de BIOS",
		})
	}
	if prof.ID == profile.Dev && f.OS.IsWin11 && f.OS.Build >= 22631 && f.HasSSD() {
		hasReFS := false
		for _, v := range f.Volumes {
			if strings.EqualFold(strings.TrimSpace(v.FS), "ReFS") {
				hasReFS = true
				break
			}
		}
		if !hasReFS {
			out = append(out, GuidedAction{
				ID:      "guided.devdrive",
				Title:   "Considerar Dev Drive (ReFS) para builds",
				Summary: "No Windows 11 23H2+, colocar repositórios e caches de pacotes num Dev Drive ativa o modo de desempenho do Defender.",
				Page:    "diagnostico",
				Label:   "Ver detalhes",
			})
		}
	}
	if bSet["rede"] {
		out = append(out, GuidedAction{
			ID:      "guided.network",
			Title:   "Diagnosticar rede e DNS",
			Summary: "Teste latência sob carga (bufferbloat) e compare seu servidor DNS antes de mexer em configurações avançadas.",
			Page:    "rede",
			Label:   "Abrir Rede e ping",
		})
	}
	return out
}

func buildVerify(mp MachineProfile, prof profile.Info, ctx Context) []VerifyStep {
	if prof.Gaming {
		gameLabel := "seu jogo instalado"
		if len(ctx.Games) > 0 {
			gameLabel = strings.Join(ctx.Games[:minInt(len(ctx.Games), 2)], " / ")
		}
		steps := []VerifyStep{
			{
				Title:  "Comparar FPS médio e 1% low antes e depois",
				Detail: "Meça em " + gameLabel + " na página Desempenho para confirmar se houve ganho real (ou reverta o que não ajudou).",
				Page:   "desempenho",
			},
			{
				Title:  "Validar estabilidade de rede sob carga",
				Detail: "Verifique jitter e perda de pacotes no teste de rede, especialmente se joga via Wi-Fi.",
				Page:   "rede",
			},
		}
		if mp.ThermalState == "quente" {
			steps = append(steps, VerifyStep{
				Title:  "Monitorar limites térmicos após a sessão",
				Detail: "Como foram vistos sinais térmicos, acompanhe temperaturas e clocks sustentados durante 10–15 minutos.",
				Page:   "desempenho",
			})
		}
		return steps
	}

	if prof.ID == profile.Dev {
		return []VerifyStep{
			{
				Title:  "Conferir pressão de memória e tempo de boot",
				Detail: "Reanalise após o próximo reinício para comparar o tempo de pós-login na Avaliação completa e a RAM disponível.",
				Page:   "avaliacao",
			},
		}
	}

	return []VerifyStep{
		{
			Title:  "Comparar tempo de boot e qualidade de chamadas",
			Detail: "Na Avaliação completa, acompanhe a redução do pós-login (apps de inicialização) e as metas de rede para chamadas.",
			Page:   "avaliacao",
		},
	}
}

func buildSummary(r Report) string {
	form := "Computador"
	switch r.Machine.FormFactor {
	case "notebook":
		form = "Notebook"
	case "desktop":
		form = "Desktop"
	case "nao_lido":
		form = "Máquina (leitura parcial)"
	}
	nRec := len(r.Recommended)
	nOpt := len(r.Optional)
	nBot := len(r.Bottlenecks)
	nProt := len(r.Guardrails)

	return fmt.Sprintf(
		"%s no perfil %s com objetivo \"%s\": %d gargalo(s) detectado(s), %d proteção(ões) ativa(s), %d ajuste(s) recomendado(s) e %d opcional(is) prontos para revisar.",
		form, r.Profile.Title, r.Goal.Title, nBot, nProt, nRec, nOpt,
	)
}

func isHighPlan(pw facts.PowerInfo) bool {
	if strings.EqualFold(pw.ActiveScheme, sys.SchemeHighPerformance) ||
		strings.EqualFold(pw.ActiveScheme, sys.SchemeUltimateTemplate) {
		return true
	}
	name := strings.ToLower(pw.ActiveName)
	return strings.Contains(name, "alto desempenho") ||
		strings.Contains(name, "high performance") ||
		strings.Contains(name, "desempenho máximo") ||
		strings.Contains(name, "ultimate performance")
}

func nonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
