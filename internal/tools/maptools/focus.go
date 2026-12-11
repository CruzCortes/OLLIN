// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Focus Tool
//
// /focus leaves the globe for a close view of one place: its ground seen
// from the air at an angle, as a landscape of lines, with layers of data
// over it (see res/docs/commands/focus.txt).
//
//   /focus=denver,colorado,usa     a city
//   /focus=colorado,usa            a state
//   /focus=usa                     a country
//   /focus=zurich,switzerland      a city in a country
//   /focus=bayern,germany          a state or province of one
//   /focus=here                    wherever the globe is looking
//   /focus=40.7,-74.0              a position
//   /focus=off                     back to the globe
//
// A place is written smallest part first (city, state, country), the way
// an address is; /tp writes it the other way round because it has no
// cities. The country may be left off.
//
// Flags, with a place or alone (alone, they change the view that is
// open):
//
//   -hide=<a>.<b>     turn parts of the view off
//   -show=<a>.<b>     turn them back on
//   -track            the tracker on (-track=off: off)
//   -span=<km>        how much ground crosses the screen (12 is the closest)
//   -heading=<deg>    which way the camera faces, clockwise from north
//   -tilt=<deg>       how far down it looks (14 low, 80 nearly straight down)
//
// The ground is there for the whole world: the United States at full
// detail, everywhere else at half of it. A state of the United States,
// Canada or Mexico may be named with no country; so may any other whose
// name only one state in the world has.

package maptools

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/CruzCortes/OLLIN/internal/geo"
	"github.com/CruzCortes/OLLIN/internal/tools/core"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
)

// Cities finds a city by name, inside a state or a country when one is
// given, and a state by its whole name when no country was.
type Cities interface {
	City(name string, in *geo.Feature) (lat, lon float64, label string, ok bool)
	State(name string) (geo.Feature, bool)
}

// Ground says where there is terrain for the focus view.
type Ground interface {
	Covers(lat, lon float64) bool
}

// focusHomes are the countries whose states are looked in first when a
// state is named with no country, and go before a country of the same
// name (Georgia). The first, the United States, opens on a fixed view of
// its own rather than one framed from its outline (see place).
var focusHomes = []string{"usa", "canada", "mexico"}

// The camera's limits, as the view keeps them (internal/ui/iso).
const (
	focusSpanLow, focusSpanTop = 12.0, 5200.0 // km across
	focusTiltLow, focusTiltTop = 14.0, 80.0   // degrees looking down
)

// What /focus says of a position with no terrain, and how much ground it
// opens on.
const (
	focusNoData = "No close-up data for that position."

	citySpanKm  = 90.0   // km across when the view opens on a city or a position
	countrySpan = 4600.0 // the most km across a country opens at
	stateMargin = 1.15   // room left round a state, as a share of its size
)

// Focus is the /focus tool.
type Focus struct {
	gaz    Gazetteer
	cities Cities
	ground Ground
}

/**
 * NewFocus - Creates the /focus tool
 *
 * @param g - Finds countries and states
 * @param c - Finds cities, and states named with no country
 * @param ground - Says where there is terrain to show
 * @returns *Focus - The tool
 */
func NewFocus(g Gazetteer, c Cities, ground Ground) *Focus {
	return &Focus{gaz: g, cities: c, ground: ground}
}

// Name, Description, Usage and Examples describe the tool (core.Tool).
func (t *Focus) Name() string { return "focus" }

func (t *Focus) Description() string {
	return "Leave the globe for a close view of one place, anywhere in the world: the ground from the air, as lines, with layers of data over it. /focus=off returns to the globe."
}

func (t *Focus) Usage() string {
	return "/focus=<city>,<state>,<country> | <city>,<country> | <state>,<country> | <country> | here | <lat>,<lon> | off   [-hide=<a>.<b>] [-show=<a>.<b>] [-track[=off]] [-span=<km>] [-heading=<deg>] [-tilt=<deg>]"
}

func (t *Focus) Examples() []string {
	return []string{
		"/focus=denver,colorado,usa", "/focus=colorado,usa", "/focus=usa", "/focus=british columbia,canada", "/focus=nepal", "/focus=zurich,switzerland", "/focus=bayern,germany", "/focus=here",
		"/focus=seattle,washington -track", "/focus -hide=labels.lattice", "/focus -hide=shading", "/focus=new york,new york,usa -span=25 -tilt=50", "/focus -span=12 -heading=30", "/focus=off",
	}
}

