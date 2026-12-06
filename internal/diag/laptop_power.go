package diag

import (
	"strings"

	"axion/internal/facts"
	"axion/internal/sys"
	"axion/internal/tweaks"
)

var srcModernStandby = tweaks.Source{
	Title: "Microsoft Learn — Modern Standby (S0 low power idle e plano Equilibrado)",
	URL:   "https://learn.microsoft.com/windows-hardware/design/device-experiences/modern-standby",
}

var srcPowerSliderDiag = tweaks.Source{
	Title: "Microsoft Learn — Customizar o controle deslizante / Modo de energia do Windows",
	URL:   "https://learn.microsoft.com/windows-hardware/customize/desktop/customize-power-slider",
}

func init() {
	certRules["power.laptop.highplan"] = CertConfirmed
	certRules["power.laptop.battery.mode"] = CertPossible
	certRules["power.laptop.modernstandby"] = CertNormal
	rules = append(rules, laptopPowerRules)
}

func isHighPowerPlan(pw facts.PowerInfo) bool {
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

func laptopPowerRules(f *facts.Facts, st map[string]tweaks.State, add func(Finding)) {
	if f == nil || !f.Power.IsLaptop {
		return
	}
	pw := f.Power

	// 1. Notebook using High Performance / Ultimate scheme instead of Balanced.
	if pw.ActiveScheme != "" && isHighPowerPlan(pw) {
		var acts []Action
		if tweakOff(st, "power.plan.balanced") {
			acts = append(acts, fixTweaks("Voltar ao plano Equilibrado", "power.plan.balanced"))
		}
		ev := "Plano ativo: " + pw.ActiveName
		if pw.ActiveName == "" {
			ev = "Plano ativo: " + pw.ActiveScheme
		}
		if pw.OnBattery {
			ev += " (na bateria)."
		} else {
			ev += "."
		}
		add(Finding{
			ID:          "power.laptop.highplan",
			Area:        AreaDesempenho,
			Severity:    SevWarning,
			Title:       "Notebook usando plano de energia de alto consumo",
			Evidence:    ev,
			Explanation: "Em notebooks, os planos Alto desempenho e Desempenho Máximo aumentam calor, ruído de ventoinha e gasto de bateria sem ganho comprovado em relação ao plano Equilibrado com Modo de energia \"Melhor desempenho\" na tomada.",
			Actions:     acts,
			Sources:     []tweaks.Source{srcPowerSliderDiag},
		})
	}

	// 2. Battery power mode left at Best Performance.
	if strings.EqualFold(pw.OverlayDC, sys.OverlayBestPerformance) {
		var acts []Action
		if pw.OnBattery && tweakOff(st, "power.mode.battery.balanced") {
			acts = append(acts, fixTweaks("Usar Modo Equilibrado na bateria", "power.mode.battery.balanced"))
		}
		expl := "Na bateria, o modo \"Melhor desempenho\" eleva o consumo sem necessidade para tarefas comuns. Deixar a bateria em \"Equilibrado\" (ou \"Melhor eficiência\") preserva a autonomia mantendo \"Melhor desempenho\" apenas quando o carregador está conectado."
		if !pw.OnBattery {
			expl += " Para alterar pelo Axion, desconecte o carregador ou mude em Configurações > Sistema > Energia e bateria."
		}
		add(Finding{
			ID:          "power.laptop.battery.mode",
			Area:        AreaDesempenho,
			Severity:    SevInfo,
			Title:       "Modo de energia na bateria está em \"Melhor desempenho\"",
			Evidence:    "Sobreposição DC (bateria): Melhor desempenho.",
			Explanation: expl,
			Actions:     acts,
			Sources:     []tweaks.Source{srcPowerSliderDiag},
		})
	}

	// 3. Modern Standby (S0ix) notebook exposing only Balanced scheme: clear context.
	onlyBalanced := len(pw.Schemes) == 1 && strings.EqualFold(pw.Schemes[0].GUID, sys.SchemeBalanced)
	if pw.ModernStandbyRead && pw.ModernStandby && onlyBalanced {
		add(Finding{
			ID:          "power.laptop.modernstandby",
			Area:        AreaEstab,
			Severity:    SevGood,
			Title:       "Notebook com Modern Standby (S0ix): usa plano Equilibrado com Modo de energia",
			Evidence:    "SYSTEM_POWER_CAPABILITIES.AoAc = 1; o Windows expõe apenas o plano Equilibrado.",
			Explanation: "Neste modelo de suspensão moderna, a Microsoft substitui os planos clássicos (Alto desempenho) pelo Modo de energia em Configurações > Energia e bateria. Não é necessário criar planos ocultos: use \"Melhor desempenho\" na tomada e \"Equilibrado\" na bateria.",
			Sources:     []tweaks.Source{srcModernStandby, srcPowerSliderDiag},
		})
	}
}
