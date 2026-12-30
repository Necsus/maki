//go:build (darwin && !ios) || (linux && !android)

package ui

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
)

func TestSequentialNativeTools(t *testing.T) {
	const line = "coquelicot fictif"
	calls := []struct{ name, args, result string }{
		{"find", `{"path":".","pattern":"*.txt"}`, `"a.txt"`},
		{"read", `{"path":"a.txt"}`, line},
		{"ls", `{"path":"."}`, "file\t\"a.txt\""},
		{"grep", `{"path":".","pattern":"coquelicot"}`, `"a.txt":1: "coquelicot fictif"`},
		{"find", `{"path":".","pattern":"a.*"}`, `"a.txt"`},
		{"read", `{"path":"a.txt","line_count":1}`, line},
	}
	for _, n := range []int{0, 2, len(calls)} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			var streams []string
			for i, call := range calls[:n] {
				streams = append(streams, numberedToolCall(i+1, call.name, call.args))
			}
			m, tr := newNativeToolLoop(t, append(streams, answeredRead)...)
			writeToolFixture(t, "a.txt", line+"\n")
			before := m.conversation
			submitModelTest(m, "Explore les fichiers.")
			t.Cleanup(m.turn.cancel)
			for _, call := range calls[:n] {
				msg := nextTranscriptFragment(m)
				if msg.tool == nil || msg.tool.Name != call.name || msg.tool.Err != nil || m.conversation != before {
					t.Fatalf("statut avant réponse finale : %+v, contexte %+v", msg, m.conversation)
				}
				m.Update(msg)
			}
			finishToolTurnWithoutPrompt(t, m)
			if len(tr.requests) != n+1 || !slices.Equal(tr.lookups, []int{n + 1}) || m.cost.last.inferences != n+1 {
				t.Fatalf("inférences : %d, fenêtres : %v, coût : %s", len(tr.requests), tr.lookups, m.cost.detail())
			}
			var statsParts []string
			var pairs []string
			for i, call := range calls[:n] {
				previous, next := tr.requests[i], tr.requests[i+1]
				prefix := len(previous.Input)
				if prefix != 2*i+1 || len(next.Input) != prefix+2 || !reflect.DeepEqual(previous.Input, next.Input[:prefix]) ||
					next.Model != previous.Model || next.Instructions != previous.Instructions || !reflect.DeepEqual(next.Tools, previous.Tools) {
					t.Fatalf("préfixe de la requête %d : %+v", i+2, next)
				}
				asked, output := next.Input[prefix], next.Input[prefix+1]
				id := fmt.Sprintf("call_%d", i+1)
				if asked.Type != "function_call" || asked.Name != call.name || asked.Arguments != call.args || asked.CallID != id ||
					output.Type != "function_call_output" || output.CallID != id || output.Output == nil || !strings.Contains(*output.Output, call.result) {
					t.Fatalf("paire %d : %+v, %+v", i+1, asked, output)
				}
				statsParts = append(statsParts,
					fmt.Sprintf("Inference %d · confirmed", i+1),
					fmt.Sprintf("  Input: %d   Output: 3", 10*(i+1)),
				)
				pairs = append(pairs, fmt.Sprintf("Call %q (%q)", asked.Name, id), fmt.Sprintf("Result (%q)", id), call.result)
			}
			statsParts = append(statsParts,
				fmt.Sprintf("Inference %d · confirmed", n+1),
				"  Input: 20   Output: 2",
				"Current occupancy: 22 tokens",
			)
			checkReadInspection(t, m, append(pairs, "assistant:\nLa réponse finale.")...)
			if strings.Contains(m.inspection, "Input:") || strings.Contains(m.inspection, "Estimated context") {
				t.Fatalf("mesures dans /context : %s", m.inspection)
			}
			submitModelTest(m, "/stats")
			for _, want := range statsParts {
				if !strings.Contains(m.inspection, want) {
					t.Fatalf("%q absent de /stats : %s", want, m.inspection)
				}
			}
			key(m, tea.KeyEsc)
			if n == len(calls) {
				checkSequentialHistoryAfterSwitch(t, m)
			}
		})
	}
}

