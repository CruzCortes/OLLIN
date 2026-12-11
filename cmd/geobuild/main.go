// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Geo Build Tool
//
// Preprocesses raw Natural Earth GeoJSON (naturalearthdata.com, public
// domain) into OLLIN's normalized NDJSON: one geo.Feature per line, with
// its bounding box, centroid and area worked out ahead of time. Two files
// are written:
//
//   res/data/borders/countries.ndjson   from the 110m countries file kept
//                                       beside it (world-110m.geojson)
//   res/data/borders/states.ndjson      from the 10m states and provinces
//                                       file, simplified to about 3 km
//
// The roughly 170 properties Natural Earth gives each feature are cut
// down to the few OLLIN uses, and coordinates are rounded, so the files
// are small, can be searched with grep and are ready to embed.
//
// Run from the repo root:  go run ./cmd/geobuild   (or: make geo)
// Nothing here touches the network; `make geo-fetch` downloads the states
// file.

package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"

	"github.com/CruzCortes/OLLIN/internal/geo"
)

// source describes one raw input layer and how to map its fields.
type source struct {
	path        string
	out         string
	kind        string  // "country" or "state"
	admin       int     // administrative level: 0 = country, 1 = state
	minZoom     float64 // the zoom from which the layer is drawn
	precision   int     // coordinate decimal places in output
	tolerance   float64 // Douglas-Peucker tolerance in degrees (0 = none)
	idField     string
	nameField   string
	parentField string
	popField    string
}

// rawFC is the part of a GeoJSON FeatureCollection the tool reads.
type rawFC struct {
	Features []rawFeature `json:"features"`
}

// rawFeature is one feature: its properties, undecoded, and its shape.
type rawFeature struct {
	Properties map[string]json.RawMessage `json:"properties"`
	Geometry   rawGeom                    `json:"geometry"`
}

// rawGeom is a feature's shape; the coordinates are decoded by parseGeom.
type rawGeom struct {
	Type        string          `json:"type"`
	Coordinates json.RawMessage `json:"coordinates"`
}

/**
 * main - Builds each layer in turn and reports what it wrote
 */
func main() {
	sources := []source{
		{
			path:      "res/data/borders/world-110m.geojson",
			out:       "res/data/borders/countries.ndjson",
			kind:      "country",
			admin:     0,
			minZoom:   1.0,
			precision: 3,
			idField:   "ADM0_A3", nameField: "NAME", popField: "POP_EST",
		},
		{
			path:      "res/data/source/ne_10m_admin_1_states_provinces.geojson",
			out:       "res/data/borders/states.ndjson",
			kind:      "state",
			admin:     1,
			minZoom:   2.5,
			precision: 2,
			tolerance: 0.03, // ~3 km; sub-cell even at max zoom
			idField:   "iso_3166_2", nameField: "name", parentField: "admin",
		},
	}

	for _, s := range sources {
		n, err := build(s)
		if err != nil {
			fmt.Fprintf(os.Stderr, "geobuild: %s: %v\n", s.path, err)
			os.Exit(1)
		}
		fmt.Printf("geobuild: %-55s -> %-28s %4d features\n", s.path, s.out, n)
	}
}

/**
 * build - Writes one layer as NDJSON
 *
 * A feature's box, centroid and area are worked out from the full
 * geometry; only then is the geometry simplified for output. A feature
 * whose geometry cannot be read as a Polygon or MultiPolygon is left
 * out, and one with no name is written as "Unknown".
 *
 * @param s - The layer: where it is read from, where it goes, how its
 *            fields map
 * @returns int - How many features were written
 * @returns error - When the source cannot be read or the layer written
 */
func build(s source) (int, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return 0, err
	}
	var fc rawFC
	if err := json.Unmarshal(data, &fc); err != nil {
		return 0, err
	}

	f, err := os.Create(s.out)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	w := bufio.NewWriter(f)

	count := 0
	for _, rf := range fc.Features {
		geom, err := parseGeom(rf.Geometry)
		if err != nil || len(geom) == 0 {
			continue
		}

		feat := geo.Feature{
			ID:       strProp(rf.Properties, s.idField),
			Name:     strProp(rf.Properties, s.nameField),
			Kind:     s.kind,
			Parent:   strProp(rf.Properties, s.parentField),
			Admin:    s.admin,
			MinZoom:  s.minZoom,
			Pop:      intProp(rf.Properties, s.popField),
			BBox:     roundBBox(geo.BBox(geom)),
			AreaKm2:  round(geo.AreaKm2(geom), 1),
			Centroid: roundPair(geo.Centroid(geom)),
			Geometry: simplifyGeom(geom, s.precision, s.tolerance),
		}
		if feat.Name == "" {
			feat.Name = "Unknown"
		}

		line, err := json.Marshal(feat)
		if err != nil {
			return 0, err
		}
		w.Write(line)
		w.WriteByte('\n')
		count++
	}
	// A failed write stays with the writer and is reported here.
	if err := w.Flush(); err != nil {
		return 0, err
	}
	return count, f.Close()
}

/**
 * parseGeom - Reads a Polygon or MultiPolygon as a list of polygons
 * @param g - The feature's geometry, as GeoJSON has it
 * @returns [][][][]float64 - Polygons of rings of lon, lat points
 * @returns error - For any other kind of geometry, or coordinates that
 *                  do not parse
 */
