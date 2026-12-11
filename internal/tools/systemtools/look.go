// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Look Tool
//
// /look — reports what OLLIN is showing, in words. It changes nothing.
//
// Built for callers that cannot see the screen: an AI agent, a script
// driving OLLIN from outside (`ollin send`, see internal/remote). Before it
// acts, such a caller needs to know where the view is, which layers are
// on, what /destruction has left on the map and whether anything is still
// moving — and afterwards, whether what it asked for happened. Every line
// is "name: value", so it can be read by a program as easily as by a
// model, and when there is something to undo the last line says how.
//
// A person can type it too; they get the same report in a panel.
//
// The tool reads three things it is given and owns none of them:
//
//   Eyes     What only the app knows — where the view is, whether it is
//            in flight. The app writes the latest Sight into it before it
//            runs any tool; the tool reads it. That is the one piece of
//            plumbing this tool adds: tools otherwise never see the view.
//   Layers   The world layer set (read-only).
//   Ruin     What /destruction has done (read-only).

package systemtools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/CruzCortes/OLLIN/internal/tools/core"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
	world "github.com/CruzCortes/OLLIN/internal/world/core"
	"github.com/CruzCortes/OLLIN/internal/world/ruin"
)

// Sight is what the app knows about its own view at one instant.
type Sight struct {
	Ready bool // false while the title screen is still up

	Lat, Lon          float64 // the place at the centre of the view
	Zoom, MaxZoom     float64
	WidthKm, HeightKm float64 // ground the view spans; 0 = the whole near side
	Place             string  // the app's own name for where it is looking
	Marked            string  // the place /tp -highlight is pointing out; "" = none
	Flying            bool    // a flight (/tp, a missile's camera) is under way
	Panel             string  // title of the panel open over the globe; "" = none

	World, Affected, Dead int64 // /destruction's readout; zero when untouched
	ReadoutHidden         bool  // /destruction=readout,off: those figures are not on screen

	Data string // the data set /data is showing, in words; "" = none

	Airports string // the airports on screen, in words; "" = that layer is off

	// Flights is the air traffic in words: the sky as a whole, then a
	// line for each tracked flight. Empty when the layer is off and
	// nothing is tracked.
	Flights []string
	// Outbreak is /destruction=virus in words: the whole of it in a
	// line, then what else there is to say. Empty when there is none.
	Outbreak []string
	// Focus is /focus in words: the place, then how it is being looked
	// at. Empty when the globe is on screen.
	Focus []string
}

// Eyes is how the app shows a tool what it sees. Shared by pointer: the
// app is the only writer.
type Eyes struct{ sight Sight }

// Set records what the app sees now.
func (e *Eyes) Set(s Sight) { e.sight = s }

// LookLayers is the read-only view of the layer set /look needs.
type LookLayers interface {
	List() []world.State
}

// LookRuin is the read-only view of /destruction's doings /look needs.
type LookRuin interface {
	Epicentres() []ruin.Epicentre
	Waves() []*ruin.Wave
	Scars() int
	Busy(now time.Time) bool
}

// Look is the /look tool.
type Look struct {
	eyes   *Eyes
	layers LookLayers
	ruin   LookRuin
	now    func() time.Time
}

/**
 * NewLook - Creates the /look tool
 *
 * @param eyes - What the app sees, which the app keeps up to date
 * @param layers - The layer set
 * @param r - What /destruction has done
 * @returns *Look - The tool, reading the real clock
 */
func NewLook(eyes *Eyes, layers LookLayers, r LookRuin) *Look {
	return &Look{eyes: eyes, layers: layers, ruin: r, now: time.Now}
}

// Name, Description, Usage and Examples describe the tool (core.Tool).
func (l *Look) Name() string { return "look" }

func (l *Look) Description() string {
	return "Report what is on screen — where the view is, which layers are on, " +
		"earthquakes and waves on the map — without changing anything. " +
		"For callers that cannot see the screen."
}

func (l *Look) Usage() string { return "/look" }

func (l *Look) Examples() []string { return []string{"/look"} }

// Advice is for an AI agent, the caller /look was built for.
func (l *Look) Advice() []string {
	return []string{
		"Run it before you change anything, and again at the end to check the screen is as you meant to leave it.",
		"It changes nothing and shows nothing on screen: no need to /say that you looked.",
	}
}

// latestShown is how many of the latest earthquakes are listed one by one.
const latestShown = 8

/**
 * Execute - Reports what is on screen, as a panel of "name: value" lines
 *
 * Result.Text is the gist in one line: the view, the layers on and the
 * number of earthquakes.
 *
 * @param args - None are taken
 * @returns core.Result - The outcome line and the effects to apply
 * @returns error - Always nil
 */
