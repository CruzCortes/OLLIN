// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Geographic Feature
//
// A country or a state as the app holds it: its outline, with the bounding
// box, centroid and area worked out ahead of time. cmd/geobuild writes
// these from Natural Earth's GeoJSON, one JSON record per line, so the app
// never has to work them out and the data files can be searched with grep.
//
// A feature also carries a render index (see Index), built when it is
// loaded: the outline as unit vectors and a cap that bounds it, which is
// what lets the globe draw a frame and reject what is out of view cheaply.

package geo

import (
	"bufio"
	"bytes"
	"encoding/json"
	"math"
)

// Feature is a country or a state. Geometry is always a MultiPolygon:
// polygons, each a list of rings (ring 0 is the outer boundary, the rest
// are holes), each ring a list of [lon, lat] points.
type Feature struct {
	ID       string          `json:"id"` // "MEX" for a country, "MX-DUR" for a state
	Name     string          `json:"name"`
	Kind     string          `json:"kind"`             // "country" or "state"
	Parent   string          `json:"parent,omitempty"` // a state's country, by name
	Admin    int             `json:"admin"`            // 0 = country, 1 = state; data only
	MinZoom  float64         `json:"minZoom"`          // the smallest zoom at which it is drawn
	AreaKm2  float64         `json:"areaKm2"`          // data only: the app does not read it
	Pop      int64           `json:"pop,omitempty"`    // people, for a country
	BBox     [4]float64      `json:"bbox"`             // minLon, minLat, maxLon, maxLat
	Centroid [2]float64      `json:"centroid"`         // lon, lat: the centroid of the largest part
	Geometry [][][][]float64 `json:"geometry"`

	// The render index, built once by Index (LoadFeatures calls it) and
	// never stored in the data files. With it, drawing a frame costs a few
	// multiplications per vertex instead of nine trig calls, and a feature
	// nowhere near the view is rejected with one dot product instead of
	// being walked vertex by vertex.
	Unit      [][][3]float64 `json:"-"` // outer rings as unit vectors (see UnitVector)
	CapCenter [3]float64     `json:"-"` // centre of the cap that bounds it: the middle of BBox
	CapRadius float64        `json:"-"` // that cap's angular radius, radians
}

/**
 * UnitVector - A place as a point on the unit sphere
 *
 * x points at 0°N 0°E, y at the north pole, z at 0°N 90°E.
 *
 * @param lat - Degrees north
 * @param lon - Degrees east
 * @returns [3]float64 - x, y, z
 */
func UnitVector(lat, lon float64) [3]float64 {
	sinLat, cosLat := math.Sincos(lat * math.Pi / 180)
	sinLon, cosLon := math.Sincos(lon * math.Pi / 180)
	return [3]float64{cosLat * cosLon, sinLat, cosLat * sinLon}
}

/**
 * Index - Builds the feature's render index (Unit, CapCenter, CapRadius)
 *
 * The cap is centred on the middle of the bounding box and reaches the
 * farthest vertex, so it always contains the whole feature — including
 * ones whose bounding box wraps the antimeridian, which simply get a large
 * cap and are never wrongly culled.
 */
func (f *Feature) Index() {
	f.Unit = make([][][3]float64, 0, len(f.Geometry))
	f.CapCenter = UnitVector((f.BBox[1]+f.BBox[3])/2, (f.BBox[0]+f.BBox[2])/2)

	minDot := 1.0
	for _, poly := range f.Geometry {
		if len(poly) == 0 {
			continue
		}
		ring := make([][3]float64, 0, len(poly[0]))
		for _, coord := range poly[0] {
			if len(coord) < 2 {
				continue
			}
			v := UnitVector(coord[1], coord[0])
			ring = append(ring, v)
			if d := v[0]*f.CapCenter[0] + v[1]*f.CapCenter[1] + v[2]*f.CapCenter[2]; d < minDot {
				minDot = d
			}
		}
		f.Unit = append(f.Unit, ring)
	}
	f.CapRadius = math.Acos(math.Max(-1, math.Min(1, minDot)))
}

/**
 * OuterRings - The outer boundary of each polygon, for outlining
 * @returns [][][]float64 - One ring of [lon, lat] points per polygon
 */
func (f Feature) OuterRings() [][][]float64 {
	rings := make([][][]float64, 0, len(f.Geometry))
	for _, poly := range f.Geometry {
		if len(poly) > 0 {
			rings = append(rings, poly[0])
		}
	}
	return rings
}

/**
 * ContainsBBox - Reports whether a point is inside the feature's bounding box
 *
 * The cheap test to make before Contains: most features fail it.
 *
 * @param lon - Degrees east
 * @param lat - Degrees north
 * @returns bool - True when the point is in the box, edges included
 */
func (f Feature) ContainsBBox(lon, lat float64) bool {
	return lon >= f.BBox[0] && lon <= f.BBox[2] && lat >= f.BBox[1] && lat <= f.BBox[3]
}

/**
 * Contains - Reports whether a point is inside the feature's outline
 *
 * Bounding box first, then ray casting against each outer ring. Holes are
 * ignored, as they are everywhere else outlines are used.
 *
 * @param lon - Degrees east
 * @param lat - Degrees north
 * @returns bool - True when the point is inside any outer ring
 */
func (f *Feature) Contains(lon, lat float64) bool {
	if !f.ContainsBBox(lon, lat) {
		return false
	}
	for _, poly := range f.Geometry {
		if len(poly) > 0 && PointInRing(lon, lat, poly[0]) {
			return true
		}
	}
	return false
}

/**
 * PointInRing - Reports whether a point is inside one ring (ray casting)
 *
 * @param lon - Degrees east
 * @param lat - Degrees north
 * @param ring - [lon, lat] points
 * @returns bool - False for a ring of fewer than three points
 */
func PointInRing(lon, lat float64, ring [][]float64) bool {
	inside := false
	n := len(ring)
	if n < 3 {
		return false
	}
	j := n - 1
	for i := 0; i < n; i++ {
		if len(ring[i]) < 2 || len(ring[j]) < 2 {
			j = i
			continue
		}
		xi, yi := ring[i][0], ring[i][1]
		xj, yj := ring[j][0], ring[j][1]
		if (yi > lat) != (yj > lat) {
			if lon < (xj-xi)*(lat-yi)/(yj-yi)+xi {
				inside = !inside
			}
		}
		j = i
	}
	return inside
}

/**
 * LoadFeatures - Reads features, one JSON record per line, and indexes them
 *
 * @param data - The file's contents (res.Countries, res.States)
 * @returns []Feature - The features, each with its render index built
 * @returns error - A line that is not a feature's JSON, or is too long
 * @example
 * features, err := geo.LoadFeatures(res.Countries)
 */
func LoadFeatures(data []byte) ([]Feature, error) {
	var features []Feature
	sc := bufio.NewScanner(bytes.NewReader(data))
	// A large country's whole outline is one line.
	sc.Buffer(make([]byte, 0, 1024*1024), 32*1024*1024)

	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var f Feature
		if err := json.Unmarshal(line, &f); err != nil {
			return nil, err
		}
		f.Index()
		features = append(features, f)
	}
	return features, sc.Err()
}
