package agent

import "slices"

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// L’historique ne contient ici que des paires question-réponse complètes.
func trimHistory(history []Message, maxExchanges int) []Message {
	if len(history)/2 <= maxExchanges {
		return history
	}
	return slices.Delete(history, 0, len(history)-2*maxExchanges)
}
