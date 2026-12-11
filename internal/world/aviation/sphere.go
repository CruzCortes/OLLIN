// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Aviation: Paths Over The Earth
//
// The geometry a flight needs: the shortest way between two places (a
// great circle), a point part of the way along it, and the compass
// heading there. Places are unit vectors (geo.UnitVector: x at 0°N 0°E,
// y at the north pole, z at 0°N 90°E).

package aviation

import "math"

// vec is a place on the Earth as a unit vector.
type vec = [3]float64

// angle is the angle between two places, radians.
func angle(a, b vec) float64 {
	return math.Acos(math.Min(math.Max(dot(a, b), -1), 1))
}

// kmBetween is the distance between two places along the ground.
func kmBetween(a, b vec) float64 { return earthKm * angle(a, b) }

// cross is the cross product: a vector at right angles to both.
func cross(a, b vec) vec {
	return vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// unit scales a vector to length one; a zero vector is returned as it is.
func unit(v vec) vec {
	n := math.Sqrt(dot(v, v))
	if n == 0 {
		return v
	}
	return vec{v[0] / n, v[1] / n, v[2] / n}
}

// along is the place a share of the way (0 to 1) from a to b by the
// shortest path. Two places exactly opposite each other have no one
// shortest path, and what comes back for them is not a place.
func along(a, b vec, share float64) vec {
	theta := angle(a, b)
	if theta < 1e-9 {
		return a
	}
	s := math.Sin(theta)
	ka, kb := math.Sin((1-share)*theta)/s, math.Sin(share*theta)/s
	return unit(vec{ka*a[0] + kb*b[0], ka*a[1] + kb*b[1], ka*a[2] + kb*b[2]})
}

// vecOf is a place in degrees as a unit vector (geo.UnitVector).
func vecOf(lat, lon float64) vec {
	sinLat, cosLat := math.Sincos(lat * math.Pi / 180)
	sinLon, cosLon := math.Sincos(lon * math.Pi / 180)
	return vec{cosLat * cosLon, sinLat, cosLat * sinLon}
}

// latLon turns a unit vector back into degrees.
func latLon(v vec) (lat, lon float64) {
	return math.Asin(math.Min(math.Max(v[1], -1), 1)) * 180 / math.Pi,
		math.Atan2(v[2], v[0]) * 180 / math.Pi
}

/**
 * heading - The compass direction of the shortest path from p to b
 *
 * @param p - Where the heading is taken
 * @param b - Where the path leads
 * @returns float64 - Degrees clockwise from north, from 0 up to 360; 0
 *                    when p and b are one place or exactly opposite
 */
func heading(p, b vec) float64 {
	north := vec{0, 1, 0}
	east := cross(p, north)
	if dot(east, east) < 1e-18 { // at a pole every way is south or north
		east = vec{0, 0, 1}
	}
	east = unit(east)
	up := cross(east, p) // north along the ground at p
	k := dot(p, b)
	t := vec{b[0] - k*p[0], b[1] - k*p[1], b[2] - k*p[2]}
	if dot(t, t) < 1e-18 {
		return 0
	}
	h := math.Atan2(dot(t, east), dot(t, up)) * 180 / math.Pi
	if h < 0 {
		h += 360
	}
	return h
}
