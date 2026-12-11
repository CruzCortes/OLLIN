// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Outbreak: The Layer
//
// The outbreak as a world layer, /world=virus: where the disease is and
// how bad, drawn over the places people live.
//
//   #   one in ten or more have it now
//   *   one in fifty
//   :   one in five hundred
//   ·   fewer
//   ·   (dim) it has gone, and one in a hundred or more had it
//
// The layer is only the picture. Switching it off hides the outbreak; it
// does not stop it.
//
// Also here: how fast an outbreak's time runs. Much faster than a
// flight's, since an outbreak takes months where a flight takes hours.

package outbreak

import (
	"strconv"
	"strings"

	world "github.com/CruzCortes/OLLIN/internal/world/core"
)

// ID is the layer's canonical name.
const ID = "virus"

// Tones, numbered from the caller's base (see Palette).
const (
	ToneGone uint8 = iota // it has been through here
	ToneFew               // a few have it
	ToneSome              // one in five hundred
	ToneMany              // one in fifty
	ToneMost              // one in ten
	tones
)

// Palette gives the colours behind the tones, in their order: from a dim
// plum where it has passed, through hot pink, to a pale pink where it
// rages.
func Palette() []string {
	return []string{
		ToneGone: "#5B4A63",
		ToneFew:  "#8E3B6A",
		ToneSome: "#C7417C",
		ToneMany: "#FF4F8B",
		ToneMost: "#FFC2D8",
	}
}

// Mark is how a place with the disease is drawn.
type Mark struct {
	Glyph rune
	Tone  uint8
	// Fill is the share of the place's screen cells that get the mark,
	// 0..1: a place a few have it in is dotted, one it rages in is solid.
	Fill float64
}

// The shares of a place's people that step the picture up.
const (
	shareSome = 1.0 / 500
	shareMany = 1.0 / 50
	shareMost = 1.0 / 10
	// goneFrom is how many must have had it for a place it has left to
	// stay marked.
	goneFrom = 1.0 / 100
)

/**
 * Draw - How a place is drawn
 *
 * @param h - How bad it is there (State.At)
 * @returns Mark - The glyph, tone and fill
 * @returns bool - false for a place not worth a mark: nobody has it and
 *                 fewer than goneFrom have had it
 */
func Draw(h Here) (Mark, bool) {
	switch {
	case h.Carrying >= shareMost:
		return Mark{'#', ToneMost, 1}, true
	case h.Carrying >= shareMany:
		return Mark{'*', ToneMany, 0.85}, true
	case h.Carrying >= shareSome:
		return Mark{':', ToneSome, 0.65}, true
	case h.Carrying > 0:
		return Mark{'·', ToneFew, 0.45}, true
	case h.Had >= goneFrom:
		return Mark{'·', ToneGone, 0.3}, true
	}
	return Mark{}, false
}

// Layer is the layer's descriptor for the world layer set.
func (s *State) Layer() world.Layer {
	return world.Layer{
		ID:      ID,
		Aliases: []string{"outbreak", "plague", "infection", "pandemic"},
		Title:   "Outbreak",
		Description: "Where /destruction=virus has spread (make-believe): · : * # from a few with it to one in ten, " +
			"dim where it has passed. Off hides it; it does not stop it.",
		Status: func() string {
			switch {
			case s.Running():
				return "day " + strconv.Itoa(s.Day())
			case s.Begun():
				return "over"
			}
			return "no outbreak"
		},
	}
}

// Speed is how fast an outbreak's time runs.
type Speed struct {
	Name string
	Rate float64 // seconds of the outbreak's time for each real second
	Says string
}

// The three speeds, by the names every OLLIN speed flag uses.
var (
	SpeedNormal = Speed{"normal", 6 * 3600, "six hours a second"}
	SpeedFast   = Speed{"fast", 24 * 3600, "a day a second"}
	SpeedSF90   = Speed{"sf90", 4 * 24 * 3600, "four days a second"}
)

// Speeds lists them, slowest first.
func Speeds() []Speed { return []Speed{SpeedNormal, SpeedFast, SpeedSF90} }

// SpeedNamed finds a speed by name, in any case.
func SpeedNamed(name string) (Speed, bool) {
	for _, s := range Speeds() {
		if strings.EqualFold(strings.TrimSpace(name), s.Name) {
			return s, true
		}
	}
	return Speed{}, false
}
