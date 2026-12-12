package agent

import (
	"context"
	"errors"
	"slices"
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

func (p *fakeProvider) Chat(_ context.Context, model string, messages []Message) (string, error) {
	if model != p.model {
		return "", errors.New("modèle différent de celui vérifié au démarrage")
	}
	p.messages = slices.Clone(messages)
	if p.err != nil {
		return "", p.err
	}
	return "réponse à " + messages[len(messages)-1].Content, nil
}

func TestConversation(t *testing.T) {
	p := &fakeProvider{}
	a, err := New(t.Context(), p, "local", 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, question := range []string{"Q1", "Q2", "Q3"} {
		answer, err := a.Ask(t.Context(), question)
		if err != nil || answer != "réponse à "+question {
			t.Fatalf("%s : réponse %q, erreur %v", question, answer, err)
		}
	}
	want := []Message{{"user", "Q2"}, {"assistant", "réponse à Q2"}, {"user", "Q3"}}
	if !slices.Equal(p.messages, want) {
		t.Errorf("troisième requête : obtenu %v, attendu %v", p.messages, want)
	}
}

func TestProviderFailure(t *testing.T) {
	failure := errors.New("modèle indisponible")
	p := &fakeProvider{err: failure}
	if _, err := New(t.Context(), p, "local", 2); !errors.Is(err, failure) {
		t.Fatalf("erreur de démarrage inattendue : %v", err)
	}
	p.err = nil
	a, err := New(t.Context(), p, "local", 2)
	if err != nil {
		t.Fatal(err)
	}
	p.err = failure
	if _, err := a.Ask(t.Context(), "échec"); !errors.Is(err, failure) {
		t.Fatalf("erreur de conversation inattendue : %v", err)
	}
	p.err = nil
	if _, err := a.Ask(t.Context(), "nouvel essai"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.messages, []Message{{"user", "nouvel essai"}}) {
		t.Errorf("un tour incomplet a été conservé : %v", p.messages)
	}
}
