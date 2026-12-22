package agent

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
)

type fakeProvider struct {
	model  string
	prompt Prompt
	err    error
}

func (p *fakeProvider) CheckModel(_ context.Context, model string) (ModelCapabilities, error) {
	p.model = model
	return ModelCapabilities{}, p.err
}

func (p *fakeProvider) Chat(_ context.Context, model string, prompt Prompt, out io.Writer) (Usage, error) {
	if model != p.model {
		return Usage{}, errors.New("modèle différent de celui vérifié au démarrage")
	}
	prompt.Messages = slices.Clone(prompt.Messages)
	p.prompt = prompt
	if p.err != nil {
		return Usage{}, p.err
	}
	_, err := io.WriteString(out, "réponse à "+prompt.Messages[len(prompt.Messages)-1].Content)
	return Usage{}, err
}

func TestAskSendsOnlyCurrentQuestion(t *testing.T) {
	p := &fakeProvider{}
	a, err := New(t.Context(), p, "local")
	if err != nil {
		t.Fatal(err)
	}
	for _, question := range []string{"Q1", "Q2", "Q3"} {
		var answer strings.Builder
		next, err := a.Ask(t.Context(), nil, question, &answer)
		if next != nil {
			t.Fatal("historique créé en mode indépendant")
		}
		if err != nil || answer.String() != "réponse à "+question {
			t.Fatalf("%s : réponse %q, erreur %v", question, answer.String(), err)
		}
		want := []Message{{Role: "user", Content: question}}
		if p.prompt.Instructions != "" || !slices.Equal(p.prompt.Messages, want) {
			t.Errorf("%s : obtenu %+v, attendu %v sans instruction", question, p.prompt, want)
		}
	}
}

func TestProviderFailure(t *testing.T) {
	failure := errors.New("modèle indisponible")
	p := &fakeProvider{err: failure}
	if _, err := New(t.Context(), p, "local"); !errors.Is(err, failure) {
		t.Fatalf("erreur de démarrage inattendue : %v", err)
	}
	p.err = nil
	a, err := New(t.Context(), p, "local")
	if err != nil {
		t.Fatal(err)
	}
	p.err = failure
	current := &Conversation{}
	if _, err := a.Ask(t.Context(), current, "échec", io.Discard); !errors.Is(err, failure) {
		t.Fatalf("erreur de conversation inattendue : %v", err)
	}
	p.err = nil
	if _, err := a.Ask(t.Context(), current, "nouvel essai", io.Discard); err != nil {
		t.Fatal(err)
	}
	if p.prompt.Instructions != SystemInstructions || !slices.Equal(p.prompt.Messages, []Message{{Role: "user", Content: "nouvel essai"}}) {
		t.Errorf("prompt après un tour incomplet : %+v", p.prompt)
	}
}
