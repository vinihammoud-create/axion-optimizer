package profile

import (
	"testing"

	"axion/internal/facts"
	"axion/internal/sys"
)

func TestSuggestByHardware(t *testing.T) {
	const gib = uint64(1 << 30)

	cases := []struct {
		name      string
		facts     *facts.Facts
		hints     Hints
		wantProf  string
		wantClass string
		wantConf  string
	}{
		{
			name: "desktop gamer X3D RTX 240Hz",
			facts: &facts.Facts{
				CPU:      facts.CPUInfo{Name: "AMD Ryzen 7 9800X3D", Vendor: "AMD", Cores: 8, Threads: 16, IsX3D: true},
				GPUs:     []facts.GPUInfo{{Name: "NVIDIA GeForce RTX 4070", Vendor: "NVIDIA", VRAMMiB: 12288}},
				RAM:      facts.RAMInfo{TotalBytes: 32 * gib},
				Displays: []sys.DisplayMode{{Monitor: "BenQ", CurrentHz: 240, MaxHzAtRes: 240, Primary: true}},
				Gaming:   facts.GamingInfo{AntiCheats: []string{"FACEIT"}},
			},
			hints:     Hints{GamesCount: 2},
			wantProf:  Competitive,
			wantClass: "Desktop gamer",
			wantConf:  "alta",
		},
		{
			name: "notebook gamer com RTX e 144Hz",
			facts: &facts.Facts{
				Power:    facts.PowerInfo{IsLaptop: true},
				CPU:      facts.CPUInfo{Name: "Intel Core i7-13700H", Vendor: "Intel", Cores: 14, Threads: 20},
				GPUs:     []facts.GPUInfo{{Name: "NVIDIA GeForce RTX 4060 Laptop GPU", Vendor: "NVIDIA", VRAMMiB: 8192}},
				RAM:      facts.RAMInfo{TotalBytes: 16 * gib},
				Displays: []sys.DisplayMode{{Monitor: "Interno", CurrentHz: 144, MaxHzAtRes: 144, Internal: true}},
			},
			wantProf:  Competitive,
			wantClass: "Notebook gamer",
			wantConf:  "alta",
		},
		{
			name: "desktop gamer com OBS",
			facts: &facts.Facts{
				CPU:  facts.CPUInfo{Name: "AMD Ryzen 7 7800X3D", Vendor: "AMD", Cores: 8, Threads: 16, IsX3D: true},
				GPUs: []facts.GPUInfo{{Name: "NVIDIA GeForce RTX 4070", Vendor: "NVIDIA", VRAMMiB: 12288}},
				RAM:  facts.RAMInfo{TotalBytes: 32 * gib},
			},
			hints:     Hints{GamesCount: 1, HasOBS: true},
			wantProf:  Live,
			wantClass: "Desktop gamer com OBS",
			wantConf:  "alta",
		},
		{
			name: "notebook modesto iGPU 6GB",
			facts: &facts.Facts{
				Power:    facts.PowerInfo{IsLaptop: true},
				CPU:      facts.CPUInfo{Name: "Intel Core i3-2330M", Vendor: "Intel", Cores: 2, Threads: 4},
				GPUs:     []facts.GPUInfo{{Name: "Intel(R) HD Graphics 3000", Vendor: "Intel", Integrated: true, VRAMMiB: 1024}},
				RAM:      facts.RAMInfo{TotalBytes: 6 * gib},
				Displays: []sys.DisplayMode{{Monitor: "Monitor interno", CurrentHz: 60, MaxHzAtRes: 60, Internal: true}},
			},
			wantProf:  Work,
			wantClass: "Notebook de uso geral",
			wantConf:  "alta",
		},
		{
			name: "notebook corporativo gerenciado",
			facts: &facts.Facts{
				Power:      facts.PowerInfo{IsLaptop: true},
				CPU:        facts.CPUInfo{Name: "Intel Core i5-1335U", Vendor: "Intel", Cores: 10, Threads: 12},
				GPUs:       []facts.GPUInfo{{Name: "Intel Iris Xe Graphics", Vendor: "Intel", Integrated: true}},
				RAM:        facts.RAMInfo{TotalBytes: 16 * gib},
				Management: facts.ManagementInfo{DomainRead: true, Domain: true},
			},
			wantProf:  Work,
			wantClass: "Notebook corporativo",
			wantConf:  "alta",
		},
		{
			name: "PC de programacao com WSL2/VMP",
			facts: &facts.Facts{
				CPU:      facts.CPUInfo{Name: "AMD Ryzen 7 7700", Vendor: "AMD", Cores: 8, Threads: 16},
				GPUs:     []facts.GPUInfo{{Name: "AMD Radeon(TM) Graphics", Vendor: "AMD", Integrated: true}},
				RAM:      facts.RAMInfo{TotalBytes: 32 * gib},
				Security: facts.SecurityInfo{VMPEnabled: true, HypervisorFeatures: []string{"Virtual Machine Platform"}},
			},
			wantProf:  Dev,
			wantClass: "PC de programação",
			wantConf:  "alta",
		},
		{
			name: "estacao de criacao 64GB GPU dedicada 60Hz sem jogos",
			facts: &facts.Facts{
				CPU:      facts.CPUInfo{Name: "AMD Ryzen 9 7950X", Vendor: "AMD", Cores: 16, Threads: 32},
				GPUs:     []facts.GPUInfo{{Name: "NVIDIA GeForce RTX 4080", Vendor: "NVIDIA", VRAMMiB: 16384}},
				RAM:      facts.RAMInfo{TotalBytes: 64 * gib},
				Displays: []sys.DisplayMode{{Monitor: "Dell 4K", CurrentHz: 60, MaxHzAtRes: 60}},
			},
			wantProf:  Creation,
			wantClass: "Estação de trabalho",
			wantConf:  "media",
		},
		{
			name: "GPU dedicada com BasicDriver nao vira PC de uso geral",
			facts: &facts.Facts{
				CPU:  facts.CPUInfo{Name: "AMD Ryzen 5 5600", Vendor: "AMD", Cores: 6, Threads: 12},
				GPUs: []facts.GPUInfo{{Name: "NVIDIA GeForce RTX 3060", Vendor: "NVIDIA", BasicDriver: true}},
				RAM:  facts.RAMInfo{TotalBytes: 8 * gib},
			},
			wantProf:  Competitive,
			wantClass: "Desktop com GPU dedicada",
			wantConf:  "media",
		},
		{
			name: "iGPU com jogos detectados nao afirma GPU dedicada",
			facts: &facts.Facts{
				Power: facts.PowerInfo{IsLaptop: true},
				CPU:   facts.CPUInfo{Name: "AMD Ryzen 7 7840U", Vendor: "AMD", Cores: 8, Threads: 16},
				GPUs:  []facts.GPUInfo{{Name: "AMD Radeon 780M Graphics", Vendor: "AMD", Integrated: true}},
				RAM:   facts.RAMInfo{TotalBytes: 16 * gib},
			},
			hints:     Hints{GamesCount: 1},
			wantProf:  Competitive,
			wantClass: "Notebook com jogos (GPU integrada)",
			wantConf:  "media",
		},
		{
			name:      "hardware nao lido nao chuta perfil",
			facts:     &facts.Facts{},
			wantProf:  "",
			wantClass: "",
			wantConf:  "baixa",
		},
		{
			name:      "facts nil nao chuta perfil",
			facts:     nil,
			wantProf:  "",
			wantClass: "",
			wantConf:  "baixa",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Suggest(tc.facts, tc.hints)
			if got.Profile != tc.wantProf {
				t.Errorf("Profile = %q, want %q (full: %+v)", got.Profile, tc.wantProf, got)
			}
			if got.MachineClass != tc.wantClass {
				t.Errorf("MachineClass = %q, want %q", got.MachineClass, tc.wantClass)
			}
			if got.Confidence != tc.wantConf {
				t.Errorf("Confidence = %q, want %q", got.Confidence, tc.wantConf)
			}
			if tc.wantProf != "" {
				if got.Title == "" {
					t.Error("Title não deveria estar vazio quando há sugestão")
				}
				if got.Summary == "" {
					t.Error("Summary não deveria estar vazio quando há sugestão")
				}
				if len(got.Reasons) == 0 {
					t.Error("Reasons deveria listar os fatos lidos")
				}
			}
		})
	}
}
