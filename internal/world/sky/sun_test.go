// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Sun Position: tests
//
// The sun's latitude at the solstices and the equinox, its longitude
// through the equation of time, the sign of its altitude at known places
// and hours, and whether a view cap reaches the night side.

package sky

import (
	"math"
	"testing"
	"time"
)

// utc is a UTC instant to the minute.
func utc(y int, mo time.Month, d, h, mi int) time.Time {
	return time.Date(y, mo, d, h, mi, 0, 0, time.UTC)
}

// TestSeasons pins the sun's latitude at the turning points of the year:
// overhead the tropics at the solstices, the equator at the equinox.
func TestSeasons(t *testing.T) {
	cases := []struct {
		name string
		at   time.Time
		lat  float64
	}{
		{"june solstice", utc(2026, time.June, 21, 8, 24), 23.44},
		{"december solstice", utc(2026, time.December, 21, 20, 50), -23.44},
		{"march equinox", utc(2026, time.March, 20, 14, 46), 0},
	}
	for _, c := range cases {
		if got := SunAt(c.at).Lat; math.Abs(got-c.lat) > 0.05 {
			t.Errorf("%s: sun latitude %.3f, want %.2f", c.name, got, c.lat)
		}
	}
}

// TestEquationOfTime pins the sun's longitude at 12:00 UTC. It is NOT over
// Greenwich at noon: the Earth's tilt and elliptical orbit move it up to
// four degrees either way through the year (the equation of time). In early
// November the sun runs ~16.4 minutes ahead, in mid February ~14.2 behind;
// one minute of time is a quarter of a degree.
func TestEquationOfTime(t *testing.T) {
	cases := []struct {
		at  time.Time
		lon float64
	}{
		{utc(2026, time.November, 3, 12, 0), -16.4 / 4},
		{utc(2026, time.February, 11, 12, 0), 14.2 / 4},
	}
	for _, c := range cases {
		if got := SunAt(c.at).Lon; math.Abs(got-c.lon) > 0.15 {
			t.Errorf("%s: sun longitude %.3f, want %.2f", c.at.Format("Jan 2"), got, c.lon)
		}
	}
}

// TestDarknessIsNotAClockTime is the reason this package exists: whether it
// is dark depends on where and when in the year, not on the hour.
func TestDarknessIsNotAClockTime(t *testing.T) {
	// Stockholm, 4 pm local on a December afternoon: already night.
	if alt := SunAt(utc(2026, time.December, 15, 15, 0)).SinAltitude(59.33, 18.07); alt >= 0 {
		t.Errorf("Stockholm, 16:00 in December: sun is up (sin alt %.3f)", alt)
	}
	// Tromsø, 11 pm local in June: the midnight sun, still day.
	if alt := SunAt(utc(2026, time.June, 21, 21, 0)).SinAltitude(69.65, 18.96); alt <= 0 {
		t.Errorf("Tromsø, 23:00 in June: sun is down (sin alt %.3f)", alt)
	}
	// Durango, Mexico, 9 pm local in June (03:00 UTC next day): night.
	if alt := SunAt(utc(2026, time.June, 22, 3, 0)).SinAltitude(24.02, -104.66); alt >= 0 {
		t.Errorf("Durango, 21:00 in June: sun is up (sin alt %.3f)", alt)
	}
	// The sun is straight overhead at its own subsolar point.
	s := SunAt(utc(2026, time.December, 2, 21, 0))
	if alt := s.SinAltitude(s.Lat, s.Lon); math.Abs(alt-1) > 1e-9 {
		t.Errorf("sin altitude at the subsolar point = %.6f, want 1", alt)
	}
}

// TestDarkVisible checks the heartbeat's question: is any of the view dark?
func TestDarkVisible(t *testing.T) {
	s := SunAt(utc(2026, time.March, 20, 12, 0)) // sun near 0°N 2°E
	hemisphere := math.Pi / 2

	// A whole hemisphere always reaches past the terminator somewhere,
	// unless it is centred exactly under the sun.
	if !s.DarkVisible(0, 90, hemisphere) {
		t.Error("hemisphere centred 90° from the sun shows no darkness")
	}
	// A tight zoomed-in view under the sun is all daylight...
	if s.DarkVisible(s.Lat, s.Lon, 10*deg) {
		t.Error("10° cap under the sun reports darkness")
	}
	// ...and the same tight view on the far side is all night.
	if !s.DarkVisible(-s.Lat, s.Lon+180, 10*deg) {
		t.Error("10° cap opposite the sun reports no darkness")
	}
	// A tight view 85° from the sun reaches across the terminator.
	if !s.DarkVisible(s.Lat, s.Lon+85, 10*deg) {
		t.Error("10° cap 85° from the sun reports no darkness")
	}
}
