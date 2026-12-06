package diag

import (
	"fmt"
	"strings"
	"time"

	"axion/internal/facts"
	"axion/internal/tweaks"
)

var (
	srcWSLConfig = tweaks.Source{
		Title: "Microsoft Learn — Configurações avançadas no WSL (.wslconfig: limite de memória e autoMemoryReclaim)",
		URL:   "https://learn.microsoft.com/en-us/windows/wsl/wsl-config",
	}
	srcDevDrive = tweaks.Source{
		Title: "Microsoft Learn — Configurar um Dev Drive no Windows 11 (ReFS e modo de desempenho para builds)",
		URL:   "https://learn.microsoft.com/en-us/windows/dev-drive",
	}
	srcDevDriveDefender = tweaks.Source{
		Title: "Microsoft Learn — Proteger o Dev Drive usando o modo de desempenho do Microsoft Defender",
		URL:   "https://learn.microsoft.com/en-us/defender-endpoint/microsoft-defender-endpoint-antivirus-performance-mode",
	}
)

func init() {
	certRules["dev.wsl.lowram"] = CertPossible
	certRules["dev.devdrive"] = CertPossible
	certRules["gpu.igpu.sharedram"] = CertPossible
	certRules["gpu.igpu.driver.old"] = CertPossible
	rules = append(rules, devAndIGPURules)
}

func devAndIGPURules(f *facts.Facts, _ map[string]tweaks.State, add func(Finding)) {
	if f == nil {
		return
	}

	// 1. Programming profile: WSL2 / Hyper-V active with <= 8 GB RAM.
	hasHypervisor := f.Security.VMPEnabled || len(f.Security.HypervisorFeatures) > 0
	if hasHypervisor && f.RAM.TotalBytes > 0 && f.RAM.TotalBytes <= 8<<30 {
		add(Finding{
			ID:          "dev.wsl.lowram",
			Area:        AreaDesempenho,
			Severity:    SevWarning,
			Title:       "Virtualização/WSL ativa em PC com " + gib(f.RAM.TotalBytes) + " de RAM",
			Evidence:    gib(f.RAM.TotalBytes) + " instalados com recursos de virtualização ativados.",
			Explanation: "WSL 2, Docker Desktop e Hyper-V reservam memória separada do Windows. Com 8 GB ou menos, limite a memória do WSL 2 no arquivo %USERPROFILE%\\.wslconfig (ex.: memory e autoMemoryReclaim=gradual) e desative programas desnecessários na inicialização.",
			Actions:     []Action{{Kind: "page", Label: "Ver programas na inicialização", Page: "inicializacao"}},
			Sources:     []tweaks.Source{srcWSLConfig, srcVSReq},
		})
	}

	// 2. Programming profile: Dev Drive (ReFS) awareness on Windows 11 23H2+.
	var refsVol string
	for _, v := range f.Volumes {
		if strings.EqualFold(strings.TrimSpace(v.FS), "ReFS") {
			refsVol = v.Letter
			break
		}
	}
	switch {
	case refsVol != "":
		add(Finding{
			ID:       "dev.devdrive",
			Area:     AreaArmaz,
			Severity: SevGood,
			Title:    "Volume ReFS / Dev Drive detectado (" + refsVol + ")",
			Evidence: "Sistema de arquivos ReFS presente em " + refsVol + ".",
			Sources:  []tweaks.Source{srcDevDrive},
		})
	case len(f.Volumes) > 0 && f.OS.IsWin11 && f.OS.Build >= 22631 && f.HasSSD() && f.RAM.TotalBytes >= 8<<30:
		add(Finding{
			ID:          "dev.devdrive",
			Area:        AreaArmaz,
			Severity:    SevInfo,
			Title:       "Windows 11 suporta Dev Drive (ReFS) para acelerar builds",
			Evidence:    fmt.Sprintf("Windows 11 (build %d) em SSD com %s de RAM; nenhum volume ReFS encontrado.", f.OS.Build, gib(f.RAM.TotalBytes)),
			Explanation: "Para repositórios, pacotes (npm, Go, NuGet, cargo) e compilação, a Microsoft oferece o Dev Drive em ReFS com modo de desempenho assíncrono do Microsoft Defender (exige ao menos 50 GB livres; o Axion não cria partições sozinho — configure em Configurações > Sistema > Armazenamento > Discos e volumes).",
			Sources:     []tweaks.Source{srcDevDrive, srcDevDriveDefender},
		})
	}

	// 3. Integrated GPU parity (Intel & AMD): shared RAM and active-platform old driver.
	primary := f.PrimaryGPU()
	if primary == nil || !primary.Integrated || primary.Virtual() || primary.BasicDriver {
		return
	}

	if f.RAM.TotalBytes > 0 && f.RAM.TotalBytes <= 8<<30 {
		expl := "Como este PC usa apenas vídeo integrado (" + primary.Name + "), a placa de vídeo compartilha a memória RAM principal com o Windows e o navegador. Manter poucos programas na inicialização e fechar abas ociosas dá mais folga ao sistema."
		if !f.IsLaptop() && len(f.RAM.Modules) == 1 {
			expl += " Em canal único (1 pente), adicionar um segundo pente em dual channel melhora a largura de banda da GPU integrada."
		}
		add(Finding{
			ID:          "gpu.igpu.sharedram",
			Area:        AreaDesempenho,
			Severity:    SevInfo,
			Title:       "GPU integrada compartilha a memória RAM (" + gib(f.RAM.TotalBytes) + ")",
			Evidence:    primary.Name + " · " + gib(f.RAM.TotalBytes) + " de RAM total.",
			Explanation: expl,
			Actions:     []Action{{Kind: "page", Label: "Ver programas na inicialização", Page: "inicializacao"}},
		})
	}

	if !primary.DriverDate.IsZero() && modernIGPUPlatform(f, primary) {
		age := time.Since(primary.DriverDate)
		if age > 540*24*time.Hour {
			ver := primary.DriverVersion
			if primary.VendorVersion != "" {
				ver = primary.VendorVersion
			}
			add(Finding{
				ID:          "gpu.igpu.driver.old",
				Area:        AreaDesempenho,
				Severity:    SevInfo,
				Title:       fmt.Sprintf("Driver da GPU integrada com %d meses", int(age.Hours()/24/30)),
				Evidence:    fmt.Sprintf("%s — driver %s de %s.", primary.Name, ver, primary.DriverDate.Format("02/01/2006")),
				Explanation: "Atualizar o driver de vídeo integrado da " + primary.Vendor + " corrige bugs de decodificação de vídeo, navegador/WebView2 e compositor do Windows. Avisar após 18 meses em plataformas recentes é critério do Axion (não alertamos CPUs antigas sem novos drivers).",
				Actions:     []Action{{Kind: "page", Label: "Abrir Drivers", Page: "drivers"}},
			})
		}
	}
}

// modernIGPUPlatform limits integrated-GPU driver age reminders to platforms
// still actively receiving vendor driver updates (AMD Ryzen APUs and Intel 11th
// gen / Core Ultra and newer), avoiding false alarms on legacy hardware.
func modernIGPUPlatform(f *facts.Facts, g *facts.GPUInfo) bool {
	switch {
	case strings.EqualFold(g.Vendor, "AMD"):
		return strings.Contains(strings.ToLower(f.CPU.Name), "ryzen")
	case strings.EqualFold(g.Vendor, "Intel"):
		return f.CPU.IntelGen >= 11 || strings.Contains(strings.ToLower(f.CPU.Name), "core ultra") || strings.Contains(strings.ToLower(f.CPU.Name), "core(tm) ultra")
	default:
		return false
	}
}
