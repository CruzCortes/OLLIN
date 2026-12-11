// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Flight Clock
//
// The time flights fly by. A real flight takes hours; watched at that
// speed a globe of airliners stands still. So the simulated world has a
// clock of its own that can run faster than the wall clock, at one of
// three paces (the same three names /data plays at):
//
//     normal   a minute a second      one airport's comings and goings
//     fast     ten minutes a second   the default: an ocean in under a minute
//     sf90     an hour a second       a whole day of the world in 24 s
//
// Changing the pace never jumps the time: the clock carries on from the
// moment it had reached.

package aviation

import (
	"strings"
	"time"
)

// Pace is how fast flight time runs.
type Pace struct {
	Name string
	Rate float64 // seconds of flight time for each real second
	Says string  // the rate in words, for status lines
}

// The paces, slowest first. PaceFast is the default.
var (
	PaceNormal = Pace{"normal", 60, "a minute a second"}
	PaceFast   = Pace{"fast", 600, "ten minutes a second"}
	PaceSF90   = Pace{"sf90", 3600, "an hour a second"}

	// paceReal is for a source that reports the real world.
	paceReal = Pace{"real", 1, "real time"}
)

// Paces lists the paces that can be asked for.
func Paces() []Pace { return []Pace{PaceNormal, PaceFast, PaceSF90} }

// PaceNamed finds a pace by name, in any case.
func PaceNamed(name string) (Pace, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, p := range Paces() {
		if p.Name == name {
			return p, true
		}
	}
	return Pace{}, false
}

// clock turns wall-clock time into flight time.
type clock struct {
	pace   Pace
	anchor time.Time // a wall-clock instant...
	base   time.Time // ...and the flight time it stood for
}

// newClock starts flight time at a wall-clock instant, running at a pace.
func newClock(start time.Time, p Pace) clock {
	return clock{pace: p, anchor: start, base: start}
}

// at is the flight time at a wall-clock instant.
func (c *clock) at(real time.Time) time.Time {
	return c.base.Add(time.Duration(float64(real.Sub(c.anchor)) * c.pace.Rate))
}

// setPace changes how fast time runs from a wall-clock instant on.
func (c *clock) setPace(real time.Time, p Pace) {
	c.base, c.anchor, c.pace = c.at(real), real, p
}