func parseGeom(g rawGeom) ([][][][]float64, error) {
	switch g.Type {
	case "Polygon":
		var p [][][]float64
		if err := json.Unmarshal(g.Coordinates, &p); err != nil {
			return nil, err
		}
		return [][][][]float64{p}, nil
	case "MultiPolygon":
		var mp [][][][]float64
		if err := json.Unmarshal(g.Coordinates, &mp); err != nil {
			return nil, err
		}
		return mp, nil
	}
	return nil, fmt.Errorf("unsupported geometry: %s", g.Type)
}

/**
 * strProp - A feature's text property
 * @param p - The feature's properties
 * @param key - The property's name; "" for a layer that has none
 * @returns string - The text, or "" when it is missing or not text
 */
func strProp(p map[string]json.RawMessage, key string) string {
	if key == "" {
		return ""
	}
	raw, ok := p[key]
	if !ok {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return ""
}

/**
 * intProp - A feature's numeric property, as a whole number
 * @param p - The feature's properties
 * @param key - The property's name; "" for a layer that has none
 * @returns int64 - The number, or 0 when it is missing or not a number
 */
func intProp(p map[string]json.RawMessage, key string) int64 {
	if key == "" {
		return 0
	}
	raw, ok := p[key]
	if !ok {
		return 0
	}
	var n float64
	if json.Unmarshal(raw, &n) == nil {
		return int64(n)
	}
	return 0
}

/**
 * round - Rounds a number to a count of decimal places
 * @param v - The number
 * @param dec - Decimal places to keep
 * @returns float64 - The rounded number
 */
func round(v float64, dec int) float64 {
	p := math.Pow(10, float64(dec))
	return math.Round(v*p) / p
}

// roundPair rounds a lon, lat pair to four decimal places (about 10 m).
func roundPair(c [2]float64) [2]float64 {
	return [2]float64{round(c[0], 4), round(c[1], 4)}
}

// roundBBox rounds a bounding box to four decimal places.
func roundBBox(b [4]float64) [4]float64 {
	return [4]float64{round(b[0], 4), round(b[1], 4), round(b[2], 4), round(b[3], 4)}
}

/**
 * simplifyGeom - Reduces geometry for output
 *
 * Simplifies each ring (Douglas-Peucker), rounds its points and drops
 * points that repeat the one before. A ring left with fewer than four
 * points (a tiny island) is dropped.
 *
 * @param geom - Polygons of rings of lon, lat points
 * @param dec - Decimal places to round coordinates to
 * @param tol - Simplification tolerance in degrees; 0 for none
 * @returns [][][][]float64 - The reduced geometry
 */
func simplifyGeom(geom [][][][]float64, dec int, tol float64) [][][][]float64 {
	p := math.Pow(10, float64(dec))
	out := make([][][][]float64, 0, len(geom))

	for _, poly := range geom {
		var newPoly [][][]float64
		for _, ring := range poly {
			r := ring
			if tol > 0 {
				r = douglasPeucker(r, tol)
			}

			var nr [][]float64
			var lastLon, lastLat float64
			has := false
			for _, pt := range r {
				if len(pt) < 2 {
					continue
				}
				lon := math.Round(pt[0]*p) / p
				lat := math.Round(pt[1]*p) / p
				if has && lon == lastLon && lat == lastLat {
					continue
				}
				nr = append(nr, []float64{lon, lat})
				lastLon, lastLat, has = lon, lat, true
			}
			if len(nr) >= 4 {
				newPoly = append(newPoly, nr)
			}
		}
		if len(newPoly) > 0 {
			out = append(out, newPoly)
		}
	}
	return out
}

/**
 * douglasPeucker - Simplifies a line of points
 *
 * Works on closed rings too (first point == last): the base segment then
 * has no length, and the distance to it is the distance to that point.
 *
 * @param pts - The line, as lon, lat points
 * @param eps - How far, in degrees, a point may be from the simplified
 *              line and be dropped
 * @returns [][]float64 - The points kept
 */
func douglasPeucker(pts [][]float64, eps float64) [][]float64 {
	if len(pts) < 3 {
		return pts
	}
	a, b := pts[0], pts[len(pts)-1]
	maxD, idx := 0.0, 0
	for i := 1; i < len(pts)-1; i++ {
		if d := perpDist(pts[i], a, b); d > maxD {
			maxD, idx = d, i
		}
	}
	if maxD > eps {
		left := douglasPeucker(pts[:idx+1], eps)
		right := douglasPeucker(pts[idx:], eps)
		return append(left[:len(left)-1], right...)
	}
	return [][]float64{a, b}
}

/**
 * perpDist - The distance from a point to the segment a-b
 * @param p - The point
 * @param a - One end of the segment
 * @param b - The other end
 * @returns float64 - Degrees
 */
func perpDist(p, a, b []float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	if dx == 0 && dy == 0 {
		return math.Hypot(p[0]-a[0], p[1]-a[1])
	}
	t := ((p[0]-a[0])*dx + (p[1]-a[1])*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	projX, projY := a[0]+t*dx, a[1]+t*dy
	return math.Hypot(p[0]-projX, p[1]-projY)
}
