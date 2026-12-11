// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// World Tool
//
// /world — switches the layers of the world on and off:
//
//   /world              list every layer and whether it is on
//   /world=dnc          toggle the day/night cycle
//   /world=dnc,on       set it on   (same result however often it runs)
//   /world=dnc,off      set it off
//   /world=faults -main show only part of a layer (a "variant": the layer
//                       names the flags it takes)
//   /world=off          every layer off, whatever is on
//
// ONE tool for EVERY layer: a new layer is registered in the layer set,
// never given a new command. The grammar already says it: each argument
// narrows the one before it (world, then layer, then state).
//
// Built for two callers. A person can leave the state out and toggle. An
// AI agent or a script cannot see the screen, so it should always pass on
// or off, a request that means the same however often it is made, and can
// call bare /world to read the state without changing anything. Every
// reply names the state the layer ended up in.
//
// The tool never flips a layer itself: it reads the layer set and returns a
// LayerEffect; the caller applies it. The description, the examples and
// the list of valid layers in an error are generated from the layer set,
// so they cannot drift from what is registered. Only the usage line is
// fixed text.
//
// worldtools is the domain folder for tools that change what is shown on
// the Earth.

package worldtools

import (
	"context"
	"strings"

	"github.com/CruzCortes/OLLIN/internal/tools/core"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
	world "github.com/CruzCortes/OLLIN/internal/world/core"
)

// Layers is the read-only view of the layer set the tool needs.
// world.Set implements this.
type Layers interface {
	Resolve(name string) (world.Layer, bool)
	IsOn(id string) bool
	Variant(id string) string
	List() []world.State
}

// World is the /world tool.
type World struct {
	layers Layers
}

// NewWorld creates the /world tool over a layer set.
func NewWorld(l Layers) *World {
	return &World{layers: l}
}

// Name, Description, Usage and Examples describe the tool (core.Tool).
func (w *World) Name() string { return "world" }

func (w *World) Description() string {
	return "Switch world layers on or off (" + strings.Join(w.names(), ", ") +
		"). Bare /world lists them with their state."
}

func (w *World) Usage() string { return "/world[=<layer>[,on|off] [-<variant>] | =off]" }

// Advice is for an AI agent switching layers for someone.
func (w *World) Advice() []string {
	return []string{
		"Use ,on and ,off rather than the bare toggle: you cannot see the screen, and a toggle may do the opposite of what you meant.",
		"Say what a layer shows when you turn it on (/say), and turn off the ones you turned on when the answer no longer needs them.",
		"/world=off hides every layer, including ones the person turned on themselves. Use it only when asked for a clean globe.",
	}
}

func (w *World) Examples() []string {
	ex := []string{"/world"}
	if all := w.layers.List(); len(all) > 0 {
		name := shortName(all[0].Layer)
		ex = append(ex, "/world="+name, "/world="+name+",on", "/world="+name+",off")
	}
	for _, s := range w.layers.List() {
		if len(s.Variants) > 0 {
			ex = append(ex, "/world="+shortName(s.Layer)+",on -"+s.Variants[0].Name)
			break
		}
	}
	return append(ex, "/world=off")
}

/**
 * Execute - Lists the layers, switches one, or switches them all off
 *
 * A layer with no state given is toggled, and so is one given the state
 * "toggle". The effect always carries the state the layer is to end up
 * in, never "toggle".
 *
 * @param args - Nothing, a layer and its state, or off; and a variant's flag
 * @returns core.Result - The outcome line and the effects to apply
 * @returns error - Always nil
 */
