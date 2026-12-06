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

	// Unread boot log must emit nothing.
	fUnread := &facts.Facts{
		Health: facts.HealthInfo{
			Boot: facts.BootHealth{
				Read:    false,
				Samples: []facts.BootSample{{At: now, TotalMs: 20000, MainMs: 12000}},
			},
		},
	}
	fsUnread, _ := diag.Measurement(fUnread, profile.Work, nil, nil)
	if x := find(diag.Score(fsUnread), "meas.boot"); x != nil {
		t.Errorf("Health.Boot.Read=false não pode gerar meas.boot: %+v", x)
	}
}