func checkSequentialHistoryAfterSwitch(t *testing.T, m *tui) {
	t.Helper()
	if err := os.Rename("a.txt", "renomme.txt"); err != nil {
		t.Fatal(err)
	}
	remote := &modelBackend{models: []string{"remote"}}
	m.actions.WithoutLogin = func(context.Context, string, string) (Catalog, error) { return remote.catalog(), nil }
	submitModelTest(m, "/provider")
	selectCopilot(t, m)
	finishSelection(t, m, key(m, tea.KeyEnter))
	pickModel(t, m)
	before := slices.Clone(m.conversation.Messages)
	finishModelTurn(t, m, "Suite ?")
	var want []agent.Message
	for _, original := range before {
		if original.Batch == nil {
			want = append(want, original)
			continue
		}
		for _, e := range original.Batch.Exchanges {
			want = append(want,
				agent.Message{Role: "assistant", Content: "Previous tool call: " + e.Call.Name + " " + e.Call.Arguments},
				agent.Message{Role: "assistant", Content: "Data returned by the tool in a previous turn:\n" + e.Output})
		}
	}
	if len(remote.requests) != 1 || !remote.requests[0].readData {
		t.Fatalf("préfixe absent après changement de fournisseur : %+v", remote.requests)
	}
	assertModelRequest(t, remote.requests[0], "remote", append(want, agent.Message{Role: "user", Content: "Suite ?"}))
}

func TestNativeToolBatchInContext(t *testing.T) {
	stream := toolBatchStream(
		agent.ToolCall{CallID: "c1", Name: "read", Arguments: `{"path":"a.txt"}`},
		agent.ToolCall{CallID: "c2", Name: "read", Arguments: `{"path":"b.txt"}`},
	)
	m, tr := newNativeToolLoop(t, stream, answeredRead)
	writeToolFixture(t, "a.txt", "témoin A\n")
	writeToolFixture(t, "b.txt", "témoin B\n")
	submitModelTest(m, "Lis ensemble les deux témoins.")
	finishToolTurnWithoutPrompt(t, m)
	if len(tr.requests) != 2 || m.cost.last.inferences != 2 || m.conversation.LastToolResultCount() != 2 {
		t.Fatalf("lot, requêtes ou coût : %+v / %s", tr.requests, m.cost.detail())
	}
	checkReadInspection(t, m, "Batch of 2 calls (one inference)", `Call "read" ("c1")`, `Result ("c1")`, "témoin A",
		`Call "read" ("c2")`, `Result ("c2")`, "témoin B", "assistant:\nLa réponse finale.")
	if strings.Contains(m.inspection, "Input:") || strings.Contains(m.inspection, "Estimated context") {
		t.Fatalf("mesures dans /context : %s", m.inspection)
	}
	submitModelTest(m, "/stats")
	for _, want := range []string{
		"Inference 1 · confirmed",
		"  Input: 10   Output: 3",
		"Inference 2 · confirmed",
		"  Input: 20   Output: 2",
		"Current occupancy: 22 tokens",
	} {
		if !strings.Contains(m.inspection, want) {
			t.Fatalf("%q absent de /stats : %s", want, m.inspection)
		}
	}
	key(m, tea.KeyEsc)
	checkSequentialHistoryAfterSwitch(t, m)
}

