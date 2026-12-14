package ui

import (
	"os"
	"testing"
)

func TestWindowsConsole(t *testing.T) {
	in, err := os.Open("CONIN$")
	if os.IsNotExist(err) {
		t.Skip("aucune console Windows attachée au processus")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.Open("CONOUT$")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()

	if !interactiveDevice(in) {
		t.Error("la saisie au clavier doit activer le contexte OpenAI")
	}
	if !sameTerminal(out, out) {
		t.Error("les traces et les réponses partagent la console")
	}
}

func TestWindowsRedirectedInput(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	if interactiveDevice(r) {
		t.Fatal("une entrée redirigée ne doit pas activer le contexte")
	}
}
