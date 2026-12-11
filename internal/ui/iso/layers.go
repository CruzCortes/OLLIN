// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Focus Layers
//
// The two kinds of layer the focus view draws from data: lines and pins.
// Neither knows what it is showing. A layer is given a function that
// finds what there is inside a rectangle of the world, and draws what
// comes back: the app's state lines and fault lines are both Lines, its
// peaks and airports both Pins.
//
// To show something new, write the function that finds it and make a
// layer of it (the app does this in internal/tui/focus.go); nothing here
// changes. A new kind of drawing (buildings as boxes, say) is a new type
// that implements Layer.

package iso

// Line is a line on the ground, with or without a name.
type Line struct {
	Points [][]float64 // the places along it, each {lon, lat}
	Name   string      // "" for none
	At     [2]float64  // where the name goes, {lon, lat}
	Tone   Tone        // its own tone; ToneNone = the layer's
}

// Lines is a layer of lines. Find returns the lines in a rectangle, given
// the km of ground across the screen; Tone is for a line with none of its
// own.
type Lines struct {
	Id   string
	Tone Tone
	Find func(b Bounds, span float64) []Line
}

// ID is the layer's name in commands (Layer).
func (l *Lines) ID() string { return l.Id }

// Draw draws the lines in view, each in its own tone or the layer's, and
// writes their names in the quiet tone, where names are wanted.
func (l *Lines) Draw(s *Stage) {
	found := l.Find(s.Bounds(), s.Span())
	// Names first: a line gives way to a word, not the other way round.
	for i := range found {
		if found[i].Name != "" {
			s.Word(found[i].At[1], found[i].At[0], found[i].Name, ToneDim)
		}
	}
	for i := range found {
		tone := l.Tone
		if found[i].Tone != ToneNone {
			tone = found[i].Tone
		}
		s.Path(found[i].Points, tone)
	}
}

// Pin is a marked place.
type Pin struct {
	Lat, Lon float64
	Name     string
}

// Pins is a layer of marked places.
type Pins struct {
	Id   string
	Mark rune
	Tone Tone
	Most int // how many to show at once
	// Find returns the places in a rectangle, the most important first.
	Find func(b Bounds, most int) []Pin
}

// ID is the layer's name in commands (Layer).
func (p *Pins) ID() string { return p.Id }

// Draw marks the most important places in view, up to Most of them. It
// asks for three times as many, since some will be hidden by the ground
// or have no room for their mark and name.
func (p *Pins) Draw(s *Stage) {
	shown := 0
	for _, pin := range p.Find(s.Bounds(), p.Most*3) {
		if shown >= p.Most {
			break
		}
		if s.Pin(pin.Lat, pin.Lon, p.Mark, pin.Name, p.Tone) {
			shown++
		}
	}
}
