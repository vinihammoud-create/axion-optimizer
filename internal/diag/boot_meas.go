package diag

import (
	"fmt"
	"strings"

	"axion/internal/facts"
)

func init() {
	// Thresholds (45 s / 90 s total, 20 s / 45 s post-boot) are Axion's own
	// guidelines based on Windows' Diagnostics-Performance Event ID 100/101.
	certRules["meas.boot"] = CertPossible
}

func fmtSec(ms int) string {
	return strings.Replace(fmt.Sprintf("%.1f s", float64(ms)/1000.0), ".", ",", 1)
}

func bootMeasurement(f *facts.Facts, add func(Finding)) bool {
	if f == nil || !f.Health.Boot.Read || len(f.Health.Boot.Samples) == 0 {
		return false
	}
	b := f.Health.Boot.Samples[0]
	if b.TotalMs <= 0 {
		return false
	}
	total := b.TotalMs
	main := b.MainMs
	post := 0
	if main > 0 && total > main {
		post = total - main
	}

	var parts []string
	parts = append(parts, "total "+fmtSec(total))
	if main > 0 {
		parts = append(parts, "sistema "+fmtSec(main))
	}
	if post > 0 {
		parts = append(parts, "pós-login (apps na inicialização) "+fmtSec(post))
	}
	if f.Boot.FwPOSTms > 0 {
		parts = append(parts, "BIOS/POST (último boot) "+fmtSec(f.Boot.FwPOSTms))
	}
	ev := "Último boot registrado pelo Windows (Diagnostics-Performance, evento 100): " + strings.Join(parts, " · ") + "."
	if !b.At.IsZero() {
		ev = fmt.Sprintf("Boot de %s (Diagnostics-Performance, evento 100): %s.", b.At.Local().Format("02/01 15:04"), strings.Join(parts, " · "))
	}
	if f.Health.Boot.SlowRead && len(f.Health.Boot.Slow) > 0 {
		var names []string
		for i, a := range f.Health.Boot.Slow {
			if i >= 3 {
				break
			}
			names = append(names, fmt.Sprintf("%s (+%s)", a.Name, fmtSec(a.WorstMs)))
		}
		ev += " Programas lentos no boot: " + strings.Join(names, ", ") + "."
	}

	act := []Action{{Kind: "page", Label: "Ver programas na inicialização", Page: "inicializacao"}}
	switch {
	case total > 90000 || post > 45000 || b.Degraded:
		add(Finding{
			ID:          "meas.boot",
			Severity:    SevWarning,
			Title:       "Inicialização lenta do Windows (" + fmtSec(total) + ")",
			Evidence:    ev,
			Explanation: "Um tempo total acima de 90 s (ou pós-login acima de 45 s, critério do Axion, ou boot marcado como degradado pelo Windows) costuma vir de muitos programas iniciando com o Windows ou disco mecânico. Desative o que não precisa na página Inicialização e compare no próximo boot.",
			Actions:     act,
		})
	case total > 45000 || post > 20000:
		add(Finding{
			ID:          "meas.boot",
			Severity:    SevInfo,
			Title:       "Inicialização do Windows em " + fmtSec(total),
			Evidence:    ev,
			Explanation: "O Axion sinaliza como informativo quando o boot passa de 45 s no total ou de 20 s no pós-login, que mostra quanto os programas de inicialização demoram após entrar na área de trabalho. Se quiser acelerar, revise a página Inicialização e compare após reiniciar.",
			Actions:     act,
		})
	default:
		add(Finding{
			ID:       "meas.boot",
			Severity: SevGood,
			Title:    "Inicialização do Windows em " + fmtSec(total),
			Evidence: ev,
		})
	}
	return true
}
