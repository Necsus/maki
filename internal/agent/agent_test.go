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
	model    string
	messages []Message
	err      error
}

func (p *fakeProvider) CheckModel(_ context.Context, model string) error {
	p.model = model
	return p.err
}

func (p *fakeProvider) Chat(_ context.Context, model string, messages []Message, out io.Writer) (Usage, error) {
	if model != p.model {
		return Usage{}, errors.New("modèle différent de celui vérifié au démarrage")
	}
	p.messages = slices.Clone(messages)
	if p.err != nil {
		return Usage{}, p.err
	}
	_, err := io.WriteString(out, "réponse à "+messages[len(messages)-1].Content)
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
		if !slices.Equal(p.messages, want) {
			t.Errorf("%s : obtenu %v, attendu %v", question, p.messages, want)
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
	if !slices.Equal(p.messages, []Message{{"user", "nouvel essai"}}) {
		t.Errorf("un tour incomplet a été conservé : %v", p.messages)
	}
}