// Advice is for an AI agent showing someone a place close up.
func (t *Focus) Advice() []string {
	return []string{
		"Use /focus for \"show me the mountains around X\" or \"what does X look like\"; use /tp to show where something is on the globe.",
		"The ground is real (NOAA ETOPO 2022: about 1.8 km a cell in the United States, 3.7 km everywhere else), drawn taller than life so it reads. Peak heights are a cell's average, lower than the summit. Say so if heights matter.",
		"There is ground for the whole world. Name a place as city,state,country, city,country, state,country or country; the cities known are the ones with an airline airport, so for anywhere else give the state or a position (/focus=<lat>,<lon>). The view has no buildings, county lines or bases; do not promise them.",
		"/look says what the view holds: the place, the span, the layers on, how many things the tracker has.",
		"Set the camera with -span=<km> (12 to 5200; a city opens at 90, so use -span=12..40 to show a harbour, an island, a canyon), -heading=<deg> and -tilt=<deg> (14 to 80); with a place they say how to arrive, alone they change the view as it is. Come in close when the subject is small.",
		"To tour several places, send /focus=<place> for each in one `ollin play`: from inside the close view it fast-travels (the camera turns to face the place, a portal of diamonds opens and tips onto the new floor, rings run out over the ground), and each journey ends before the next line runs.",
		"/data works here too: open the view on the place (with -span to frame it), then /data=<file> draws the set over the ground, time steps and all. Leave with /focus=off before any command that needs the globe (/tp, /world, /destruction).",
	}
}

/**
 * Execute - Opens, changes or leaves the focus view
 *
 * The flags are read first, then what was asked for: nothing (the flags
 * change the view that is open), off, here, a position, or a place by
 * name.
 *
 * @param args - The place, smallest part first, and any flags
 * @returns core.Result - The outcome line and the effects to apply
 * @returns error - Always nil
 */
func (t *Focus) Execute(_ context.Context, args []string) (core.Result, error) {
	args, flags := core.SplitFlags(args)
	args = mendFlags(args, flags)
	if bad := flags.Unknown("hide", "show", "track", "span", "heading", "tilt"); bad != "" {
		return core.Result{Text: "unknown flag: " + bad + "   usage: " + t.Usage()}, nil
	}
	ef := effects.FocusEffect{Show: names(flags["show"]), Hide: names(flags["hide"])}
	if flags.Has("track") {
		switch v := strings.ToLower(flags["track"]); v {
		case "", "on":
			ef.Track = "on"
		case "off":
			ef.Track = "off"
		default:
			return core.Result{Text: "-track is on or off, not " + v}, nil
		}
	}
	// The camera: how much ground across, which way, how far down.
	span := 0.0
	for _, f := range []struct {
		name     string
		low, top float64
		to       *float64
		given    *bool
	}{
		{"span", focusSpanLow, focusSpanTop, &span, nil},
		{"heading", -360, 360, &ef.Heading, &ef.HasHeading},
		{"tilt", focusTiltLow, focusTiltTop, &ef.Tilt, &ef.HasTilt},
	} {
		if !flags.Has(f.name) {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(flags[f.name]), 64)
		if err != nil || math.IsNaN(v) || v < f.low || v > f.top {
			return core.Result{Text: fmt.Sprintf("-%s is a number from %g to %g", f.name, f.low, f.top)}, nil
		}
		*f.to = v
		if f.given != nil {
			*f.given = true
		}
	}

	if len(args) == 0 {
		ef.SpanKm = span
		if len(flags) == 0 {
			return core.Result{Text: "usage: " + t.Usage()}, nil
		}
		return core.Result{Text: "Focus", Effects: []effects.Effect{ef}}, nil
	}
	switch first := strings.ToLower(strings.TrimSpace(args[0])); {
	case len(args) == 1 && first == "off":
		return core.Result{Text: "Focus OFF", Effects: []effects.Effect{effects.FocusEffect{Off: true}}}, nil
	case len(args) == 1 && first == "here":
		ef.Move, ef.Here, ef.SpanKm = true, true, span
		return core.Result{Text: "Focus → here", Effects: []effects.Effect{ef}}, nil
	}

	// A position?
	if len(args) == 2 {
		lat, errA := strconv.ParseFloat(strings.TrimSpace(args[0]), 64)
		lon, errB := strconv.ParseFloat(strings.TrimSpace(args[1]), 64)
		if errA == nil && errB == nil {
			if math.IsNaN(lat) || math.IsNaN(lon) || math.Abs(lat) > 90 || math.Abs(lon) > 180 {
				return core.Result{Text: "not a position: " + strings.Join(args, ", ")}, nil
			}
			if !t.ground.Covers(lat, lon) {
				return core.Result{Text: focusNoData}, nil
			}
			ef.Move, ef.Lat, ef.Lon, ef.SpanKm, ef.Label = true, lat, lon, citySpanKm, strings.Join(args, ", ")
			if span > 0 {
				ef.SpanKm = span
			}
			return core.Result{Text: "Focus → " + ef.Label, Effects: []effects.Effect{ef}}, nil
		}
	}

	place, text := t.place(args)
	if text != "" {
		return core.Result{Text: text}, nil
	}
	ef.Move, ef.Lat, ef.Lon, ef.SpanKm, ef.Label = true, place.lat, place.lon, place.span, place.label
	if span > 0 {
		ef.SpanKm = span
	}
	return core.Result{Text: "Focus → " + place.label, Effects: []effects.Effect{ef}}, nil
}

