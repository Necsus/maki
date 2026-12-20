package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/necsus/maki/internal/agent"
)

func toolNotice(requests *agent.ToolRequests) string {
	var b strings.Builder
	b.WriteString("Outil non exécuté.")
	if len(requests.Calls) > 1 || requests.Overflow {
		b.WriteString(" Appels multiples.")
	}
	if requests.Overflow {
		b.WriteString(" Les demandes suivantes ne sont pas affichées.")
	}
	if requests.Cause != nil {
		b.WriteString(" Flux non confirmé.")
	}
	// Citer chaque valeur sur une seule ligne, y compris les contrôles Unicode.
	for _, call := range requests.Calls {
		fmt.Fprintf(&b, "\nNom : %s\nArguments : %s", strconv.QuoteToASCII(call.Name), strconv.QuoteToASCII(call.Arguments))
		if problem := call.Problem(); problem != "" {
			fmt.Fprintf(&b, "\nMotif : %s.", problem)
		}
	}
	return b.String()
}
