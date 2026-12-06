package catalog_test

import (
	"strings"
	"testing"

	"axion/internal/catalog"
	"axion/internal/facts"
)

// TestActiveHoursPolicyReasonNeverFormatsNegativeHour proves that when a group
// policy sets SetActiveHours=1 without readable start/end hours (-1), the
// inapplicability message never formats "das -1:00 às -1:00".
func TestActiveHoursPolicyReasonNeverFormatsNegativeHour(t *testing.T) {
	id := catalog.ActiveHoursID(8, 22)

	fMissing := &facts.Facts{OS: facts.OSInfo{
		ActiveHoursPolicy:      true,
		ActiveHoursPolicyStart: -1,
		ActiveHoursPolicyEnd:   -1,
	}}
	tw := catalog.ActiveHoursProvider(id, fMissing)
	if tw == nil {
		t.Fatal("ActiveHoursProvider retornou nil")
	}
	ok, reason := tw.Applicable(fMissing)
	if ok {
		t.Fatal("item não deveria ser aplicável com política de grupo ativa")
	}
	if strings.Contains(reason, "-1") {
		t.Errorf("motivo formatou hora negativa: %q", reason)
	}

	fValid := &facts.Facts{OS: facts.OSInfo{
		ActiveHoursPolicy:      true,
		ActiveHoursPolicyStart: 8,
		ActiveHoursPolicyEnd:   17,
	}}
	ok, reason = tw.Applicable(fValid)
	if ok || !strings.Contains(reason, "das 08:00 às 17:00") {
		t.Errorf("motivo com janela válida: ok=%v reason=%q", ok, reason)
	}
}
