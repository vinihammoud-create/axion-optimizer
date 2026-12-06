// Package advisor synthesizes a per-machine adaptive optimization plan from
// the machine's actual facts, diagnostic findings, use profile and user goal.
package advisor

import (
	"time"

	"axion/internal/profile"
	"axion/internal/tweaks"
)

// Optimization goals selectable by the user.
const (
	GoalAuto        = "equilibrado"
	GoalPerformance = "desempenho"
	GoalEfficiency  = "autonomia"
	GoalStability   = "estabilidade"
)

// GoalInfo describes one user-selectable optimization goal.
type GoalInfo struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

// Goals in display order.
var Goals = []GoalInfo{
	{
		ID:          GoalAuto,
		Title:       "Equilibrado para este PC",
		Description: "Adapta as recomendações aos gargalos reais detectados, preservando autonomia e térmicas.",
	},
	{
		ID:          GoalPerformance,
		Title:       "Máxima resposta e fluidez",
		Description: "Prioriza ajustes de latência, tela, energia na tomada e alívio de carga no hardware atual.",
	},
	{
		ID:          GoalEfficiency,
		Title:       "Silêncio, temperatura e bateria",
		Description: "Evita itens que elevam consumo ou calor; foca em estabilidade, limpeza e folga em segundo plano.",
	},
	{
		ID:          GoalStability,
		Title:       "Estabilidade, limpeza e correções",
		Description: "Aplica apenas correções de resíduos, privacidade e segurança de sistema, sem ajustes agressivos.",
	},
}

// ValidGoal reports whether id names a supported optimization goal.
func ValidGoal(id string) bool {
	for _, g := range Goals {
		if g.ID == id {
			return true
		}
	}
	return false
}

// NormalizeGoal returns id when valid, otherwise GoalAuto.
func NormalizeGoal(id string) string {
	if ValidGoal(id) {
		return id
	}
	return GoalAuto
}

// GetGoal returns the GoalInfo matching id, defaulting to GoalAuto.
func GetGoal(id string) GoalInfo {
	n := NormalizeGoal(id)
	for _, g := range Goals {
		if g.ID == n {
			return g
		}
	}
	return Goals[0]
}

// Context carries user intent and cross-feature signals into Synthesize.
type Context struct {
	ProfileID      string
	Goal           string
	Games          []string
	HasOBS         bool
	StartupSuggest int
}

// MachineProfile summarizes the detected hardware anatomy of this machine.
type MachineProfile struct {
	FormFactor    string `json:"formFactor"`           // desktop | notebook | nao_lido
	CPUTier       string `json:"cpuTier"`              // alto | medio | modesto | nao_lido
	CPUSpecial    string `json:"cpuSpecial,omitempty"` // X3D 2 CCDs, Intel híbrida...
	GPUTopology   string `json:"gpuTopology"`          // dedicada | hibrida_optimus | integrada | sem_driver | nao_lida
	DriverBasic   bool   `json:"driverBasic,omitempty"`
	RAMTier       string `json:"ramTier"`       // folgada | adequada | apertada | critica | nao_lida
	LiveRAMUsePct int    `json:"liveRamUsePct"` // 0 when MemoryLists unread
	StorageTier   string `json:"storageTier"`   // nvme | sata_ssd | hdd | nao_lido
	LowFreeSpace  bool   `json:"lowFreeSpace"`  // true when system volume < 25 GiB or < 15%
	NetworkMode   string `json:"networkMode"`   // cabo_gbe | cabo_100m | wifi | nao_lida
	ThermalState  string `json:"thermalState"`  // normal | quente | nao_lido
}

// Bottleneck describes one concrete bottleneck identified on this machine.
type Bottleneck struct {
	Axis     string `json:"axis"`
	Title    string `json:"title"`
	Severity string `json:"severity"` // critico | atencao | info
	Evidence string `json:"evidence"`
	Impact   string `json:"impact"`
}

// Guardrail describes a hardware, policy, thermal or goal protection active on
// this machine.
type Guardrail struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Reason string `json:"reason"`
	Rule   string `json:"rule"`
}

// PlanItem is one tweak scored and personalized for this PC. Its core fields
// match app.PlanItem so the existing confirmation modal (openPlan) can apply
// it directly through /api/apply with full rollback support.
type PlanItem struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	Summary       string `json:"summary"`
	Category      string `json:"category"`
	CategoryTitle string `json:"categoryTitle"`
	Rec           string `json:"rec"`
	Reason        string `json:"reason"`
	Evidence      string `json:"evidence"`
	Risk          string `json:"risk"`
	Reboot        string `json:"reboot"`
	Optional      bool   `json:"optional"`
	Checked       bool   `json:"checked"`
	Score         int    `json:"score"`
	Priority      string `json:"priority"`
	Axis          string `json:"axis"`
	WhyThisPC     string `json:"whyThisPc"`
}

// ProtectedItem lists a tweak that was intentionally held back from
// auto-recommendation for safety, hardware compatibility or the chosen goal.
type ProtectedItem struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Reason string `json:"reason"`
	Status string `json:"status"` // bloqueado | protegido | nao_recomendado
}

// GuidedAction points the user to a non-registry workflow (Drivers, Startup,
// BIOS, Cleanup, Network, Dev Drive) justified by real readings on this PC.
type GuidedAction struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Summary  string `json:"summary"`
	Page     string `json:"page"`
	Category string `json:"category,omitempty"`
	Label    string `json:"label"`
}

// VerifyStep describes how to prove the improvement after applying the plan.
type VerifyStep struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Page   string `json:"page"`
}

// Report is the complete adaptive recommendation output for one machine.
type Report struct {
	GeneratedAt  time.Time       `json:"generatedAt"`
	Profile      profile.Info    `json:"profile"`
	Goal         GoalInfo        `json:"goal"`
	Goals        []GoalInfo      `json:"goals"`
	Machine      MachineProfile  `json:"machine"`
	Summary      string          `json:"summary"`
	Bottlenecks  []Bottleneck    `json:"bottlenecks"`
	Guardrails   []Guardrail     `json:"guardrails"`
	Recommended  []PlanItem      `json:"recommended"`
	Optional     []PlanItem      `json:"optional"`
	Protected    []ProtectedItem `json:"protected"`
	Guided       []GuidedAction  `json:"guided"`
	Verify       []VerifyStep    `json:"verify"`
	RebootNeeded bool            `json:"rebootNeeded"`
}

func categoryTitle(id string) string {
	for _, c := range tweaks.Categories {
		if c.ID == id {
			return c.Title
		}
	}
	switch id {
	case "jogos":
		return "Perfis de jogo"
	case "inicializacao":
		return "Inicialização"
	}
	return id
}
