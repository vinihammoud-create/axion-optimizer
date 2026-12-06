package profile

import (
	"fmt"
	"strings"

	"axion/internal/facts"
)

// Hints carries extra context already discovered outside Facts (installed games,
// OBS logs) so profile suggestion stays pure and deterministic.
type Hints struct {
	GamesCount int
	HasOBS     bool
}

// Suggestion describes what Axion inferred from the detected hardware so the
// profile picker can highlight a sensible starting choice without ever forcing
// it. When hardware data was not read, Profile stays empty and Confidence is
// "baixa".
type Suggestion struct {
	Profile      string   `json:"profile"`
	Title        string   `json:"title,omitempty"`
	MachineClass string   `json:"machineClass,omitempty"`
	Confidence   string   `json:"confidence"` // alta | media | baixa
	Summary      string   `json:"summary,omitempty"`
	Reasons      []string `json:"reasons,omitempty"`
}

// Suggest classifies the detected PC/notebook and recommends a starting use
// profile based solely on facts actually read from the machine.
func Suggest(f *facts.Facts, hints Hints) Suggestion {
	if f == nil {
		return Suggestion{Confidence: "baixa"}
	}
	gpu := f.PrimaryGPU()
	if gpu == nil && f.RAM.TotalBytes == 0 && f.CPU.Cores == 0 && f.CPU.Threads == 0 {
		return Suggestion{Confidence: "baixa"}
	}

	laptop := f.IsLaptop()
	hasDiscreteGPU := gpu != nil && !gpu.Integrated && !gpu.Virtual()
	ramGB := float64(f.RAM.TotalBytes) / (1 << 30)
	maxHz := fastestHz(f)
	hasGameSignal := hints.GamesCount > 0 || len(f.Gaming.AntiCheats) > 0
	hasDevSignal := f.Security.VMPEnabled || len(f.Security.HypervisorFeatures) > 0
	managed := f.Management.Managed()

	reasons := buildReasons(f, laptop, gpu, hasDiscreteGPU, ramGB, maxHz, hasGameSignal, hasDevSignal, hints.HasOBS, managed)

	var profID, class, conf, summary string
	switch {
	case hints.HasOBS && (hasDiscreteGPU || hasGameSignal):
		profID = Live
		conf = "alta"
		if laptop {
			class = "Notebook gamer com OBS"
		} else {
			class = "Desktop gamer com OBS"
		}
		summary = "Detectamos o OBS junto com hardware para jogos. O perfil Jogo + live mantém as otimizações de jogo e deixa o HAGS sob sua decisão para evitar conflito com o NVENC."

	case hasDiscreteGPU && (hasGameSignal || maxHz >= 120 || (!laptop && ramGB >= 15.5 && f.CPU.IsX3D)):
		profID = Competitive
		conf = "alta"
		if laptop {
			class = "Notebook gamer"
		} else {
			class = "Desktop gamer"
		}
		summary = "Hardware com GPU dedicada voltado a jogos. O perfil Jogo competitivo inclui FPS, latência de entrada, rede e energia adequados à sua máquina."

	case managed && !hasDiscreteGPU && !hasGameSignal:
		profID = Work
		conf = "alta"
		if laptop {
			class = "Notebook corporativo"
		} else {
			class = "PC corporativo"
		}
		summary = "Computador gerenciado por empresa/escola sem perfil gamer dominante. O perfil Trabalho e escritório foca em estabilidade, disco, rede para chamadas e respeito às políticas."

	case hasDevSignal && !hasGameSignal:
		profID = Dev
		if ramGB >= 15.5 && f.CPU.Threads >= 8 {
			conf = "alta"
		} else {
			conf = "media"
		}
		if laptop {
			class = "Notebook de programação"
		} else {
			class = "PC de programação"
		}
		summary = "Recursos de virtualização/WSL detectados. O perfil Programação foca em memória, disco e estabilidade sem mexer no Hyper-V nem no WSL."

	case !hasDiscreteGPU && !hasGameSignal:
		profID = Work
		if (gpu != nil && gpu.Integrated) || (f.RAM.TotalBytes > 0 && ramGB <= 8.5) {
			conf = "alta"
		} else {
			conf = "media"
		}
		if laptop {
			class = "Notebook de uso geral"
		} else {
			class = "PC de uso geral"
		}
		summary = buildGeneralSummary(laptop, gpu != nil && gpu.Integrated, f.RAM.TotalBytes > 0, ramGB)

	case hasDiscreteGPU && !hasGameSignal && maxHz < 120 && ramGB >= 31.5 && f.CPU.Threads >= 12:
		profID = Creation
		conf = "media"
		if laptop {
			class = "Notebook de trabalho e criação"
		} else {
			class = "Estação de trabalho"
		}
		summary = "Muitos núcleos, bastante memória e GPU dedicada sem monitor gamer ou jogos detectados. O perfil Criação foca em memória, disco, encoder e energia na tomada."

	case !hasDiscreteGPU && hasGameSignal:
		profID = Competitive
		conf = "media"
		if laptop {
			class = "Notebook com jogos (GPU integrada)"
		} else {
			class = "PC com jogos (GPU integrada)"
		}
		summary = "Jogos ou anti-cheat detectados em hardware com GPU integrada. O perfil Jogo competitivo inclui ajustes de jogo e rede; se você usa o PC principalmente para trabalho, troque para Trabalho e escritório."

	default:
		profID = Competitive
		conf = "media"
		if laptop {
			class = "Notebook com GPU dedicada"
		} else {
			class = "Desktop com GPU dedicada"
		}
		summary = "GPU dedicada detectada. Se você joga neste PC, Jogo competitivo é o ponto de partida; se usa para editar vídeo ou programar, escolha Criação ou Programação."
	}

	return Suggestion{
		Profile:      profID,
		Title:        Get(profID).Title,
		MachineClass: class,
		Confidence:   conf,
		Summary:      summary,
		Reasons:      reasons,
	}
}

