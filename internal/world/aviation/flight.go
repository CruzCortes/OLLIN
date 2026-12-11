// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Flights
//
// What a flight is, to everything that shows or counts one: where it is,
// where it is going, how many are aboard and what has happened to it.
//
// A Flight is a snapshot: plain data for one instant. Whoever made it (a
// Source, or Traffic for a flight it controls) worked out the position;
// nothing here moves by itself.
//
// Underneath, a flight OLLIN simulates is a leg: a great circle from one
// place to an airport, flown at a steady speed from a set time. A leg
// knows where it is at any moment, which is how a Flight is made.

package aviation

import (
	"math"
	"time"
)

// Status is what has happened to a flight.
type Status uint8

const (
	Airborne  Status = iota // flying its plan
	Diverted                // flying to an airport it was not planned for
	Emergency               // flying to the nearest airport, to land at once
	Landed                  // on the ground where it was going
)

// String says the status in words, as status lines show it.
func (s Status) String() string {
	return [...]string{"in the air", "diverted", "emergency", "landed"}[min(s, Landed)]
}

// Flight is one flight at one instant.
type Flight struct {
	ID   string // what it is called ("OL1042"): unique among those flying
	From string // IATA code of where it left; "" when not known
	To   string // IATA code of where it is going now
	// Planned is where it was going before it was diverted or declared
	// an emergency; "" for a flight still on its plan.
	Planned string

	Lat, Lon float64 // where it is, degrees
	Heading  float64 // degrees clockwise from north

	// Departed is when it left, or for a flight sent somewhere else when
	// it turned for there; Arrives is when it lands (or landed). Both are
	// flight time, and zero when not known.
	Departed time.Time
	Arrives  time.Time

	Seats  int // how many it can carry; 0 when not known
	Aboard int // how many it carries

	Status Status
	// Tracked marks a flight somebody asked for or changed: it is drawn
	// brighter with its name, and /look lists it.
	Tracked bool
}

// Progress is how much of the way the flight had gone at an instant, 0
// to 1; 0 when its times are not known.
func (f Flight) Progress(at time.Time) float64 {
	total := f.Arrives.Sub(f.Departed)
	if f.Departed.IsZero() || f.Arrives.IsZero() || total <= 0 {
		return 0
	}
	return math.Min(math.Max(float64(at.Sub(f.Departed))/float64(total), 0), 1)
}

// How fast a simulated airliner flies (km/h), and the time a flight
// spends climbing out and coming in on top of the distance.
const (
	cruiseKmH    = 850.0
	groundMargin = 25 * time.Minute
)

// FlightTime is how long a flight of a distance takes, gate to gate.
func FlightTime(km float64) time.Duration { return CruiseTime(km) + groundMargin }

// CruiseTime is how long a distance takes for a flight already in the
// air.
func CruiseTime(km float64) time.Duration {
	return time.Duration(km / cruiseKmH * float64(time.Hour))
}

// Km is the distance in kilometres between two places (degrees), along
// the ground.
func Km(lat1, lon1, lat2, lon2 float64) float64 {
	return kmBetween(vecOf(lat1, lon1), vecOf(lat2, lon2))
}

// leg is one simulated flight's plan: from a place to an airport along a
// great circle, at a steady speed.
type leg struct {
	id       string
	from, to string // IATA codes; from may be ""
	planned  string // the destination it was first given, when that changed
	a, b     vec    // where it starts and ends
	departed time.Time
	duration time.Duration
	seats    int
	aboard   int
	status   Status // Airborne, Diverted or Emergency while it flies
	tracked  bool
	logged   bool // its landing is in the ledger
}

// over reports whether the leg has landed by an instant.
func (l *leg) over(at time.Time) bool { return !at.Before(l.departed.Add(l.duration)) }

// place is where the leg is at an instant: its start before it leaves,
// its end once it has landed.
func (l *leg) place(at time.Time) vec {
	if l.duration <= 0 {
		return l.b
	}
	share := float64(at.Sub(l.departed)) / float64(l.duration)
	return along(l.a, l.b, math.Min(math.Max(share, 0), 1))
}

// flight is the leg as a snapshot at an instant.
func (l *leg) flight(at time.Time) Flight {
	p := l.place(at)
	f := Flight{
		ID: l.id, From: l.from, To: l.to, Planned: l.planned,
		Heading:  heading(p, l.b),
		Departed: l.departed, Arrives: l.departed.Add(l.duration),
		Seats: l.seats, Aboard: l.aboard,
		Status: l.status, Tracked: l.tracked,
	}
	f.Lat, f.Lon = latLon(p)
	if l.over(at) {
		f.Status, f.Heading = Landed, 0
	}
	return f
}