func TestFailingNativeToolBatchIsNotSent(t *testing.T) {
	stream := toolBatchStream(
		agent.ToolCall{CallID: "c1", Name: "read", Arguments: `{"path":"a.txt"}`},
		agent.ToolCall{CallID: "c2", Name: "read", Arguments: `{"path":"absent.txt"}`},
		agent.ToolCall{CallID: "c3", Name: "read", Arguments: `{"path":"b.txt"}`},
	)
	m, tr := newNativeToolLoop(t, answeredRead, stream, answeredRead)
	writeToolFixture(t, "a.txt", "témoin A\n")
	writeToolFixture(t, "b.txt", "témoin B\n")
	finishModelTurn(t, m, "Tour précédent")
	before := m.conversation
	finishModelTurn(t, m, "Lis le lot.")
	text := transcript(m)
	_, afterFirst, accessed := strings.Cut(text, "✓ read  a.txt")
	_, afterFailure, failed := strings.Cut(afterFirst, "× read  absent.txt")
	if !accessed || !failed || !strings.Contains(afterFailure, `– read  {"path":"b.txt"}`) ||
		!strings.Contains(afterFailure, "Batch results not sent: 1.") || m.conversation != before || len(tr.requests) != 2 {
		t.Fatalf("lot arrêté : %s (%d envois)", text, len(tr.requests))
	}
	finishModelTurn(t, m, "Suite ?")
	if len(tr.requests) != 3 || len(tr.requests[2].Input) != 3 || len(tr.requests[1].Input) != 3 ||
		!reflect.DeepEqual(tr.requests[2].Input[:2], tr.requests[1].Input[:2]) || tr.requests[2].Input[2].Content != "Suite ?" {
		t.Fatalf("tour partiel renvoyé : %+v", tr.requests)
	}
}

func TestInterruptSecondTool(t *testing.T) {
	m, tr := newNativeToolLoop(t, answeredRead, toolCallStream("ls", `{"path":"."}`), numberedToolCall(2, "echo_test", `{"word":"fictif"}`), answeredRead)
	started := make(chan struct{})
	tool := syntheticTool(func(ctx context.Context, _ map[string]any) (string, error) {
		close(started)
		<-ctx.Done()
		return "", ctx.Err()
	})
	option := "ls,echo_test"
	m.session.Tools = selectTestTools(t, &option, tool)
	finishModelTurn(t, m, "Tour précédent")
	before := m.conversation
	submitModelTest(m, "Lancer les deux appels")
	t.Cleanup(m.turn.cancel)
	if msg := nextTranscriptFragment(m); msg.tool == nil || msg.tool.Name != "ls" {
		t.Fatal("premier statut absent")
	} else {
		m.Update(msg)
	}
	m.Update(m.turn.next()) // Mesures de l’inférence qui a demandé le second outil.
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("le second outil n’a pas démarré")
	}
	key(m, tea.KeyEsc)
	finishToolTurnWithoutPrompt(t, m)
	checkAbortedToolTurn(t, m, tr, before, "× echo_test", "Generation interrupted.")
}

func checkAbortedToolTurn(t *testing.T, m *tui, tr *localTransport, before *agent.Conversation, skipped, reason string) {
	t.Helper()
	text := transcript(m)
	_, afterFirst, firstFound := strings.Cut(text, "✓ ls")
	if !firstFound || !strings.Contains(afterFirst, skipped) || !strings.Contains(text, reason) ||
		!strings.Contains(text, "Tool results sent: 1.") {
		t.Fatalf("trace du tour interrompu : %s", text)
	}
	if len(tr.requests) != 3 || len(tr.requests[2].Input) != 5 || m.conversation != before || m.cost.last.inferences != 2 {
		t.Fatalf("contexte, coût ou envois après l’arrêt : %+v / %s", tr.requests, m.cost.detail())
	}
	finishModelTurn(t, m, "Tour suivant")
	if len(tr.requests) != 4 {
		t.Fatalf("envois : %d", len(tr.requests))
	}
	input := tr.requests[3].Input
	if len(input) != 3 || input[0].Content != "Tour précédent" || input[1].Content != "La réponse finale." || input[2].Content != "Tour suivant" {
		t.Fatalf("le tour arrêté a rejoint le prochain envoi : %+v", input)
	}
}
