// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Geometry Math
//
// A shape's bounding box, its area and its centroid. cmd/geobuild
// works these out once for every country and state, and the app reads the
// stored values; the app itself works out a box and a centroid only for
// shapes that arrive while it runs, in a /data file.

package geo

import "math"

// EarthRadiusKm is the Earth's mean radius, the one areas are worked out
// with.
const EarthRadiusKm = 6371.0088

// deg2rad turns degrees into radians.
func deg2rad(d float64) float64 { return d * math.Pi / 180 }

/**
 * BBox - The bounding box of a shape
 * @param geom - Polygons of rings of [lon, lat] points
 * @returns [4]float64 - minLon, minLat, maxLon, maxLat; all zero for a
 *                       shape with no points
 */
func BBox(geom [][][][]float64) [4]float64 {
	minLon, minLat := math.Inf(1), math.Inf(1)
	maxLon, maxLat := math.Inf(-1), math.Inf(-1)

	for _, poly := range geom {
		for _, ring := range poly {
			for _, p := range ring {
				if len(p) < 2 {
					continue
				}
				lon, lat := p[0], p[1]
				minLon = math.Min(minLon, lon)
				maxLon = math.Max(maxLon, lon)
				minLat = math.Min(minLat, lat)
				maxLat = math.Max(maxLat, lat)
			}
		}
	}

	if math.IsInf(minLon, 1) {
		return [4]float64{}
	}
	return [4]float64{minLon, minLat, maxLon, maxLat}
}

/**
 * AreaKm2 - The area of a shape on the Earth
 *
 * Each polygon's outer ring less its holes, by the spherical approximation
 * of Chamberlain & Duquette (JPL).
 *
 * @param geom - Polygons of rings of [lon, lat] points
 * @returns float64 - Square kilometres
 */
func AreaKm2(geom [][][][]float64) float64 {
	var total float64
	for _, poly := range geom {
		if len(poly) == 0 {
			continue
		}
		a := ringAreaKm2(poly[0])
		for _, hole := range poly[1:] {
			a -= ringAreaKm2(hole)
		}
		if a > 0 {
			total += a
		}
	}
	return total
}

// ringAreaKm2 is the area of one ring in km², whichever way it winds.
func ringAreaKm2(ring [][]float64) float64 {
	n := len(ring)
	if n < 3 {
		return 0
	}
	var sum float64
	for i := 0; i < n; i++ {
		p1, p2 := ring[i], ring[(i+1)%n]
		if len(p1) < 2 || len(p2) < 2 {
			continue
		}
		sum += deg2rad(p2[0]-p1[0]) * (2 + math.Sin(deg2rad(p1[1])) + math.Sin(deg2rad(p2[1])))
	}
	return math.Abs(sum) * EarthRadiusKm * EarthRadiusKm / 2
}

/**
 * Centroid - A point that stands for a shape
 *
 * The centroid of the largest polygon's outer ring, on the flat. Taking
 * the largest polygon keeps the point on the main landmass of a country
 * made of islands, which is where a flight to it or its name should go.
 *
 * @param geom - Polygons of rings of [lon, lat] points
 * @returns [2]float64 - lon, lat
 */
func Centroid(geom [][][][]float64) [2]float64 {
	var best [2]float64
	bestArea := -1.0
	found := false

	for _, poly := range geom {
		if len(poly) == 0 {
			continue
		}
		c, a := ringCentroid(poly[0])
		if a > bestArea {
			bestArea, best, found = a, c, true
		}
	}

	if !found {
		return [2]float64{}
	}
	return best
}

// ringCentroid is the centroid of a ring on the flat (shoelace formula)
// and the size of its area. A ring with no area gives the average of its
// points.
func ringCentroid(ring [][]float64) (c [2]float64, area float64) {
	n := len(ring)
	if n < 3 {
		return averagePoint(ring), 0
	}

	var a, cx, cy float64
	for i := 0; i < n; i++ {
		x0, y0 := ring[i][0], ring[i][1]
		x1, y1 := ring[(i+1)%n][0], ring[(i+1)%n][1]
		cross := x0*y1 - x1*y0
		a += cross
		cx += (x0 + x1) * cross
		cy += (y0 + y1) * cross
	}
	a *= 0.5

	if math.Abs(a) < 1e-12 {
		return averagePoint(ring), 0
	}
	return [2]float64{cx / (6 * a), cy / (6 * a)}, math.Abs(a)
}

// averagePoint is the mean of a ring's points.
func averagePoint(ring [][]float64) [2]float64 {
	var sx, sy, n float64
	for _, p := range ring {
		if len(p) >= 2 {
			sx += p[0]
			sy += p[1]
			n++
		}
	}
	if n == 0 {
		return [2]float64{}
	}
	return [2]float64{sx / n, sy / n}
}
