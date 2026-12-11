// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Destruction Tool
//
// /destruction — make-believe disasters, for the fun of watching them:
//
//   /destruction=quake                      an earthquake where you are looking
//   /destruction=quake,here -mag=6          the same, magnitude 6
//   /destruction=quake,mexico,oaxaca        at a country or state (the globe
//                                           flies there first)
//   /destruction=quake,17.0,-96.7 -mag=8    at a latitude and longitude
//   /destruction=nuke,france                a missile from where you are
//                                           looking to France
//   /destruction=nuke,france -from=usa.arizona -size=huge
//                                           launched from Arizona, the
//                                           largest size
//   /destruction=virus,china                a disease that starts in China
//                                           (see virus.go)
//   /destruction=readout,off                hide the population figures
//   /destruction=reset                      put the world back as it was
//
// The first argument is the KIND of disaster; the rest say where. One
// command for all of them: a new disaster is a new kind, never a new
// command. Flags tune it: for an earthquake -mag, -after (seconds until it
// starts) and -stay (the view does not fly there); for a nuke -from and
// -size; for a virus -r0, -lethal and -speed.
//
// The tool only decides what was asked for. The earthquake itself — the
// shaking, the rings, the lights going out and staying out — belongs to
// internal/world/ruin and the TUI, reached through effects.
//
// ruintools is the domain folder for tools that wreck the world.

package ruintools

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/CruzCortes/OLLIN/internal/geo"
	"github.com/CruzCortes/OLLIN/internal/tools/core"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
	"github.com/CruzCortes/OLLIN/internal/world/ruin"
)

// Gazetteer resolves place-name parts (country[, state]) to a feature.
// geocode.Locator implements this.
type Gazetteer interface {
	Find(parts []string) (geo.Feature, bool)
}

// The first argument: three kinds of disaster, and the two words that are
// not a disaster (reset and readout).
const (
	kindQuake = "quake"
	kindNuke  = "nuke"
	kindVirus = "virus"
	kindReset = "reset"
	// kindReadout shows or hides the population readout.
	kindReadout = "readout"
)

// maxAfter is the longest an earthquake may be put off, in seconds.
const maxAfter = 3600

// The flags of an earthquake and of a nuke (a virus's are in virus.go).
const (
	flagMagnitude = "mag"   // quake: how strong
	flagStay      = "stay"  // quake: do not move the view
	flagAfter     = "after" // quake: seconds from now until it starts
	flagFrom      = "from"  // nuke: launch site (country[.state], lat:lon, here)
	flagSize      = "size"  // nuke: small, medium, big, huge
)

// The view an earthquake is watched from: its rings fill most of it.
const (
	watchK       = 60.0 // zoom = watchK / degrees the rings run
	watchMinZoom = 1.0
	watchMaxZoom = 20.0
)

// Destruction is the /destruction tool.
type Destruction struct {
	gaz Gazetteer
}

// NewDestruction creates the /destruction tool backed by a gazetteer.
func NewDestruction(g Gazetteer) *Destruction {
	return &Destruction{gaz: g}
}

// Name, Description, Usage and Examples describe the tool (core.Tool).
func (d *Destruction) Name() string { return "destruction" }

func (d *Destruction) Description() string {
	return "Make-believe disasters. quake shakes a place and puts its lights out; nuke flies a missile to a place (from where you are looking, or -from another) and blows it up; virus starts a disease that spreads through the world's people, by land and on the flights; reset puts the world back. A place is here, a country or state, or a latitude and longitude."
}

func (d *Destruction) Usage() string {
	return "/destruction=quake[,<where>] [-mag=<1-10>] [-stay] [-after=<seconds>]   |   /destruction=nuke[,<where>] [-from=<country>[.<state>]] [-size=" +
		strings.Join(ruin.YieldNames(), "|") + "]   |   /destruction=virus[,<where>] [-r0=<1.1-18>] [-lethal=<percent>] [-speed=normal|fast|sf90]   |   /destruction=readout,on|off   |   /destruction=reset   (<where>: here, <country>[,<state>] or <lat>,<lon>)"
}

// Advice is for an AI agent using this to show real events.
func (d *Destruction) Advice() []string {
	return []string{
		"Say what you are about to show before it, and sum up after it (/say). An earthquake nobody explained is just a shaking screen.",
		"Everything this draws is make-believe: the damage, the waves, the toll. To show REAL earthquakes, first /destruction=readout,off, give positions as <lat>,<lon> with the real -mag, and say that the marks are real and the damage is not.",
		"One at a time, in the order they happened, inside a `ollin play`: the view flies to each and the next waits for the ground to be still. This is what looks best.",
		"-stay and -after are for many small events in one region the view already frames; they are less striking.",
		"Turn /world=faults,on first: an earthquake breaks along the nearest fault, and the reply names it.",
		"It ignores depth. A deep earthquake (over ~100 km) makes no real tsunami even if OLLIN draws one; say so.",
		"virus runs for months of its own time (a day a second by default) and keeps running whatever is on screen: start it, /say what to watch for, and come back with /look, which gives the day, the counts, the worst-hit countries and the order it reached them. /world=flights -tracked or /flight=ledger show the travel it rides on.",
		"/destruction=reset clears earthquakes, strikes, damage, waves and the outbreak. Do not reset what the person put there unless they asked.",
	}
}

