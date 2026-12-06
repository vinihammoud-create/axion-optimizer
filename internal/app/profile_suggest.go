package app

import (
	"context"

	"axion/internal/collect"
	"axion/internal/facts"
	"axion/internal/profile"
)

// DetectedProfile classifies the machine and returns a suggested starting
// profile. After a full scan it uses the full Facts; before the first scan it
// runs collect.QuickHardware once (read-only, cached) so the first-run picker
// already recognizes desktop vs notebook and modest vs gaming hardware.
func (a *App) DetectedProfile(ctx context.Context) profile.Suggestion {
	f := a.Facts()
	if f == nil {
		f = a.quickHardware(ctx)
	}
	var hints profile.Hints
	a.gmu.RLock()
	hints.GamesCount = len(a.games)
	a.gmu.RUnlock()

	a.mu.RLock()
	if a.meas != nil && a.meas.OBS != nil {
		hints.HasOBS = true
	}
	a.mu.RUnlock()

	return profile.Suggest(f, hints)
}

func (a *App) quickHardware(ctx context.Context) *facts.Facts {
	a.quickMu.Lock()
	defer a.quickMu.Unlock()
	if a.quickFacts != nil {
		return a.quickFacts
	}
	if a.P == nil {
		return nil
	}
	a.quickFacts = collect.QuickHardware(ctx, a.P)
	return a.quickFacts
}
