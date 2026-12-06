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
	if ctx.Err() != nil {
		return nil
	}
	skipList := a.skippedParts()
	if a.QuickCollector != nil {
		f, err := a.QuickCollector(ctx, skipList)
		if err != nil || ctx.Err() != nil || f == nil {
			return nil
		}
		a.quickFacts = f
		return f
	}
	// When an out-of-process Collector is configured without QuickCollector
	// (tests or fallback), never run native hardware probes inside the UI
	// process: wait for the isolated scan.
	if a.Collector != nil || a.P == nil {
		return nil
	}
	skip := map[string]bool{}
	for _, s := range skipList {
		skip[s] = true
	}
	f := collect.QuickHardwareWith(ctx, a.P, collect.Options{Skip: skip})
	if ctx.Err() != nil || f == nil {
		return nil
	}
	a.quickFacts = f
	return a.quickFacts
}
