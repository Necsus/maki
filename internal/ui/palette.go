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
	removed, added, blue, yellow                      tint
	sweep                                             [6]tint // Du point orange à la fin de la traînée.
	color                                             bool
}

// ConfigureColorProfile fixe le profil d’après les capacités du terminal, sans
// tenir compte de NO_COLOR ni de CLICOLOR : settings.json décide des couleurs.
func ConfigureColorProfile() {
	lipgloss.SetColorProfile(lipgloss.DefaultRenderer().Output().ColorProfile())
}

func newPalette(color bool) palette {
	if !color {
		return palette{}
	}
	accent, removed, added := 0x353B47, 0x502A2F, 0x244332
	if !lipgloss.HasDarkBackground() {
		accent, removed, added = 0xE3E7EE, 0xF9DDE0, 0xDCF2DF
	}
	p := palette{
		color:    true,
		salmon:   newTint(0xFA8072, false),
		green:    newTint(greenColor, false),
		blue:     newTint(0x89B4FA, false),
		yellow:   newTint(0xE5C07B, false),
		gray:     newTint(grayColor, false),
		red:      newTint(0xE05A5A, false),
		command:  newTint(commandColor, false),
		question: newTint(accent, true),
		rule:     newTint(accent, false),
		removed:  newTint(removed, true),
		added:    newTint(added, true),
	}
	for i, weight := range [...]int{100, 79, 58, 39, 23, 10} {
		p.sweep[i] = newTint(blend(accent, 0xFF9B42, weight), false)
	}
	return p
}

func blend(from, to, weight int) int {
	var rgb int
	for _, shift := range [...]int{16, 8, 0} {
		a, b := from>>shift&255, to>>shift&255
		rgb |= ((a*(100-weight) + b*weight) / 100) << shift
	}
	return rgb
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
