// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// World Tool: tests
//
// /world over a real layer set: absolute states, toggles, the list,
// variants, everything off, and the mistakes that are refused.

package worldtools

import (
	"context"
	"strings"
	"testing"

	"github.com/CruzCortes/OLLIN/internal/tools/effects"
	world "github.com/CruzCortes/OLLIN/internal/world/core"
)

// newSet is a layer set with the day/night cycle alone.
func newSet() *world.Set {
	s := world.NewSet()
	s.Register(world.Layer{
		ID: "daynight", Aliases: []string{"dnc"}, Title: "Day/night cycle",
		Description: "Daylight and darkness.",
		Status:      func() string { return "sun overhead 22.1°S 47.3°W" },
	})
	return s
}

// run executes the tool and gives back its text and effects.
func run(t *testing.T, w *World, args ...string) (string, []effects.Effect) {
	t.Helper()
	res, err := w.Execute(context.Background(), args)
	if err != nil {
		t.Fatalf("Execute(%v): %v", args, err)
	}
	return res.Text, res.Effects
}

// layerEffect is the one LayerEffect a result carries.
func layerEffect(t *testing.T, effs []effects.Effect) effects.LayerEffect {
	t.Helper()
	if len(effs) != 1 {
		t.Fatalf("got %d effects, want 1", len(effs))
	}
	ef, ok := effs[0].(effects.LayerEffect)
	if !ok {
		t.Fatalf("effect is %T, want LayerEffect", effs[0])
	}
	return ef
}

// TestExplicitStateIsAbsolute: the contract for callers that cannot see
// the screen. On means on and off means off, whatever the layer was
// before, and the reply says so.
func TestExplicitStateIsAbsolute(t *testing.T) {
	set := newSet()
	w := NewWorld(set)

	for _, start := range []bool{false, true} {
		set.SetOn("daynight", start)

		text, effs := run(t, w, "dnc", "on")
		if ef := layerEffect(t, effs); ef.ID != "daynight" || !ef.On {
			t.Errorf("from %v, /world=dnc,on -> %+v", start, ef)
		}
		if !strings.Contains(text, "ON") || !strings.Contains(text, "sun overhead") {
			t.Errorf("on reply %q should name the state and the layer's live fact", text)
		}

		text, effs = run(t, w, "DNC", "OFF")
		if ef := layerEffect(t, effs); ef.ID != "daynight" || ef.On {
			t.Errorf("from %v, /world=DNC,OFF -> %+v", start, ef)
		}
		if !strings.Contains(text, "OFF") || strings.Contains(text, "sun overhead") {
			t.Errorf("off reply %q should name the state and nothing more", text)
		}
	}
}

// TestNoStateToggles: the tool only REQUESTS the change; state moves when
// the caller applies the effect.
func TestNoStateToggles(t *testing.T) {
	set := newSet()
	w := NewWorld(set)

	_, effs := run(t, w, "dnc")
	if !layerEffect(t, effs).On {
		t.Error("toggle from off did not ask for on")
	}
	if set.IsOn("daynight") {
		t.Error("the tool switched the layer itself instead of returning an effect")
	}

	set.SetOn("daynight", true) // the caller applies it
	_, effs = run(t, w, "daynight")
	if layerEffect(t, effs).On {
		t.Error("toggle from on did not ask for off")
	}
}

// TestListReadsWithoutChanging: bare /world is the read side.
func TestListReadsWithoutChanging(t *testing.T) {
	set := newSet()
	set.SetOn("daynight", true)
	w := NewWorld(set)

	text, effs := run(t, w)
	if text != "layers: daynight=on" {
		t.Errorf("list text = %q", text)
	}
	if len(effs) != 1 {
		t.Fatalf("got %d effects, want one panel", len(effs))
	}
	panel, ok := effs[0].(effects.ShowTextEffect)
	if !ok {
		t.Fatalf("effect is %T, want ShowTextEffect", effs[0])
	}
	body := strings.Join(panel.Lines, "\n")
	for _, want := range []string{"daynight", "ON", "Day/night cycle", "dnc"} {
		if !strings.Contains(body, want) {
			t.Errorf("panel is missing %q:\n%s", want, body)
		}
	}
}

// TestRecoverableErrors: bad input is an explanation, never an error.
func TestRecoverableErrors(t *testing.T) {
	w := NewWorld(newSet())

	text, effs := run(t, w, "pipelines")
	if len(effs) != 0 || !strings.Contains(text, "unknown layer: pipelines") || !strings.Contains(text, "daynight") {
		t.Errorf("unknown layer -> %q, %d effects", text, len(effs))
	}

	text, effs = run(t, w, "dnc", "maybe")
	if len(effs) != 0 || !strings.Contains(text, "unknown state: maybe") {
		t.Errorf("unknown state -> %q, %d effects", text, len(effs))
	}
}

// TestSelfDescription: the description lists the layers of the set, and
// the examples show the explicit on form with a layer's first alias.
func TestSelfDescription(t *testing.T) {
	w := NewWorld(newSet())
	if !strings.Contains(w.Description(), "daynight") {
		t.Errorf("description %q does not list the layers", w.Description())
	}
	if ex := strings.Join(w.Examples(), " "); !strings.Contains(ex, "/world=dnc,on") {
		t.Errorf("examples %q do not show the explicit form", ex)
	}
}

