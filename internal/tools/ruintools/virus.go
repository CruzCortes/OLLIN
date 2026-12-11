// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Destruction Tool: The Virus
//
// /destruction=virus — a make-believe disease.
//
//   /destruction=virus                  start one where the view is centred
//   /destruction=virus,china            in the most peopled part of a
//                                       country or state
//   /destruction=virus,40.7,-74.0       at a latitude and longitude
//   ... -r0=6                           how many each case infects (1.1-18;
//                                       usually 3)
//   ... -lethal=5                       percent who die of it (0-90;
//                                       usually 1)
//   ... -speed=normal|fast|sf90         how fast its time runs: six hours,
//                                       a day (usual) or four days a second
//   /destruction=virus -speed=sf90      only change the speed of the one
//                                       running
//
// A second virus while one is running starts the same disease in another
// place. /destruction=reset ends it.
//
// The tool checks what was typed and says what will be done; the
// outbreak itself is the app's (internal/world/outbreak), which is asked
// through an effects.OutbreakEffect.

package ruintools

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/CruzCortes/OLLIN/internal/tools/core"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
	"github.com/CruzCortes/OLLIN/internal/world/outbreak"
)

// The flags of a virus.
const (
	flagR0     = "r0"     // virus: how many each case infects
	flagLethal = "lethal" // virus: percent who die of it
	flagSpeed  = "speed"  // virus: normal, fast, sf90
)

// virusUsage is the virus's part of the tool's usage, for its own mistakes.
const virusUsage = "/destruction=virus[,<where>] [-r0=<1.1-18>] [-lethal=<percent>] [-speed=normal|fast|sf90]"

/**
 * virus - Asks for an outbreak, or for a change to the one running
 *
 * With a speed and nothing else, only the speed of the outbreak running
 * changes. The app adds to the reply what came of it: the disease and
 * speed in force, and where it began.
 *
 * @param where - Nothing or "here", a country and state, or a position
 * @param flags - -r0, -lethal, -speed
 * @returns core.Result - Where it starts, or what is wrong
 */
func (d *Destruction) virus(where []string, flags core.Flags) core.Result {
	if bad := flags.Unknown(flagR0, flagLethal, flagSpeed); bad != "" {
		return core.Result{Text: "unknown flag: " + bad + "   usage: " + virusUsage}
	}
	ef := effects.OutbreakEffect{Op: effects.OutbreakStart}
	if flags.Has(flagR0) {
		r0, err := strconv.ParseFloat(flags[flagR0], 64)
		if err != nil || !(r0 >= outbreak.MinR0 && r0 <= outbreak.MaxR0) {
			return core.Result{Text: fmt.Sprintf("-r0 wants a number from %g to %d: how many people each case infects", outbreak.MinR0, outbreak.MaxR0)}
		}
		ef.R0, ef.Strain = r0, true
	}
	if flags.Has(flagLethal) {
		percent, err := strconv.ParseFloat(strings.TrimSuffix(flags[flagLethal], "%"), 64)
		if err != nil || !(percent >= 0 && percent <= outbreak.MaxLethal*100) {
			return core.Result{Text: fmt.Sprintf("-lethal wants a percent from 0 to %g: how many of those who catch it die", outbreak.MaxLethal*100)}
		}
		ef.Lethal, ef.LethalSet, ef.Strain = percent/100, true, true
	}
	if flags.Has(flagSpeed) {
		s, ok := outbreak.SpeedNamed(flags[flagSpeed])
		switch {
		case flags[flagSpeed] == "":
			return core.Result{Text: "-speed wants one of: normal, fast, sf90"}
		case !ok:
			return core.Result{Text: "unknown speed: " + flags[flagSpeed] + " (there are: normal, fast, sf90)"}
		}
		ef.Speed = s.Name
	}

	// Only a speed: the outbreak that is running, faster or slower.
	if len(where) == 0 && flags.Has(flagSpeed) && !ef.Strain {
		ef.Op = effects.OutbreakSpeed
		return core.Result{Text: "Virus", Effects: []effects.Effect{ef}}
	}

	target := "here"
	switch {
	case len(where) == 0 || (len(where) == 1 && isHere(where[0])):
		ef.Here = true
	default:
		lat, lon, label, ok := d.place(where)
		if !ok {
			return core.Result{Text: "unknown place: " + strings.Join(where, ", ")}
		}
		ef.Lat, ef.Lon, ef.Label = lat, lon, label
		target = label
		// A named place is passed on as written: the app seeds it where
		// most of its people live, not at its centre.
		if _, named := d.gaz.Find(where); named && !twoNumbers(where) {
			ef.Place = where
		}
	}
	return core.Result{Text: "Virus → " + target, Effects: []effects.Effect{ef}}
}

// twoNumbers reports whether the words are a latitude and a longitude.
func twoNumbers(where []string) bool {
	if len(where) != 2 {
		return false
	}
	_, errA := strconv.ParseFloat(where[0], 64)
	_, errB := strconv.ParseFloat(where[1], 64)
	return errA == nil && errB == nil
}