/**
 * mendFlags - Gives a flag back the value the command grammar took from it
 *
 * "/focus -hide=labels" has no "=" after the command's name, so the first
 * one it has is read as the command's: the tool is handed -hide with no
 * value and "labels" as if it were a place. A flag that must have a value
 * and has none, beside a single argument, is that case; so is a bare
 * -track beside "on" or "off".
 *
 * @param args - The arguments, flags taken out
 * @param flags - The flags; the mended one is given its value here
 * @returns []string - The arguments left: none when one was a flag's value
 */
func mendFlags(args []string, flags core.Flags) []string {
	if len(args) != 1 {
		return args
	}
	for _, name := range []string{"hide", "show", "span", "heading", "tilt"} {
		if v, given := flags[name]; given && v == "" {
			flags[name] = strings.TrimSpace(args[0])
			return nil
		}
	}
	if v, given := flags["track"]; given && v == "" {
		if a := strings.ToLower(strings.TrimSpace(args[0])); a == "on" || a == "off" {
			flags["track"] = a
			return nil
		}
	}
	return args
}

// found is a place /focus can go to.
type found struct {
	lat, lon, span float64
	label          string
}

/**
 * place - Finds a place written smallest part first
 *
 * A country at the end is taken off first; what is left is a state, a
 * city, or a city and its state. A lone name is tried as a state before
 * it is tried as a city.
 *
 * @param args - City, state and country, of which any one may stand alone
 * @returns found - The place and how much ground to show
 * @returns string - What to tell the user when it is not found; else ""
 */
func (t *Focus) place(args []string) (found, string) {
	parts := make([]string, len(args))
	for i, a := range args {
		parts[i] = strings.TrimSpace(a)
	}
	// A country at the end, unless it is a state of one of the home
	// countries (Georgia).
	last := parts[len(parts)-1]
	var in *geo.Feature // the country named, if one was
	if _, isState := t.homeState(last); !isState {
		if c, ok := t.country(last); ok {
			in, parts = &c, parts[:len(parts)-1]
		}
	}
	switch len(parts) {
	case 0:
		if t.home(*in) == focusHomes[0] {
			return found{lat: 39.5, lon: -98.35, span: countrySpan, label: "United States"}, ""
		}
		v := stateView(*in)
		v.span = math.Min(v.span, countrySpan)
		return v, ""
	case 1:
		if s, ok := t.state(parts[0], in); ok {
			return stateView(s), ""
		}
		if lat, lon, label, ok := t.cities.City(parts[0], in); ok {
			return found{lat, lon, citySpanKm, label}, ""
		}
		if in != nil {
			return found{}, "no state or city called " + parts[0] + " in " + in.Name + " that /focus knows (it knows the cities with an airline airport). Try /focus=" + strings.ToLower(in.Name) + " or a position: /focus=<lat>,<lon>"
		}
	case 2:
		s, ok := t.state(parts[1], in)
		if !ok {
			return found{}, "unknown state: " + parts[1]
		}
		if lat, lon, label, ok := t.cities.City(parts[0], &s); ok {
			return found{lat, lon, citySpanKm, label}, ""
		}
		return found{}, "no city called " + parts[0] + " in " + s.Name + " that /focus knows (it knows the ones with an airline airport). Try /focus=" + strings.ToLower(s.Name) + " or a position: /focus=<lat>,<lon>"
	}
	return found{}, "unknown place: " + strings.Join(args, ", ") + "   (city,state,country, city,country, state,country or country)"
}

