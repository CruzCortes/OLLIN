// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Focus Effect
//
// What /focus asks the app to do: open the focus view on a place, change
// what it shows, or leave it. The tool resolves the place; the app owns
// the view, so the names of things to show and hide are passed on as
// written and checked there.

package effects

// FocusEffect opens, changes or closes the focus view.
type FocusEffect struct {
	Off bool // leave the focus view, back to the globe

	Move     bool    // go to a place: Here, or Lat/Lon
	Here     bool    // the place at the centre of the view as it is
	Lat, Lon float64 // degrees
	SpanKm   float64 // km of ground across the screen; 0 = the app's choice
	Label    string  // the place's name ("Denver, Colorado")

	Show, Hide []string // layers and parts of the view, by name
	Track      string   // "on", "off", or "" to leave the tracker as it is

	// The camera, where given: with Move, how to arrive; without, a
	// change to the view as it is. (The span is SpanKm.)
	Heading, Tilt       float64 // degrees clockwise from north; degrees looking down
	HasHeading, HasTilt bool
}

func (FocusEffect) isEffect() {}
