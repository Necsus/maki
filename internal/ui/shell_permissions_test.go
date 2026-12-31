package ui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
)

func TestShellConsentIsVisibleExactAndForOneCallOnly(t *testing.T) {
	for _, name := range []string{"bash", "powershell"} {
		t.Run(name, func(t *testing.T) {
			launches := 0
			tool := agent.NewShellTool(name, uiFakeShell{run: func(_ context.Context, req agent.ShellRequest) (agent.ShellResult, error) {
				launches++
				if req.Command != "echo maki\necho \x1b[31m" {
					t.Errorf("commande modifiée : %q", req.Command)
				}
				return agent.ShellResult{Output: "FIRST_RESULT"}, nil
			}}, "")
			selection, err := agent.SelectTools([]agent.Tool{tool}, nil)
			if err != nil {
				t.Fatal(err)
			}
			const args = `{"command":"echo maki\necho \u001b[31m"}`
			tr := &localTransport{streams: []string{numberedToolCall(1, name, args), numberedToolCall(2, name, args)}}
			m := newTUI(t.Context(), agent.NewFromCatalog(simulatedResponsesProvider{tr}, "test"), SessionInfo{Provider: "ollama", Model: "test", Tools: selection}, false)
			submitModelTest(m, "Même commande deux fois")
			awaitToolConsent(t, m, name)
			view := strings.Join(strings.Fields(m.View()), " ")
			for _, want := range []string{"Tool: " + name, `Command "echo maki\necho \x1b[31m"`, "Timeout 120s", `Launch dir "/test/project"`,
				"Reason Requires a local shell process.", `Recipient Ollama / "test"`, "Your privileges", "network", "outside project", "Output goes to the model.", "One call only."} {
				if !strings.Contains(view, want) {
					t.Fatalf("%q absent du panneau : %s", want, view)
				}
			}
			if !strings.Contains(m.View(), "❯ Allow once") {
				t.Fatal("Allow once non sélectionné par défaut")
			}
			m.Update(tea.KeyMsg{Type: tea.KeyCtrlY, Paste: true})
			key(m, tea.KeyCtrlG)
			key(m, tea.KeyDown)
			m.resize(40, 6)
			key(m, tea.KeyCtrlY)
			key(m, tea.KeyEnter)
			m.resize(80, 24)
			key(m, tea.KeyEnter)
			if m.toolConsent == nil || launches != 0 || len(tr.requests) != 1 {
				t.Fatal("accord implicite ou invisible")
			}
			key(m, tea.KeyDown)
			key(m, tea.KeyEnter)
			awaitToolConsent(t, m, name)
			key(m, tea.KeyEsc)
			finishToolTurnWithoutPrompt(t, m)
			if launches != 1 || len(tr.requests) != 2 || !strings.Contains(transcript(m), "Approval denied: command not run.") {
				t.Fatalf("%d lancements, %d requêtes : %s", launches, len(tr.requests), transcript(m))
			}
			submitModelTest(m, "/context")
			if strings.Count(m.inspection, "FIRST_RESULT") != 1 || strings.Count(m.inspection, "echo maki") != 1 {
				t.Fatalf("seul le premier appel doit rester dans le contexte : %s", m.inspection)
			}
		})
	}
}

func TestShellPermissionsNotice(t *testing.T) {
	m := newTUI(t.Context(), nil, SessionInfo{Model: "test"}, false)
	submitModelTest(m, "/permissions")
	for _, want := range []string{"one call only", "without starting a shell", `"pwd"`, `"Get-Location" (powershell only)`} {
		if !strings.Contains(m.inspection, want) {
			t.Fatalf("%q absent de /permissions : %s", want, m.inspection)
		}
	}
}
