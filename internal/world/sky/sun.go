// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Sun Position
//
// Where the sun is, from the clock alone — no network, no time zones.
//
// At any instant exactly one point on Earth has the sun straight overhead
// (the SUBSOLAR point). Its latitude is the sun's declination, which swings
// between 23.44°N and 23.44°S over the year (the seasons). Its longitude
// sweeps west 15° per hour as the Earth turns. From that one point the
// sun's height above the horizon anywhere else is a single dot product.
//
// This is what makes darkness honest: there is no "dark at 9 pm" rule. A
// December afternoon at 60°N is dark at 4 pm, a June midnight at 70°N is
// daylight, and both fall out of the same formula.
//
// The formulas are the Astronomical Almanac's low-precision solar position
// (mean longitude + equation of centre, obliquity, Greenwich sidereal
// time). They are far finer than one terminal cell; the tests pin the
// solstices, the equinox and the equation of time.

package sky

import (
	"math"
	"time"
)

const (
	// deg is one degree in radians.
	deg = math.Pi / 180

	// j2000Unix is the reference epoch of the formulas, 2000-01-01 12:00
	// UTC, in Unix seconds.
	j2000Unix = 946728000
)

// Sun is the sun's position at one instant.
type Sun struct {
	Lat, Lon float64 // subsolar point in degrees, Lon in [-180, 180]

	sinLat, cosLat float64 // cached for SinAltitude
}

/**
 * SunAt - Computes the subsolar point for an instant
 *
 * @param t - Any time; its zone is irrelevant, only the instant matters
 * @returns Sun - The sun's position
 * @example
 * sun := sky.SunAt(time.Now())
 */
func SunAt(t time.Time) Sun {
	// Days (with fraction) since J2000.0.
	n := (float64(t.Unix()) + float64(t.Nanosecond())/1e9 - j2000Unix) / 86400

	meanLon := 280.460 + 0.9856474*n         // mean longitude, degrees
	anomaly := (357.528 + 0.9856003*n) * deg // mean anomaly, radians

	// Ecliptic longitude: mean longitude plus the equation of centre (the
	// correction for the Earth's elliptical orbit).
	lambda := (meanLon + 1.915*math.Sin(anomaly) + 0.020*math.Sin(2*anomaly)) * deg
	obliquity := (23.439 - 0.0000004*n) * deg

	declination := math.Asin(math.Sin(obliquity) * math.Sin(lambda))
	rightAscension := math.Atan2(math.Cos(obliquity)*math.Sin(lambda), math.Cos(lambda))

	// Greenwich mean sidereal time: how far the Earth has turned.
	gmst := 280.46061837 + 360.98564736629*n

	lon := math.Mod(rightAscension/deg-gmst, 360)
	if lon > 180 {
		lon -= 360
	}
	if lon < -180 {
		lon += 360
	}

	s := Sun{Lat: declination / deg, Lon: lon}
	s.sinLat, s.cosLat = math.Sincos(declination)
	return s
}

/**
 * SinAltitude - Sine of the sun's height above the horizon at a place
 *
 * Positive is day, zero is the horizon (sunrise/sunset), negative is the
 * sun below the horizon. Returned as a sine because callers compare it
 * against thresholds every cell, every frame.
 *
 * @param lat, lon - Place in degrees
 * @returns float64 - sin(altitude), in [-1, 1]
 */
func (s Sun) SinAltitude(lat, lon float64) float64 {
	sinLat, cosLat := math.Sincos(lat * deg)
	return sinLat*s.sinLat + cosLat*s.cosLat*math.Cos((lon-s.Lon)*deg)
}

/**
 * DarkVisible - Reports whether any point of a view cap is past sunset
 *
 * The view is a spherical cap: every point within capRadius of the centre
 * of view. The darkest point of that cap is the one farthest from the
 * subsolar point, so the whole question is one angle comparison — no need
 * to scan cells. The TUI uses it to choose its heartbeat: fast while lights
 * are sparkling on screen, slow while only daylight is in view.
 *
 * @param lat, lon - Centre of view in degrees
 * @param capRadius - Angular radius of the visible cap, radians
 * @returns bool - True when some visible point has the sun below the horizon
 */
func (s Sun) DarkVisible(lat, lon, capRadius float64) bool {
	sinAlt := s.SinAltitude(lat, lon)
	if sinAlt > 1 {
		sinAlt = 1
	}
	if sinAlt < -1 {
		sinAlt = -1
	}
	// Angle from the subsolar point to the centre of view.
	fromSun := math.Pi/2 - math.Asin(sinAlt)
	return fromSun+capRadius > math.Pi/2
}