func (w *World) Execute(_ context.Context, args []string) (core.Result, error) {
	args, flags := core.SplitFlags(args)
	if len(args) == 0 {
		if len(flags) > 0 {
			return core.Result{Text: "a flag needs a layer   usage: " + w.Usage()}, nil
		}
		return w.list(), nil
	}

	layer, ok := w.layers.Resolve(args[0])
	if !ok {
		if allOff[strings.ToLower(strings.TrimSpace(args[0]))] {
			if len(args) > 1 || len(flags) > 0 {
				return core.Result{Text: "off takes nothing else   usage: /world=off"}, nil
			}
			return w.everythingOff(), nil
		}
		return core.Result{Text: "unknown layer: " + args[0] +
			" (available: " + strings.Join(w.names(), ", ") + ")"}, nil
	}

	// At most one flag, and it must be one of this layer's variants.
	var variant world.Variant
	for name := range flags {
		v, ok := layer.VariantNamed(name)
		switch {
		case !ok && len(layer.Variants) == 0:
			return core.Result{Text: "unknown flag: -" + name + "   " + layer.Title + " takes no flags"}, nil
		case !ok:
			return core.Result{Text: "unknown flag: -" + name + "   " + layer.Title + " takes: " + flagList(layer)}, nil
		case variant.Name != "" && variant.Name != v.Name:
			return core.Result{Text: "one flag at a time: " + flagList(layer) + "   (none shows everything)"}, nil
		}
		variant = v
	}

	// No state given: toggle. Asking for a different variant of a layer
	// that is on is a change of what shows, never a switch off.
	wasOn := w.layers.IsOn(layer.ID)
	on := !wasOn || (len(flags) > 0 && w.layers.Variant(layer.ID) != variant.Name)
	if len(args) > 1 {
		switch strings.ToLower(args[1]) {
		case "on":
			on = true
		case "off":
			on = false
		case "toggle":
		default:
			return core.Result{Text: "unknown state: " + args[1] + " (use on or off)"}, nil
		}
	}

	return core.Result{
		Text:    stateLine(layer, on, variant),
		Effects: []effects.Effect{effects.LayerEffect{ID: layer.ID, On: on, Variant: variant.Name}},
	}, nil
}

// allOff are the words that, in place of a layer, mean every layer off.
// A layer registered under one of these names would win.
var allOff = map[string]bool{"off": true, "none": true, "clear": true}

// everythingOff switches off every layer that is on. It reads the layer
// set, so layers added later are covered without a change here.
func (w *World) everythingOff() core.Result {
	var effs []effects.Effect
	var titles []string
	for _, s := range w.layers.List() {
		if s.On {
			effs = append(effs, effects.LayerEffect{ID: s.ID, On: false})
			titles = append(titles, s.Title)
		}
	}
	if len(effs) == 0 {
		return core.Result{Text: "All layers already off"}
	}
	return core.Result{Text: "Layers off: " + strings.Join(titles, ", "), Effects: effs}
}

// flagList writes a layer's flags: "-main, -others".
func flagList(l world.Layer) string {
	names := make([]string, len(l.Variants))
	for i, v := range l.Variants {
		names[i] = "-" + v.Name
	}
	return strings.Join(names, ", ")
}

// list reports every layer and its state: a panel for people, and the same
// facts on one line in Text for callers that only read text.
func (w *World) list() core.Result {
	all := w.layers.List()
	lines := make([]string, 0, len(all)*3+2)
	lines = append(lines, "Layers of the world. /world=<layer>,on|off switches one; /world=off all.", "")
	summary := make([]string, 0, len(all))

	for _, s := range all {
		title, state := s.Title, strings.ToLower(onOff(s.On))
		if v, ok := s.VariantNamed(s.Variant); ok && s.On {
			title += " (" + v.Title + ")"
			state += " -" + v.Name
		}
		lines = append(lines,
			pad(s.ID, 12)+pad(onOff(s.On), 5)+title,
			"    "+s.Description)
		if len(s.Aliases) > 0 {
			lines = append(lines, "    also: "+strings.Join(s.Aliases, ", "))
		}
		for _, v := range s.Variants {
			lines = append(lines, "    -"+pad(v.Name, 8)+v.Title)
		}
		summary = append(summary, s.ID+"="+state)
	}

	return core.Result{
		Text: "layers: " + strings.Join(summary, ", "),
		Effects: []effects.Effect{effects.ShowTextEffect{
			Title: "World Layers",
			Lines: lines,
		}},
	}
}

// stateLine is the outcome line: the layer, the state it ended up in, the
// variant showing, and the layer's live fact when it is on and has one.
func stateLine(l world.Layer, on bool, v world.Variant) string {
	line := l.Title + " " + onOff(on)
	if on && v.Name != "" {
		line += " — " + v.Title
	}
	if on && l.Status != nil {
		if s := l.Status(); s != "" {
			line += " — " + s
		}
	}
	return line
}

// names lists the canonical layer names, in registration order.
func (w *World) names() []string {
	all := w.layers.List()
	out := make([]string, len(all))
	for i, s := range all {
		out[i] = s.ID
	}
	return out
}

// shortName is the handiest thing to type for a layer: its first alias.
func shortName(l world.Layer) string {
	if len(l.Aliases) > 0 {
		return l.Aliases[0]
	}
	return l.ID
}

// onOff writes a state: "ON" or "OFF".
func onOff(b bool) string {
	if b {
		return "ON"
	}
	return "OFF"
}

// pad fills text out to a width, and always leaves one space after it.
func pad(s string, width int) string {
	if n := width - len([]rune(s)); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s + " "
}
