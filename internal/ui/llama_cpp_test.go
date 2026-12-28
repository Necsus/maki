package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/necsus/maki/internal/agent"
	"github.com/necsus/maki/internal/provider"
	"github.com/necsus/maki/internal/settings"
)

type llamaRTFunc func(*http.Request) (*http.Response, error)

func (f llamaRTFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type llamaBlockingBody struct {
	ctx  context.Context
	data []byte
	once *sync.Once
	sent chan struct{}
}

func (b *llamaBlockingBody) Read(p []byte) (int, error) {
	if len(b.data) > 0 {
		n := copy(p, b.data)
		b.data = b.data[n:]
		if len(b.data) == 0 {
			b.once.Do(func() { close(b.sent) })
		}
		return n, nil
	}
	<-b.ctx.Done()
	return 0, b.ctx.Err()
}

func (*llamaBlockingBody) Close() error { return nil }

func TestLlamaCppLabelsAndKeyError(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	s := SessionInfo{Provider: "llama-cpp", Model: "mon-alias"}
	if s.providerLabel() != "llama.cpp" || s.modelLabel() != "llama.cpp · mon-alias" || KeyLabel("llama-cpp") != "llama.cpp" {
		t.Fatalf("libellés : %q / %q", s.providerLabel(), s.modelLabel())
	}
	err := keyFileError(fmt.Errorf("%w", provider.ErrKeyRejected), "k", "llama-cpp", provider.KeyPolicy{Mode: provider.KeyOptional})
	if !errors.Is(err, provider.ErrKeyRejected) || !strings.Contains(err.Error(), settings.File()) {
		t.Fatalf("erreur de clé sans chemin settings.json : %v", err)
	}
}

func TestLlamaCppTUIContextAndInterrupt(t *testing.T) {
	sent := make(chan struct{})
	interruptStream := `data: {"choices":[{"index":0,"delta":{"content":"Partiel interrompu"}}]}` + "\n\n"
	fullStream := `data: {"choices":[{"index":0,"delta":{"content":"Fragment un "}}]}` + "\n\n" +
		`data: {"choices":[{"index":0,"delta":{"content":"deux"}}]}` + "\n\n" +
		`data: {"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` + "\n\n" + "data: [DONE]\n\n"

	client := &http.Client{Transport: llamaRTFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method == http.MethodGet && req.URL.String() == "http://127.0.0.1:8080/v1/models" {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"data":[{"id":"alias-tui"}]}`))}, nil
		}
		if req.Method == http.MethodGet && req.URL.Path == "/props" {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"chat_template_caps":{"supports_reasoning_effort":true,"reasoning_effort_levels":["low","high"]}}`))}, nil
		}
		if req.URL.String() != "http://127.0.0.1:8080/v1/chat/completions" || req.Method != http.MethodPost {
			return nil, errors.New("destination inattendue")
		}
		body, _ := io.ReadAll(req.Body)
		_ = req.Body.Close()
		if strings.Contains(string(body), `"content":"à interrompre"`) {
			var once sync.Once
			return &http.Response{StatusCode: http.StatusOK, Body: &llamaBlockingBody{
				ctx: req.Context(), data: []byte(interruptStream), once: &once, sent: sent,
			}}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(fullStream))}, nil
	})}
	p, err := provider.New("llama-cpp", "", "", client, nil)
	if err != nil {
		t.Fatal(err)
	}
	a, err := agent.New(t.Context(), p, "alias-tui")
	if err != nil {
		t.Fatal(err)
	}
	m := newTUI(t.Context(), a, SessionInfo{Provider: "llama-cpp", Model: "alias-tui", Profile: "default"}, false)
	m.resize(110, 32)
	if !strings.Contains(m.header(), "llama.cpp") || !strings.Contains(m.welcome(), "llama.cpp") || !strings.Contains(m.model, "alias-tui") {
		t.Fatalf("en-tête ou accueil incorrect : header=%q welcome=%q", m.header(), m.welcome())
	}
	for _, want := range []string{"alias-tui · none", "alias-tui · low", "alias-tui · high", "alias-tui · default"} {
		key(m, tea.KeyShiftTab)
		if !strings.Contains(m.header(), want) {
			t.Fatalf("effort de raisonnement : header=%q, attendu %q", m.header(), want)
		}
	}
	if m.conversation == nil || m.conversation.HasToolData() {
		t.Fatal("contexte interactif attendu")
	}
	// Les outils natifs sont indisponibles pour ce fournisseur texte : aucun outil n'est proposé.
	if defs := m.session.Tools.Definitions(a); len(defs) != 0 {
		t.Fatalf("outils proposés sur llama.cpp : %d", len(defs))
	}

	finishModelTurn(t, m, "tour long")
	if m.conversation == nil || !strings.Contains(contextCommand(m.conversation, "/context", nil), "Fragment un deux") {
		t.Fatalf("tour complet absent du contexte : %q", contextCommand(m.conversation, "/context", nil))
	}
	before := m.conversation

	submitModelTest(m, "à interrompre")
	select {
	case <-sent:
	case <-time.After(3 * time.Second):
		t.Fatal("premier fragment jamais lu")
	}
	m.Update(m.turn.next())
	if !strings.Contains(transcript(m), "Partiel interrompu") {
		t.Fatalf("fragment partiel non affiché : %q", transcript(m))
	}
	key(m, tea.KeyEsc)
	for m.turn != nil {
		m.Update(m.turn.next())
	}
	if m.conversation != before || strings.Contains(contextCommand(m.conversation, "/context", nil), "Partiel interrompu") ||
		strings.Contains(contextCommand(m.conversation, "/context", nil), "à interrompre") {
		t.Fatalf("le tour interrompu a été mémorisé : %q", contextCommand(m.conversation, "/context", nil))
	}

	submitModelTest(m, "/context")
	if m.inspection == "" || !strings.Contains(m.inspection, "Fragment un deux") || strings.Contains(m.inspection, "Partiel") {
		t.Fatalf("vue /context incorrecte : %q", m.inspection)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
}
