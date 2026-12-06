package diag_test

import (
	"strings"
	"testing"
	"time"

	"axion/internal/diag"
	"axion/internal/facts"
	"axion/internal/profile"
)

func TestWorkBootTimeMeasurement(t *testing.T) {
	now := time.Now()

	// Fast boot (28s total, 18s main, 10s post-boot) -> SevGood in Work and Dev.
	fFast := &facts.Facts{
		Health: facts.HealthInfo{
			Boot: facts.BootHealth{
				Read: true,
				Samples: []facts.BootSample{
					{At: now, TotalMs: 28000, MainMs: 18000},
				},
			},
		},
	}
	for _, profID := range []string{profile.Work, profile.Dev} {
		fs, _ := diag.Measurement(fFast, profID, nil, nil)
		rep := diag.Score(fs)
		checkCertainty(t, "boot-fast-"+profID, rep.Findings)
		x := find(rep, "meas.boot")
		if x == nil || x.Severity != diag.SevGood {
			t.Fatalf("perfil %s com boot de 28s deveria emitir meas.boot good, obtive %+v", profID, x)
		}
	}

	// Slow boot (105s total, 43s main, 62s post-boot) + slow startup app -> SevWarning + Startup action.
	fSlow := &facts.Facts{
		Health: facts.HealthInfo{
			Boot: facts.BootHealth{
				Read:     true,
				SlowRead: true,
				Samples: []facts.BootSample{
					{At: now, TotalMs: 105000, MainMs: 43000, Degraded: true},
				},
				Slow: []facts.BootApp{
					{Name: "HeavyUpdater.exe", Boots: 3, WorstMs: 8500},
				},
			},
		},
	}
	fsSlow, _ := diag.Measurement(fSlow, profile.Work, nil, nil)
	repSlow := diag.Score(fsSlow)
	checkCertainty(t, "boot-slow", repSlow.Findings)
	xSlow := find(repSlow, "meas.boot")
	if xSlow == nil || xSlow.Severity != diag.SevWarning || xSlow.Certainty != diag.CertPossible {
		t.Fatalf("boot lento deveria emitir meas.boot warning+possivel, obtive %+v", xSlow)
	}
	if !strings.Contains(xSlow.Evidence, "HeavyUpdater.exe") {
		t.Errorf("evidência deveria citar app lento do boot: %s", xSlow.Evidence)
	}
	if len(xSlow.Actions) == 0 || xSlow.Actions[0].Page != "inicializacao" {
		t.Errorf("meas.boot lento deveria oferecer ação para a página inicializacao: %+v", xSlow.Actions)
	}

	// Gaming profile should NOT emit meas.boot (gaming measures FPS/net/mouse).
	fsGame, _ := diag.Measurement(fSlow, profile.Competitive, nil, nil)
	if x := find(diag.Score(fsGame), "meas.boot"); x != nil {
		t.Errorf("perfil competitivo não deveria emitir meas.boot: %+v", x)
	}

	// Unread boot log must emit nothing and add boot time to missing.
	fUnread := &facts.Facts{
		Boot: facts.BootInfo{FwPOSTms: 6200},
		Health: facts.HealthInfo{
			Boot: facts.BootHealth{
				Read:    false,
				Samples: []facts.BootSample{{At: now, TotalMs: 20000, MainMs: 12000}},
			},
		},
	}
	fsUnread, missingUnread := diag.Measurement(fUnread, profile.Work, nil, nil)
	if x := find(diag.Score(fsUnread), "meas.boot"); x != nil {
		t.Errorf("Health.Boot.Read=false não pode gerar meas.boot: %+v", x)
	}
	if !containsText(missingUnread, "tempo de inicialização") {
		t.Errorf("Health.Boot.Read=false deveria registrar tempo de inicialização em missing, veio %v", missingUnread)
	}

	// Post-login > 20 s even with TotalMs <= 45 s must trigger SevInfo, and
	// firmware POST time must be explicitly labelled as the last boot's metric.
	fPostBand := &facts.Facts{
		Boot: facts.BootInfo{FwPOSTms: 5400},
		Health: facts.HealthInfo{
			Boot: facts.BootHealth{
				Read: true,
				Samples: []facts.BootSample{
					{At: now, TotalMs: 40000, MainMs: 15000}, // post = 25s (> 20s)
				},
			},
		},
	}
	fsPost, missingPost := diag.Measurement(fPostBand, profile.Work, nil, nil)
	repPost := diag.Score(fsPost)
	checkCertainty(t, "boot-post-band", repPost.Findings)
	xPost := find(repPost, "meas.boot")
	if xPost == nil || xPost.Severity != diag.SevInfo {
		t.Fatalf("boot 40s com pós-login de 25s deveria emitir meas.boot info, obtive %+v", xPost)
	}
	if !strings.Contains(xPost.Evidence, "BIOS/POST (último boot)") {
		t.Errorf("evidência deveria rotular BIOS/POST como último boot: %s", xPost.Evidence)
	}
	if containsText(missingPost, "tempo de inicialização") {
		t.Errorf("boot medido não deveria constar em missing: %v", missingPost)
	}
}

func containsText(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
