package catalog_test

import (
	"strings"
	"testing"

	"axion/internal/catalog"
	"axion/internal/facts"
	"axion/internal/tweaks"
)

func TestLowRAMCatalogAdaptations(t *testing.T) {
	const gib = uint64(1 << 30)
	fLow := &facts.Facts{
		OS:    facts.OSInfo{Caption: "Windows 10 Pro", Edition: "Professional", Build: 19045},
		Power: facts.PowerInfo{IsLaptop: true},
		RAM:   facts.RAMInfo{TotalBytes: 6 * gib},
		GPUs:  []facts.GPUInfo{{Name: "Intel HD Graphics 3000", Vendor: "Intel", Integrated: true}},
	}
	fHigh := &facts.Facts{
		OS:   facts.OSInfo{Caption: "Windows 11 Pro", Edition: "Professional", Build: 26100},
		RAM:  facts.RAMInfo{TotalBytes: 32 * gib},
		GPUs: []facts.GPUInfo{{Name: "NVIDIA GeForce RTX 4070", Vendor: "NVIDIA", VRAMMiB: 12288}},
	}

	cat, err := tweaks.NewCatalog(catalog.All())
	if err != nil {
		t.Fatal(err)
	}

	w := cat.Get("privacy.widgets")
	if w == nil {
		t.Fatal("privacy.widgets não encontrado")
	}
	recLow := w.Recommend(fLow)
	if recLow.Level != tweaks.RecYes || !strings.Contains(strings.ToLower(recLow.Reason), "ram") {
		t.Errorf("privacy.widgets em 6 GB deveria mencionar pouca RAM: %+v", recLow)
	}

	tr := cat.Get("ui.transparency.off")
	if tr == nil {
		t.Fatal("ui.transparency.off deveria existir no catálogo")
	}
	if tr.Risk != tweaks.RiskSafe || tr.Evidence != tweaks.EvLow {
		t.Errorf("ui.transparency.off precisa ser RiskSafe + EvLow (honesto), obtive risk=%v ev=%v", tr.Risk, tr.Evidence)
	}
	if len(tr.Sources) == 0 {
		t.Error("ui.transparency.off precisa ter fonte oficial lida")
	}
	rLow := tr.Recommend(fLow)
	rHigh := tr.Recommend(fHigh)
	if rLow.Level != tweaks.RecNeutral || rLow.Reason == rHigh.Reason {
		t.Errorf("ui.transparency.off deveria adaptar o motivo para iGPU/pouca RAM mantendo RecNeutral: low=%+v high=%+v", rLow, rHigh)
	}
}
