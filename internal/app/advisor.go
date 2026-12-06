package app

import (
	"fmt"

	"axion/internal/advisor"
	"axion/internal/startup"
	"axion/internal/sys"
)

func (a *App) startupSuggestCount() int {
	n := 0
	for _, it := range startup.List(a.P, sys.TrustedEnv(a.P.Native.Paths())) {
		if it.Enabled && it.Verdict == startup.Disable {
			n++
		}
	}
	return n
}

func (a *App) goal() string {
	a.mu.RLock()
	id := a.settings.Goal
	a.mu.RUnlock()
	return advisor.NormalizeGoal(id)
}

// SetGoal stores the user's optimization goal for the adaptive advisor.
func (a *App) SetGoal(id string) error {
	if !advisor.ValidGoal(id) {
		return fmt.Errorf("%w: objetivo desconhecido", errBadRequest)
	}
	return a.UpdateSettings(func(s *Settings) { s.Goal = id })
}

// Advisor builds the machine-specific adaptive optimization plan from the last
// scan, current states, installed games and chosen profile + goal. An optional
// goalOverride lets the UI preview another goal before saving it.
func (a *App) Advisor(goalOverride string) (advisor.Report, error) {
	f := a.Facts()
	if f == nil {
		return advisor.Report{}, ErrNoScan
	}
	resolvedGoal := a.goal()
	if goalOverride != "" {
		if !advisor.ValidGoal(goalOverride) {
			return advisor.Report{}, fmt.Errorf("%w: objetivo desconhecido", errBadRequest)
		}
		resolvedGoal = goalOverride
	}

	var gameNames []string
	gms, _ := a.Games()
	for _, g := range gms {
		if g.Name != "" {
			gameNames = append(gameNames, g.Name)
		}
	}

	a.mu.RLock()
	hasOBS := a.meas != nil && a.meas.OBS != nil
	a.mu.RUnlock()

	startupSuggest := a.startupSuggestCount()

	ctx := advisor.Context{
		ProfileID:      a.profile().ID,
		Goal:           resolvedGoal,
		Games:          gameNames,
		HasOBS:         hasOBS,
		StartupSuggest: startupSuggest,
	}
	return advisor.Synthesize(f, a.Report(), a.States(), a.Engine.Catalog, ctx), nil
}
