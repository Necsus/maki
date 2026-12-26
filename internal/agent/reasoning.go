package agent

import "slices"

// ReasoningEffort identifie un niveau de raisonnement demandé au protocole.
// La chaîne vide laisse la requête inchangée (réglage par défaut).
type ReasoningEffort string

const (
	ReasoningDefault ReasoningEffort = ""
	ReasoningOff     ReasoningEffort = "off"
	ReasoningNone    ReasoningEffort = "none"
	ReasoningMinimal ReasoningEffort = "minimal"
	ReasoningLow     ReasoningEffort = "low"
	ReasoningMedium  ReasoningEffort = "medium"
	ReasoningHigh    ReasoningEffort = "high"
	ReasoningXHigh   ReasoningEffort = "xhigh"
	ReasoningMax     ReasoningEffort = "max"
	ReasoningOn      ReasoningEffort = "on"
)

var reasoningOrder = []ReasoningEffort{
	ReasoningOff,
	ReasoningNone,
	ReasoningMinimal,
	ReasoningLow,
	ReasoningMedium,
	ReasoningHigh,
	ReasoningXHigh,
	ReasoningMax,
	ReasoningOn,
}

func ParseReasoningEffort(raw string) (ReasoningEffort, bool) {
	level := ReasoningEffort(raw)
	if slices.Contains(reasoningOrder, level) {
		return level, true
	}
	return ReasoningDefault, false
}

// IsEffortLevel distingue les niveaux d’effort nommés des bascules booléennes off/on.
func (e ReasoningEffort) IsEffortLevel() bool {
	switch e {
	case ReasoningNone, ReasoningMinimal, ReasoningLow, ReasoningMedium, ReasoningHigh, ReasoningXHigh, ReasoningMax:
		return true
	default:
		return false
	}
}

// NormalizeReasoningEfforts conserve uniquement les niveaux connus, sans doublon,
// dans l’ordre d’effort croissant.
func NormalizeReasoningEfforts(levels []ReasoningEffort) []ReasoningEffort {
	if len(levels) == 0 {
		return nil
	}
	out := make([]ReasoningEffort, 0, len(levels))
	for _, candidate := range reasoningOrder {
		if slices.Contains(levels, candidate) {
			out = append(out, candidate)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ReasoningCatalog est implémentée par les fournisseurs dont le catalogue
// connaît déjà les niveaux de raisonnement avant CheckModel.
type ReasoningCatalog interface {
	KnownReasoningEfforts(model string) ([]ReasoningEffort, bool)
}

// ModelPickerChecker est implémentée par les fournisseurs dont la liste des
// modèles ne contient pas les capacités par modèle et qui nécessitent
// CheckModel à la sélection pour charger les niveaux.
type ModelPickerChecker interface {
	CheckModelOnPick() bool
}
