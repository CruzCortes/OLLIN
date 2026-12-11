// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// World Layer Set: tests
//
// Names resolve by ID and alias, layers switch on by ID only, and the
// listing keeps registration order.

package core

import "testing"

// TestSetResolveAndSwitch: a layer resolves by ID or alias whatever the
// case or padding, an unregistered name does not; SetOn switches only the
// registered layer named, by ID or alias; List gives each layer's state
// in order.
func TestSetResolveAndSwitch(t *testing.T) {
	s := NewSet()
	s.Register(Layer{ID: "daynight", Aliases: []string{"dnc"}, Title: "Day/night cycle"})
	s.Register(Layer{ID: "rivers", Title: "Rivers"})

	for _, name := range []string{"daynight", "dnc", "DNC", " dnc "} {
		if l, ok := s.Resolve(name); !ok || l.ID != "daynight" {
			t.Errorf("Resolve(%q) = %q, %v; want daynight", name, l.ID, ok)
		}
	}
	if _, ok := s.Resolve("pipelines"); ok {
		t.Error("Resolve found a layer that was never registered")
	}

	if s.IsOn("daynight") {
		t.Error("a layer is on before anything switched it")
	}
	s.SetOn("daynight", true)
	s.SetOn("daynight", true) // absolute: twice is the same as once
	s.SetOn("pipelines", true)
	if !s.IsOn("daynight") || s.IsOn("rivers") || s.IsOn("pipelines") {
		t.Error("SetOn did not switch exactly the named, registered layer")
	}
	// An alias switches the layer it names.
	s.SetOn(" DNC ", false)
	s.SetVariant("dnc", "half")
	if s.IsOn("daynight") || s.Variant("daynight") != "half" {
		t.Error("a layer named by its alias was not switched")
	}
	s.SetOn("dnc", true)

	list := s.List()
	if len(list) != 2 || list[0].ID != "daynight" || !list[0].On || list[1].ID != "rivers" || list[1].On {
		t.Errorf("List = %+v, want daynight(on), rivers(off) in registration order", list)
	}
}
