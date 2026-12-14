package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

const (
	commandColor = 0xC4A7E7
	grayColor    = 0x909090
	greenColor   = 0x69B578
)

type palette struct {
	salmon, green, gray, red, command, question, rule tint
}

func newPalette(color bool) palette {
	if !color {
		return palette{}
	}
	accent := 0x353B47
	if !lipgloss.HasDarkBackground() {
		accent = 0xE3E7EE
	}
	return palette{
		salmon:   newTint(0xFA8072, false),
		green:    newTint(greenColor, false),
		gray:     newTint(grayColor, false),
		red:      newTint(0xE05A5A, false),
		command:  newTint(commandColor, false),
		question: newTint(accent, true),
		rule:     newTint(accent, false),
	}
}

type tint string

func newTint(rgb int, background bool) tint {
	profile := lipgloss.ColorProfile()
	if profile.Name() != "TrueColor" {
		return tint(profile.Color(fmt.Sprintf("#%06X", rgb)).Sequence(background))
	}
	// La conversion flottante de termenv v0.16 tronque certains canaux
	// (#353B47 devient #343B47). Garder les octets exacts en 24 bits.
	code := 38
	if background {
		code = 48
	}
	return tint(fmt.Sprintf("%d;2;%d;%d;%d", code, rgb>>16, rgb>>8&255, rgb&255))
}

// Le viewport peut commencer ou finir sur n’importe quelle ligne.
func (t tint) paint(text string) string {
	if t == "" {
		return text
	}
	start := "\x1b[" + string(t) + "m"
	const reset = "\x1b[0m"
	return start + strings.ReplaceAll(text, "\n", reset+"\n"+start) + reset
}
