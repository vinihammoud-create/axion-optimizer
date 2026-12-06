package collect_test

import (
	"context"
	"strings"
	"testing"

	"axion/internal/collect"
	"axion/internal/facts"
	"axion/internal/sys"
	"axion/internal/sys/mocksys"
)

type countingWMI struct {
	sys.WMI
	counts map[string]int
}

func (w countingWMI) Query(ns, wql string) ([]sys.WMIRow, error) {
	up := strings.ToUpper(wql)
	if i := strings.Index(up, " FROM "); i >= 0 {
		fields := strings.Fields(wql[i+6:])
		if len(fields) > 0 {
			w.counts[strings.ToLower(fields[0])]++
		}
	}
	return w.WMI.Query(ns, wql)
}

// TestCollectQueriesEachWMIClassOnce proves that Win32_Processor,
// Win32_ComputerSystem, and MSFT_MpComputerStatus are each queried only once
// per Collect call, while preserving fallback behavior when earlier steps are
// skipped or fail.
func TestCollectQueriesEachWMIClassOnce(t *testing.T) {
	m, err := mocksys.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cw := countingWMI{WMI: m.WMI, counts: map[string]int{}}
	m.WMI = cw

	f := collect.Collect(context.Background(), m.Platform, nil)
	for _, cls := range []string{"win32_processor", "win32_computersystem", "msft_mpcomputerstatus"} {
		if got := cw.counts[cls]; got != 1 {
			t.Errorf("classe WMI %s consultada %d vez(es) numa única coleta; esperava 1", cls, got)
		}
	}
	if !f.Security.VirtualizationFW || f.Security.DefenderRealtime != "on" || !f.Health.Defender.Read || !f.Management.DomainRead {
		t.Errorf("campos derivados perderam dados após unificação: virt=%v rt=%q defRead=%v domRead=%v",
			f.Security.VirtualizationFW, f.Security.DefenderRealtime, f.Health.Defender.Read, f.Management.DomainRead)
	}

	// Skipping earlier steps must still allow later steps to query WMI on demand.
	m2, err := mocksys.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f2 := collect.CollectWith(context.Background(), m2.Platform, nil, collect.Options{
		Skip: map[string]bool{
			"Processador":      true,
			"Placa-mãe e BIOS": true,
		},
	})
	if !f2.Security.VirtualizationFW {
		t.Error("Security.VirtualizationFW deveria continuar true quando Processador é pulado")
	}
	if !f2.Management.DomainRead {
		t.Error("Management.DomainRead deveria continuar true quando Placa-mãe e BIOS é pulado")
	}

	m2b, err := mocksys.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f2b := collect.CollectWith(context.Background(), m2b.Platform, nil, collect.Options{
		Skip: map[string]bool{facts.StepSecurity: true},
	})
	if !f2b.Health.Defender.Read {
		t.Error("Health.Defender.Read deveria continuar true quando StepSecurity é pulado")
	}

	// Failure on Win32_ComputerSystem must keep DomainRead=false.
	m3, err := mocksys.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m3.FailManagementRead()
	f3 := collect.Collect(context.Background(), m3.Platform, nil)
	if f3.Management.DomainRead {
		t.Error("Management.DomainRead deveria permanecer false quando Win32_ComputerSystem falha")
	}
}