// withFaults is a set with a second layer that has variants.
func withFaults() *world.Set {
	s := newSet()
	s.Register(world.Layer{
		ID: "faults", Aliases: []string{"fault"}, Title: "Fault lines",
		Variants: []world.Variant{
			{Name: "main", Aliases: []string{"major"}, Title: "plate boundaries only"},
			{Name: "others", Title: "faults inside the plates only"},
		},
	})
	return s
}

// apply does what the TUI does with a LayerEffect.
func apply(s *world.Set, effs []effects.Effect) {
	for _, e := range effs {
		if ef, ok := e.(effects.LayerEffect); ok {
			if ef.On {
				s.SetVariant(ef.ID, ef.Variant)
			}
			s.SetOn(ef.ID, ef.On)
		}
	}
}

// TestVariants: a flag narrows what a layer shows; no flag shows all of
// it; asking for another variant of a layer that is on changes what
// shows and never switches it off.
func TestVariants(t *testing.T) {
	s := withFaults()
	w := NewWorld(s)
	step := func(want effects.LayerEffect, wantText string, args ...string) {
		t.Helper()
		text, effs := run(t, w, args...)
		if got := layerEffect(t, effs); got != want {
			t.Errorf("%v -> %+v, want %+v", args, got, want)
		}
		if !strings.Contains(text, wantText) {
			t.Errorf("%v -> %q, want it to say %q", args, text, wantText)
		}
		apply(s, effs)
	}

	step(effects.LayerEffect{ID: "faults", On: true, Variant: "main"}, "Fault lines ON — plate boundaries only", "faults", "-main")
	step(effects.LayerEffect{ID: "faults", On: true, Variant: "others"}, "faults inside the plates only", "faults", "-others")
	step(effects.LayerEffect{ID: "faults", On: true, Variant: "main"}, "plate boundaries only", "fault", "on", "-major") // alias, absolute
	step(effects.LayerEffect{ID: "faults", On: true, Variant: "main"}, "plate boundaries only", "fault", "on", "-main")  // twice is once
	step(effects.LayerEffect{ID: "faults", On: true}, "Fault lines ON", "faults", "on")                                  // no flag: all of it
	step(effects.LayerEffect{ID: "faults", On: true, Variant: "main"}, "plate boundaries only", "faults", "-main")
	step(effects.LayerEffect{ID: "faults", On: false, Variant: "main"}, "Fault lines OFF", "faults", "-main") // the same again: toggle
	step(effects.LayerEffect{ID: "faults", On: true}, "Fault lines ON", "faults")

	if text, _ := run(t, w); !strings.Contains(text, "faults=on") {
		t.Errorf("list = %q", text)
	}
	apply(s, []effects.Effect{effects.LayerEffect{ID: "faults", On: true, Variant: "main"}})
	if text, _ := run(t, w); !strings.Contains(text, "faults=on -main") {
		t.Errorf("list = %q, want the variant showing", text)
	}

	for args, want := range map[string]string{
		"faults -deep":         "unknown flag: -deep   Fault lines takes: -main, -others",
		"faults -main -others": "one flag at a time",
		"dnc -main":            "Day/night cycle takes no flags",
		"-main":                "a flag needs a layer",
	} {
		text, effs := run(t, w, strings.Fields(args)...)
		if len(effs) != 0 || !strings.Contains(text, want) {
			t.Errorf("%q -> %q, %d effects; want %q and none", args, text, len(effs), want)
		}
	}
}

// TestEverythingOff: /world=off switches off whatever is on, and only
// that; with nothing on it changes nothing and says so.
func TestEverythingOff(t *testing.T) {
	s := withFaults()
	w := NewWorld(s)

	if text, effs := run(t, w, "off"); len(effs) != 0 || text != "All layers already off" {
		t.Errorf("nothing on -> %q, %d effects", text, len(effs))
	}

	s.SetOn("faults", true)
	text, effs := run(t, w, "off")
	if got := layerEffect(t, effs); got != (effects.LayerEffect{ID: "faults"}) || text != "Layers off: Fault lines" {
		t.Errorf("one on -> %q, %+v", text, got)
	}

	s.SetOn("daynight", true)
	for _, word := range []string{"off", "OFF", "none", "clear"} {
		text, effs := run(t, w, word)
		if len(effs) != 2 || text != "Layers off: Day/night cycle, Fault lines" {
			t.Errorf("%s with two on -> %q, %d effects", word, text, len(effs))
		}
	}
	apply(s, effs)
	_, effs = run(t, w, "off")
	apply(s, effs)
	if s.IsOn("daynight") || s.IsOn("faults") {
		t.Error("a layer is still on after /world=off")
	}

	if text, effs := run(t, w, "off", "-main"); len(effs) != 0 || !strings.Contains(text, "off takes nothing else") {
		t.Errorf("off -main -> %q, %d effects", text, len(effs))
	}
}