/**
 * country - Finds a country named in full
 *
 * The gazetteer also matches the start of a name ("den" finds Denmark),
 * which would turn the start of a city's or a state's name into a
 * country. Here a country counts only by its whole name, its code, or
 * another name for it. Another name is recognised by not being the start
 * of the country's own.
 *
 * @param name - The name as written
 * @returns geo.Feature - The country
 * @returns bool - False when name is not a country written in full
 */
func (t *Focus) country(name string) (geo.Feature, bool) {
	c, ok := t.gaz.Find([]string{name})
	if !ok {
		return geo.Feature{}, false
	}
	whole := strings.EqualFold(c.Name, name) || strings.EqualFold(c.ID, name)
	// Found, and not by how its name starts: by another name for it.
	alias := !strings.HasPrefix(strings.ToLower(c.Name), strings.ToLower(name))
	return c, whole || alias
}

// home is which of the home countries c is, or "".
func (t *Focus) home(c geo.Feature) string {
	for _, h := range focusHomes {
		if f, ok := t.gaz.Find([]string{h}); ok && f.ID == c.ID {
			return h
		}
	}
	return ""
}

/**
 * state - Finds a state or province by its whole name or code
 *
 * @param name - The name as written
 * @param in - The country it is in; nil looks in the home countries, then
 *             for the one state in the world with that name
 * @returns geo.Feature - The state
 * @returns bool - False when there is none
 */
func (t *Focus) state(name string, in *geo.Feature) (geo.Feature, bool) {
	whole := func(country string) (geo.Feature, bool) {
		s, ok := t.gaz.Find([]string{country, name})
		return s, ok && (strings.EqualFold(s.Name, name) || strings.EqualFold(s.ID, name))
	}
	if in != nil {
		return whole(in.Name)
	}
	if s, ok := t.homeState(name); ok {
		return s, true
	}
	return t.cities.State(name)
}

// homeState finds a state of one of the home countries by its whole name
// or code.
func (t *Focus) homeState(name string) (geo.Feature, bool) {
	for _, h := range focusHomes {
		s, ok := t.gaz.Find([]string{h, name})
		if ok && (strings.EqualFold(s.Name, name) || strings.EqualFold(s.ID, name)) {
			return s, true
		}
	}
	return geo.Feature{}, false
}

/**
 * stateView - Frames a whole state or country
 *
 * @param s - The state or country
 * @returns found - Its centre, its name, and a span that takes in its
 *                  bounding box with a margin
 */
func stateView(s geo.Feature) found {
	lat := s.Centroid[1]
	wide := (s.BBox[2] - s.BBox[0]) * math.Cos(lat*math.Pi/180) * 111.2
	tall := (s.BBox[3] - s.BBox[1]) * 111.2
	// A state that crosses the date line (Alaska) has a box round the
	// whole world: frame it by its height instead.
	if s.BBox[2]-s.BBox[0] > 180 {
		wide = tall
	}
	// The view is wider than it is deep, and the far ground is small.
	span := math.Max(wide, tall*1.6) * stateMargin
	return found{lat: lat, lon: s.Centroid[0], span: span, label: s.Name}
}

// names splits a flag's value into lowercased names, at dots, plus signs
// or spaces ("labels.lattice").
func names(v string) []string {
	return strings.FieldsFunc(strings.ToLower(v), func(r rune) bool { return r == '.' || r == '+' || r == ' ' })
}
