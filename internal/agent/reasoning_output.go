package agent

import "context"

// ReasoningObserver reçoit les fragments de réflexion du modèle, séparés du
// texte de réponse. Une erreur interrompt la lecture du flux comme pour le texte.
type ReasoningObserver func(fragment string) error

type reasoningObserverKey struct{}

// ObserveReasoning transmet les fragments de réflexion à un affichage distinct.
// Sans observateur, la réflexion est ignorée et n’est jamais réinjectée.
func ObserveReasoning(ctx context.Context, observe ReasoningObserver) context.Context {
	if observe == nil {
		return ctx
	}
	return context.WithValue(ctx, reasoningObserverKey{}, observe)
}

// WriteReasoning remet un fragment de réflexion à l’observateur du contexte.
func WriteReasoning(ctx context.Context, fragment string) error {
	if ctx == nil || fragment == "" {
		return nil
	}
	if observe, _ := ctx.Value(reasoningObserverKey{}).(ReasoningObserver); observe != nil {
		return observe(fragment)
	}
	return nil
}