func (d *Destruction) Examples() []string {
	return []string{
		"/destruction=quake",
		"/destruction=quake,here -mag=6",
		"/destruction=quake,mexico,oaxaca -mag=7.5",
		"/destruction=quake,17.0,-96.7 -mag=8",
		"/destruction=quake,17.0,-96.7 -mag=5 -stay",
		"/destruction=quake,16.2,-95.1 -mag=4.6 -after=3",
		"/destruction=readout,off",
		"/destruction=nuke,france",
		"/destruction=nuke,france -from=usa.arizona -size=huge",
		"/destruction=nuke,here -size=small",
		"/destruction=virus,china",
		"/destruction=virus,here -r0=6 -lethal=5",
		"/destruction=virus,40.7,-74.0 -speed=sf90",
		"/destruction=virus -speed=normal",
		"/destruction=reset",
	}
}

/**
 * Execute - Starts a disaster, switches the readout, or undoes everything
 *
 * The first argument is the kind; each kind reads the rest for itself.
 *
 * @param args - The kind of disaster, where, and any flags
 * @returns core.Result - The outcome line and the effects to apply
 * @returns error - Always nil
 */
func (d *Destruction) Execute(_ context.Context, args []string) (core.Result, error) {
	args, flags := core.SplitFlags(args)
	if len(args) == 0 {
		return core.Result{Text: "usage: " + d.Usage()}, nil
	}

	switch kind := strings.ToLower(args[0]); kind {
	case kindReset:
		if bad := flags.Unknown(); bad != "" || len(args) > 1 {
			return core.Result{Text: "reset takes nothing else   usage: /destruction=reset"}, nil
		}
		return core.Result{
			Text:    "The world is as it was",
			Effects: []effects.Effect{effects.RestoreEffect{}},
		}, nil
	case kindReadout:
		if bad := flags.Unknown(); bad != "" || len(args) != 2 {
			return core.Result{Text: "usage: /destruction=readout,on|off"}, nil
		}
		switch strings.ToLower(args[1]) {
		case "on":
			return core.Result{Text: "Population readout ON", Effects: []effects.Effect{effects.ReadoutEffect{On: true}}}, nil
		case "off":
			return core.Result{Text: "Population readout OFF", Effects: []effects.Effect{effects.ReadoutEffect{}}}, nil
		}
		return core.Result{Text: "unknown state: " + args[1] + " (use on or off)"}, nil
	case kindQuake, "earthquake":
		return d.quake(args[1:], flags), nil
	case kindNuke:
		return d.nuke(args[1:], flags), nil
	case kindVirus, "outbreak", "plague", "pandemic":
		return d.virus(args[1:], flags), nil
	default:
		return core.Result{Text: "unknown disaster: " + args[0] + " (available: quake, nuke, virus, readout, reset)"}, nil
	}
}

/**
 * quake - Asks for an earthquake
 *
 * At a named place or a position the view flies there first, zoomed so
 * the rings fill it. Here, or with -stay or -after, the view does not
 * move.
 *
 * @param where - Nothing or "here", a country and state, or a position
 * @param flags - -mag, -stay, -after
 * @returns core.Result - What will shake and where, or what is wrong
 */
func (d *Destruction) quake(where []string, flags core.Flags) core.Result {
	if bad := flags.Unknown(flagMagnitude, flagStay, flagAfter); bad != "" {
		return core.Result{Text: "unknown flag: " + bad + "   usage: " + d.Usage()}
	}
	if flags[flagStay] != "" {
		return core.Result{Text: "-stay takes no value"}
	}

	// A list of earthquakes is given all at once, each to start after its
	// own wait; the view cannot fly to every one of them, so one that
	// waits stays.
	var after time.Duration
	when := ""
	if flags.Has(flagAfter) {
		s, err := strconv.ParseFloat(flags[flagAfter], 64)
		if err != nil || math.IsNaN(s) || s < 0 || s > maxAfter {
			return core.Result{Text: fmt.Sprintf("-after wants seconds from 0 to %d, e.g. -after=2.5", maxAfter)}
		}
		after = time.Duration(s * float64(time.Second))
		if s > 0 {
			when = fmt.Sprintf("   in %g s", s)
		}
	}
	stay := flags.Has(flagStay) || flags.Has(flagAfter)

	magnitude := ruin.DefaultMagnitude
	if flags.Has(flagMagnitude) {
		m, err := strconv.ParseFloat(flags[flagMagnitude], 64)
		if err != nil || math.IsNaN(m) || m < ruin.MinMagnitude || m > ruin.MaxMagnitude {
			return core.Result{Text: fmt.Sprintf("-mag wants a number from %g to %g, e.g. -mag=7.5",
				ruin.MinMagnitude, ruin.MaxMagnitude)}
		}
		magnitude = m
	}
	title := fmt.Sprintf("M%.1f earthquake", magnitude)

	// Here: no flight, the view stays as the user has it.
	if len(where) == 0 || (len(where) == 1 && isHere(where[0])) {
		return core.Result{
			Text:    title + " → here" + when,
			Effects: []effects.Effect{effects.QuakeEffect{Here: true, Magnitude: magnitude, Stay: true, After: after}},
		}
	}

	lat, lon, label, ok := d.place(where)
	if !ok {
		return core.Result{Text: "unknown place: " + strings.Join(where, ", ")}
	}

	if stay {
		return core.Result{
			Text: title + " → " + label + when,
			Effects: []effects.Effect{
				effects.QuakeEffect{Lat: lat, Lon: lon, Magnitude: magnitude, Label: label, Stay: true, After: after},
			},
		}
	}

	// Fly there and watch from far enough back to see the waves run.
	feltDeg := ruin.FeltKm(magnitude) / 111.0
	zoom := math.Min(math.Max(watchK/feltDeg, watchMinZoom), watchMaxZoom)
	return core.Result{
		Text: title + " → " + label,
		Effects: []effects.Effect{
			effects.TeleportEffect{Lat: lat, Lon: lon, Zoom: zoom, Label: label},
			effects.QuakeEffect{Lat: lat, Lon: lon, Magnitude: magnitude, Label: label},
		},
	}
}

