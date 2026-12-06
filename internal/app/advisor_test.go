package app

import (
	"os"
	"testing"

	"axion/internal/advisor"
	"axion/internal/profile"
)

func TestAdvisorAPIEndpointAndGoalPersistence(t *testing.T) {
	_, c := setupServer(t)

	// Before first scan: 409 conflict (ErrNoScan).
	if code, _ := c.do("GET", "/api/advisor", nil, nil); code != 409 {
		t.Fatalf("GET /api/advisor sem análise deveria retornar 409, obtive %d", code)
	}

	var j Job
	c.json("POST", "/api/scan", map[string]any{}, &j)
	if done := c.wait(j.ID); done.Status != JobDone {
		t.Fatalf("análise inicial falhou: %+v", done)
	}

	var rep advisor.Report
	c.json("GET", "/api/advisor", nil, &rep)
	if rep.Goal.ID != advisor.GoalAuto {
		t.Errorf("objetivo inicial = %q, esperava %q", rep.Goal.ID, advisor.GoalAuto)
	}
	if rep.Machine.FormFactor == "" || rep.Machine.CPUTier == "" || len(rep.Goals) != 4 {
		t.Errorf("relatório incompleto: %+v", rep)
	}

	// Goal override query param (?goal=autonomia) changes plan without persisting.
	var eff advisor.Report
	c.json("GET", "/api/advisor?goal=autonomia", nil, &eff)
	if eff.Goal.ID != advisor.GoalEfficiency {
		t.Errorf("override ?goal=autonomia = %q", eff.Goal.ID)
	}

	// Invalid goal returns 400.
	if code, _ := c.do("GET", "/api/advisor?goal=invalido", nil, nil); code != 400 {
		t.Errorf("goal inválido na query deveria retornar 400, obtive %d", code)
	}
	if code, _ := c.do("POST", "/api/settings", map[string]any{"goal": "invalido"}, nil); code != 400 {
		t.Errorf("goal inválido em POST /api/settings deveria retornar 400, obtive %d", code)
	}

	// Persist goal + profile via POST /api/settings.
	var st Settings
	c.json("POST", "/api/settings", map[string]any{"profile": profile.Work, "goal": advisor.GoalStability}, &st)
	if st.Goal != advisor.GoalStability || st.Profile != profile.Work {
		t.Errorf("settings não persistiu goal/profile: %+v", st)
	}

	var repAfter advisor.Report
	c.json("GET", "/api/advisor", nil, &repAfter)
	if repAfter.Goal.ID != advisor.GoalStability || repAfter.Profile.ID != profile.Work {
		t.Errorf("advisor não refletiu perfil/objetivo salvos: profile=%q goal=%q", repAfter.Profile.ID, repAfter.Goal.ID)
	}

	// Combining a new profile with an invalid goal must return 400 and leave profile unchanged.
	if code, _ := c.do("POST", "/api/settings", map[string]any{"profile": profile.Creation, "goal": "invalido"}, nil); code != 400 {
		t.Errorf("profile+goal inválido deveria retornar 400, obtive %d", code)
	}
	stUnchanged := c.s.App.Settings()
	if stUnchanged.Profile != profile.Work || stUnchanged.Goal != advisor.GoalStability {
		t.Errorf("erro de validação em goal mutou profile/goal indevidamente: %+v", stUnchanged)
	}

	// Opening /api/advisor must not advance the Startup() "new entries" baseline.
	if c.s.App.startVisit.started {
		t.Error("GET /api/advisor acionou startVisit indevidamente")
	}
	if _, err := os.Stat(c.s.App.startupSeenPath()); !os.IsNotExist(err) {
		t.Errorf("GET /api/advisor criou %s sem o usuário abrir Inicialização", c.s.App.startupSeenPath())
	}
}