func (l *Look) Execute(_ context.Context, args []string) (core.Result, error) {
	if len(args) > 0 {
		return core.Result{Text: "look takes nothing   usage: /look"}, nil
	}
	s, now := l.eyes.sight, l.now()
	var lines, undo []string
	add := func(name, format string, a ...any) {
		lines = append(lines, fmt.Sprintf("%-9s ", name+":")+fmt.Sprintf(format, a...))
	}

	if !s.Ready {
		add("screen", "title screen, the globe turning by itself (a command that changes anything goes to the globe first)")
	}
	span := "the whole near side of the Earth"
	if s.WidthKm > 0 {
		span = fmt.Sprintf("about %s x %s km", thousands(s.WidthKm), thousands(s.HeightKm))
	}
	add("view", "centre %.2f, %.2f   zoom %.1f of %.0f   showing %s", s.Lat, s.Lon, s.Zoom, s.MaxZoom, span)
	if s.Place != "" {
		add("place", "%s", s.Place)
	}

	var on, off []string
	for _, st := range l.layers.List() {
		if !st.On {
			off = append(off, st.ID)
			continue
		}
		name := st.ID
		if v, ok := st.VariantNamed(st.Variant); ok {
			name += " -" + v.Name + " (" + v.Title + ")"
		}
		on = append(on, name)
	}
	add("layers", "on: %s   off: %s", orNone(on), orNone(off))
	if len(on) > 0 {
		undo = append(undo, "/world=off hides every layer")
	}

	if s.Data != "" {
		add("data", "%s", s.Data)
		undo = append(undo, "/data=off takes the data away")
	}

	if s.Airports != "" {
		add("airports", "%s", s.Airports)
	}

	if len(s.Flights) > 0 {
		add("flights", "%s", s.Flights[0])
		for _, line := range s.Flights[1:] {
			lines = append(lines, "            "+line)
		}
		undo = append(undo, "/flight=clear forgets tracked flights")
	}

	if s.Marked != "" {
		add("marked", "%s is outlined in white (goes away when the view moves)", s.Marked)
	}

	marks := l.ruin.Epicentres()
	if len(marks) == 0 {
		add("quakes", "none")
	} else {
		add("quakes", "%d on the map", len(marks))
		first := max(len(marks)-latestShown, 0)
		if first > 0 {
			lines = append(lines, fmt.Sprintf("            (the latest %d)", latestShown))
		}
		for _, e := range marks[first:] {
			where := ""
			if e.Kind != "" {
				where = "   on a " + e.Kind
				if e.Fault != "" {
					where = "   on the " + e.Fault + " " + e.Kind
				}
			}
			lines = append(lines, fmt.Sprintf("            M%.1f at %.2f, %.2f%s   %s", e.Magnitude, e.Lat, e.Lon, where, ago(now, e.Start)))
		}
	}

	var waves []string
	for _, w := range l.ruin.Waves() {
		if w.Over(now) {
			continue
		}
		reach := "crossing the ocean"
		if w.ReachKm > 0 {
			reach = fmt.Sprintf("coasts within %.0f km", w.ReachKm)
		}
		clock := fmt.Sprintf("at T+%.1f h", w.Hours(now))
		if now.Before(w.Start) {
			clock = "about to leave"
		}
		waves = append(waves, fmt.Sprintf("tsunami from %.2f, %.2f %s (%s; an hour passes each second)", w.Lat, w.Lon, clock, reach))
	}
	add("waves", "%s", orNone(waves))

	if scars := l.ruin.Scars(); scars > 0 {
		shown := ""
		if s.ReadoutHidden {
			shown = "   (readout hidden: /destruction=readout,on shows it)"
		}
		add("damage", "scars %d   people in the ruins %s   lost (estimated) %s of %s%s",
			scars, grouped(s.Affected), grouped(s.Dead), grouped(s.World), shown)
	}
	if len(s.Focus) > 0 {
		add("focus", "%s", s.Focus[0])
		for _, line := range s.Focus[1:] {
			lines = append(lines, "            "+line)
		}
	}
	if len(s.Outbreak) > 0 {
		add("outbreak", "%s", s.Outbreak[0])
		for _, line := range s.Outbreak[1:] {
			lines = append(lines, "            "+line)
		}
	}
	if len(marks) > 0 || l.ruin.Scars() > 0 || len(l.ruin.Waves()) > 0 || len(s.Outbreak) > 0 {
		undo = append(undo, "/destruction=reset clears earthquakes, damage, waves and the outbreak")
	}

	var moving []string
	if s.Flying {
		moving = append(moving, "the camera is in flight")
	}
	if l.ruin.Busy(now) {
		moving = append(moving, "a disaster is playing")
	}
	if len(moving) == 0 {
		add("moving", "nothing; the view is at rest")
	} else {
		add("moving", "%s (look again in a few seconds for the settled view)", strings.Join(moving, "; "))
	}
	if s.Panel != "" {
		add("panel", "%q is open over the globe", s.Panel)
	}
	if len(undo) > 0 {
		add("undo", "%s", strings.Join(undo, "   "))
	}

	summary := fmt.Sprintf("view %.2f, %.2f zoom %.1f   layers on: %s   quakes: %d",
		s.Lat, s.Lon, s.Zoom, orNone(on), len(marks))
	return core.Result{
		Text:    summary,
		Effects: []effects.Effect{effects.ShowTextEffect{Title: "What OLLIN Is Showing", Lines: lines}},
	}, nil
}

// orNone joins a list with commas, or says "none" for an empty one.
func orNone(items []string) string {
	if len(items) == 0 {
		return "none"
	}
	return strings.Join(items, ", ")
}

// ago says how long since an instant, or how long until it.
func ago(now, then time.Time) string {
	d := now.Sub(then)
	switch {
	case d < 0:
		return fmt.Sprintf("starts in %.0f s", -d.Seconds())
	case d < 90*time.Second:
		return fmt.Sprintf("%.0f s ago", d.Seconds())
	case d < 90*time.Minute:
		return fmt.Sprintf("%.0f min ago", d.Minutes())
	}
	return fmt.Sprintf("%.0f h ago", d.Hours())
}

// thousands rounds a distance to two figures and groups its digits.
func thousands(km float64) string {
	step := 1.0
	for km/step >= 100 {
		step *= 10
	}
	return grouped(int64(km/step+0.5) * int64(step))
}

// grouped writes a count with a comma every three digits.
func grouped(n int64) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
