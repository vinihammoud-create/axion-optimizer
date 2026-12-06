package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"axion/internal/sys"
	"axion/internal/tweaks"
)

type failAfterFirstReg struct {
	sys.Registry
	failName string
	seen     int
}

func (r *failAfterFirstReg) GetValue(path, name string) (sys.RegValue, error) {
	if strings.EqualFold(name, r.failName) {
		r.seen++
		if r.seen > 1 {
			return sys.RegValue{}, errors.New("acesso negado (simulado)")
		}
	}
	return r.Registry.GetValue(path, name)
}

// TestUnreadTweakExcludedFromPlans proves that a tweak whose current state
// failed to read (Status == "error") is never included in one-click plans,
// selection imports, or the SSD quick-fix buttons.
func TestUnreadTweakExcludedFromPlans(t *testing.T) {
	m, c := setupServer(t)
	m.Reg = &failAfterFirstReg{Registry: m.Reg, failName: "DisableTaskOffload"}

	var j Job
	c.json("POST", "/api/scan", map[string]any{}, &j)
	if done := c.wait(j.ID); done.Status != JobDone {
		t.Fatalf("scan falhou: %+v", done)
	}

	const id = "fix.tcp.taskoffload"
	st := c.s.App.States()[id]
	if st.Status != "error" {
		t.Fatalf("esperava %s em estado 'error' após falha de leitura, obtive %q", id, st.Status)
	}

	for _, tier := range []string{TierRecommended, TierComplete} {
		plan, err := c.s.App.BuildPlan(tier, "")
		if err != nil {
			t.Fatalf("BuildPlan(%s): %v", tier, err)
		}
		for _, it := range plan.Items {
			if it.ID == id {
				t.Errorf("BuildPlan(%s) incluiu %s mesmo com status 'error' (não lido)", tier, id)
			}
		}
	}

	raw, err := json.Marshal(SelectionFile{
		Format:        SelectionFormat,
		FormatVersion: SelectionFormatVersion,
		AxionVersion:  "test",
		IDs:           []string{id},
	})
	if err != nil {
		t.Fatal(err)
	}
	imp, err := c.s.App.ImportSelection(SelectionImportRequest{Content: string(raw)})
	if err != nil {
		t.Fatalf("ImportSelection: %v", err)
	}
	for _, it := range imp.Plan.Items {
		if it.ID == id {
			t.Errorf("ImportSelection incluiu %s no plano mesmo com status 'error'", id)
		}
	}
	var skippedMsg string
	for _, sk := range imp.Skipped {
		if sk.ID == id {
			skippedMsg = sk.Reason
		}
	}
	if !strings.Contains(skippedMsg, "não foi possível ler") {
		t.Errorf("ImportSelection.Skipped[%s] = %q; esperava motivo explicando erro de leitura", id, skippedMsg)
	}

	// SSD quick-fix buttons must also stay off when a fix state could not be read.
	c.s.App.mu.Lock()
	c.s.App.states["fix.trim.on"] = tweaks.State{ID: "fix.trim.on", Applicable: true, Status: "error"}
	c.s.App.mu.Unlock()
	if ssd := c.s.App.SSD(context.Background()); ssd.FixTrim {
		t.Error("SSD().FixTrim = true mesmo com fix.trim.on em status 'error'")
	}
}