func fastestHz(f *facts.Facts) int {
	maxHz := 0
	for _, d := range f.Displays {
		hz := d.MaxHzAtRes
		if d.MaxHzAny > hz {
			hz = d.MaxHzAny
		}
		if d.CurrentHz > hz {
			hz = d.CurrentHz
		}
		if hz > maxHz {
			maxHz = hz
		}
	}
	return maxHz
}

func buildReasons(f *facts.Facts, laptop bool, gpu *facts.GPUInfo, discrete bool, ramGB float64, maxHz int, hasGame, hasDev, hasOBS, managed bool) []string {
	var out []string
	if laptop {
		out = append(out, "Notebook")
	} else if f.Board.FormFactor() == "desktop" || f.CPU.Cores > 0 || gpu != nil {
		out = append(out, "Desktop")
	}
	if gpu != nil && strings.TrimSpace(gpu.Name) != "" {
		if discrete {
			out = append(out, "GPU dedicada ("+gpu.Name+")")
		} else if gpu.Integrated {
			out = append(out, "GPU integrada ("+gpu.Name+")")
		}
	}
	if f.RAM.TotalBytes > 0 {
		out = append(out, fmt.Sprintf("%.0f GB de RAM", ramGB))
	}
	if maxHz > 0 {
		if laptop {
			out = append(out, fmt.Sprintf("Tela de %d Hz", maxHz))
		} else {
			out = append(out, fmt.Sprintf("Monitor de %d Hz", maxHz))
		}
	}
	if hasGame {
		out = append(out, "Jogos ou anti-cheat detectados")
	}
	if hasOBS {
		out = append(out, "OBS detectado")
	}
	if hasDev {
		out = append(out, "Virtualização/WSL ativa")
	}
	if managed {
		out = append(out, "PC gerenciado (domínio/MDM)")
	}
	return out
}

func buildGeneralSummary(laptop, integrated, hasRAM bool, ramGB float64) string {
	kind := "Este PC"
	if laptop {
		kind = "Este notebook"
	}
	var bits []string
	if integrated {
		bits = append(bits, "GPU integrada")
	}
	if hasRAM {
		bits = append(bits, fmt.Sprintf("%.0f GB de RAM", ramGB))
	}
	prefix := kind + " não mostra perfil gamer dedicado."
	if len(bits) > 0 {
		prefix = kind + " tem " + strings.Join(bits, " e ") + "."
	}
	return prefix + " O perfil Trabalho e escritório prioriza estabilidade, disco, inicialização e energia na tomada (se você programa nele, escolha Programação)."
}
