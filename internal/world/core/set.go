// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// World Layer Set
//
// The registered layers and which of them are on. Built once at startup
// (tui.New) and shared by pointer: the /world tool READS it to resolve
// names and report state; the TUI WRITES it when it applies a LayerEffect.
// That one-writer rule is what keeps tools UI-agnostic — a tool never flips
// a layer itself, it asks for the change as an effect.
//
// Registration order is listing order, so /world output is stable.

package core

import "strings"

// Set holds the registered layers and their on/off state.
type Set struct {
	layers []Layer
	index  map[string]int // ID and every alias -> position in layers
	on     map[string]bool
	shown  map[string]string // canonical ID -> variant showing ("" = whole)
}

// NewSet creates an empty layer set.
func NewSet() *Set {
	return &Set{index: make(map[string]int), on: make(map[string]bool), shown: make(map[string]string)}
}

// Register adds a layer (off by default). Its ID and aliases all resolve;
// a name already taken by an earlier layer now resolves to this one.
func (s *Set) Register(l Layer) {
	s.layers = append(s.layers, l)
	i := len(s.layers) - 1
	s.index[strings.ToLower(l.ID)] = i
	for _, a := range l.Aliases {
		s.index[strings.ToLower(a)] = i
	}
}

// Resolve finds a layer by ID or alias, case-insensitively.
func (s *Set) Resolve(name string) (Layer, bool) {
	i, ok := s.index[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return Layer{}, false
	}
	return s.layers[i], true
}

// IsOn reports whether the layer with this canonical ID is on.
func (s *Set) IsOn(id string) bool { return s.on[id] }

// SetOn switches a layer, named by its ID or an alias. Unknown names are
// ignored.
func (s *Set) SetOn(id string, on bool) {
	if l, ok := s.Resolve(id); ok {
		s.on[l.ID] = on
	}
}

// Variant reports which variant of a layer is showing ("" = the whole
// layer). It is remembered while the layer is off.
func (s *Set) Variant(id string) string { return s.shown[id] }

// SetVariant chooses which variant of a layer shows, by the layer's ID or
// an alias and the variant's Name ("" = the whole layer). Unknown layers
// are ignored; the variant name is stored as given, unchecked.
func (s *Set) SetVariant(id, variant string) {
	if l, ok := s.Resolve(id); ok {
		s.shown[l.ID] = variant
	}
}

// List returns every layer with its state, in registration order.
func (s *Set) List() []State {
	out := make([]State, len(s.layers))
	for i, l := range s.layers {
		out[i] = State{Layer: l, On: s.on[l.ID], Variant: s.shown[l.ID]}
	}
	return out
}
