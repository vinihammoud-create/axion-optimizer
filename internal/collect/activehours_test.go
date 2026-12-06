package collect_test

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"axion/internal/collect"
	"axion/internal/diag"
	"axion/internal/sys"
	"axion/internal/sys/mocksys"
)

type failingRegKeyValue struct {
	sys.Registry
	path   string
	name   string
	counts map[string]int
}

func (r failingRegKeyValue) GetValue(path, name string) (sys.RegValue, error) {
	key := strings.ToLower(path + "|" + name)
	if r.counts != nil {
		r.counts[key]++
	}
	if strings.EqualFold(path, r.path) && strings.EqualFold(name, r.name) {
		return sys.RegValue{}, errors.New("acesso negado (simulado)")
	}
	return r.Registry.GetValue(path, name)
}

// TestActiveHoursPolicyReadErrorIsUnread proves that when SetActiveHours=1 is
// present in group policy, a failed read of ActiveHoursStart/End under the
// policy key must mark ActiveHoursRead=false (never emitting a green finding
// with -1/-1), and that active hours values are not read twice per scan.
func TestActiveHoursPolicyReadErrorIsUnread(t *testing.T) {
	m, err := mocksys.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := m.R.SetValue(collect.KeyActiveHoursPolicy, "SetActiveHours", sys.DWord(1)); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	m.Reg = failingRegKeyValue{
		Registry: m.Reg,
		path:     collect.KeyActiveHoursPolicy,
		name:     "ActiveHoursStart",
		counts:   counts,
	}

	f := collect.Collect(context.Background(), m.Platform, nil)
	if f.OS.ActiveHoursRead {
		t.Errorf("ActiveHoursRead = true mesmo com erro lendo %s\\ActiveHoursStart (start=%d end=%d)",
			collect.KeyActiveHoursPolicy, f.OS.ActiveHoursPolicyStart, f.OS.ActiveHoursPolicyEnd)
	}

	rep := diag.Build(f, nil)
	for _, fn := range rep.Findings {
		if fn.ID == "os.activehours" {
			t.Errorf("leitura falha da política de horário ativo não pode virar achado %q (%s: %s)",
				fn.Severity, fn.Title, fn.Evidence)
		}
	}

	k := strings.ToLower(collect.KeyActiveHours + "|ActiveHoursStart")
	if got := counts[k]; got > 1 {
		t.Errorf("%s foi lido %d vezes numa única coleta; esperava no máximo 1", k, got)
	}
}

// TestOversizedQWordDoesNotTriggerSpectreOverride guards against clamping a
// QWORD above math.MaxInt64 into math.MaxInt64 (whose low bits are 0x3), which
// would falsely flag FeatureSettingsOverride as disabling Spectre mitigations.
func TestOversizedQWordDoesNotTriggerSpectreOverride(t *testing.T) {
	m, err := mocksys.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const keyMem = `HKLM\SYSTEM\CurrentControlSet\Control\Session Manager\Memory Management`
	if err := m.R.SetValue(keyMem, "FeatureSettingsOverride", sys.QWord(math.MaxUint64-3)); err != nil {
		t.Fatal(err)
	}
	if err := m.R.SetValue(keyMem, "FeatureSettingsOverrideMask", sys.DWord(3)); err != nil {
		t.Fatal(err)
	}

	f := collect.Collect(context.Background(), m.Platform, nil)
	if f.Residue.SpectreOverride {
		t.Fatal("QWORD acima de math.MaxInt64 não pode ser convertido em bitmask de SpectreOverride")
	}
}