/**
 * nuke - Asks for a missile strike
 * @param where - The target: nothing or "here", a country and state, or
 *                a position
 * @param flags - -from (the launch site) and -size
 * @returns core.Result - The size, target and launch site, or what is
 *                        wrong
 */
func (d *Destruction) nuke(where []string, flags core.Flags) core.Result {
	if bad := flags.Unknown(flagFrom, flagSize); bad != "" {
		return core.Result{Text: "unknown flag: " + bad + "   usage: " + d.Usage()}
	}

	size := ruin.DefaultYield
	if flags.Has(flagSize) {
		size = flags[flagSize]
	}
	size, km, ok := ruin.Yield(size)
	if !ok {
		return core.Result{Text: "-size wants one of: " + strings.Join(ruin.YieldNames(), ", ")}
	}
	ef := effects.StrikeEffect{Km: km, FromHere: true}

	// The target.
	target := "here"
	if len(where) == 0 || (len(where) == 1 && isHere(where[0])) {
		ef.Here = true
	} else {
		lat, lon, label, ok := d.place(where)
		if !ok {
			return core.Result{Text: "unknown place: " + strings.Join(where, ", ")}
		}
		ef.Lat, ef.Lon, ef.Label = lat, lon, label
		target = label
	}

	// The launch site: commas separate arguments, so inside a flag a
	// place's parts are joined by dots and a position's by a colon.
	text := "Nuke (" + size + ") → " + target
	if from := flags[flagFrom]; flags.Has(flagFrom) && !isHere(from) {
		sep := "."
		if strings.Contains(from, ":") {
			sep = ":"
		}
		lat, lon, label, ok := d.place(strings.Split(from, sep))
		if !ok {
			return core.Result{Text: "unknown launch site: " + from + "   (-from=usa.arizona, -from=33.4:-112.1 or -from=here)"}
		}
		ef.FromHere, ef.FromLat, ef.FromLon, ef.FromLabel = false, lat, lon, label
		text += "   from " + label
	}

	return core.Result{Text: text, Effects: []effects.Effect{ef}}
}

// isHere reports whether a word means the centre of the view.
func isHere(s string) bool {
	switch strings.ToLower(s) {
	case "here", "current":
		return true
	}
	return false
}

/**
 * place - Finds where a disaster strikes
 *
 * Two numbers are a latitude and a longitude; anything else is a country
 * or state for the gazetteer.
 *
 * @param where - The place, as written
 * @returns lat, lon - Degrees
 * @returns label - The place in words ("Oaxaca, Mexico", "17.0°N 96.7°W")
 * @returns ok - False for a place nobody knows or a position off the Earth
 */
func (d *Destruction) place(where []string) (lat, lon float64, label string, ok bool) {
	if len(where) == 2 {
		la, errA := strconv.ParseFloat(where[0], 64)
		lo, errO := strconv.ParseFloat(where[1], 64)
		if errA == nil && errO == nil {
			if !(math.Abs(la) <= 90 && math.Abs(lo) <= 180) { // also not NaN
				return 0, 0, "", false
			}
			return la, lo, coord(la, lo), true
		}
	}
	f, found := d.gaz.Find(where)
	if !found {
		return 0, 0, "", false
	}
	label = f.Name
	if f.Parent != "" {
		label = f.Name + ", " + f.Parent
	}
	return f.Centroid[1], f.Centroid[0], label, true
}

// coord formats a position the way people write one: 17.0°N 96.7°W.
func coord(lat, lon float64) string {
	ns, ew := "N", "E"
	if lat < 0 {
		ns = "S"
	}
	if lon < 0 {
		ew = "W"
	}
	return fmt.Sprintf("%.1f°%s %.1f°%s", math.Abs(lat), ns, math.Abs(lon), ew)
}
