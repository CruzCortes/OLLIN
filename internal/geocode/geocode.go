// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Geocoder
//
// Places and their names, both ways.
//
//   Locate   a position to a name, for the header: the state when zoomed
//            in, else a city close by, the country under the point, or
//            the ocean.
//   Find     a name a person typed to a country or state (/tp, /focus).
//            Forgiving: aliases, codes, and the beginning of a name.
//   Region   an identifier in a data file to a country or state. Strict:
//            nothing is guessed from a beginning.
//
// It works from the country and state outlines OLLIN already loads, a
// short built-in list of major cities, and coarse boxes for the oceans.

package geocode

import (
	"math"
	"strings"

	"github.com/CruzCortes/OLLIN/internal/geo"
)

const (
	// cityThreshold is how near a city must be, in degrees, for a point
	// to take its name rather than its country's.
	cityThreshold = 2.5

	// stateZoom is the zoom from which a point takes its state's name. It
	// is the states layer's MinZoom: a state is named once it is drawn.
	stateZoom = 2.5
)

// City is a named place a nearby point takes its name from.
type City struct {
	Name string
	Lat  float64
	Lon  float64
}

// Locator names places and finds them by name.
type Locator struct {
	countries []geo.Feature
	states    []geo.Feature
	cities    []City
}

/**
 * New - Builds a locator over the loaded outlines
 *
 * @param countries - The countries (res.Countries, loaded)
 * @param states - The states and provinces (res.States, loaded)
 * @returns *Locator - The locator; it keeps the slices, it does not copy
 */
func New(countries, states []geo.Feature) *Locator {
	return &Locator{countries: countries, states: states, cities: defaultCities}
}

/**
 * Locate - Names the place at a position
 *
 * @param lat - Degrees north
 * @param lon - Degrees east
 * @param zoom - The globe's zoom; from stateZoom up, a state is preferred
 * @returns string - A state, a city close by, a country, or an ocean
 */
func (l *Locator) Locate(lat, lon, zoom float64) string {
	if zoom >= stateZoom {
		if name := l.stateAt(lat, lon); name != "" {
			return name
		}
	}
	if name, ok := l.nearestCity(lat, lon); ok {
		return name
	}
	if name := l.countryAt(lat, lon); name != "" {
		return name
	}
	return oceanAt(lat, lon)
}

// stateAt is the name of the state the point is in, or "".
func (l *Locator) stateAt(lat, lon float64) string {
	for i := range l.states {
		if l.states[i].Contains(lon, lat) {
			return l.states[i].Name
		}
	}
	return ""
}

// nearestCity is the closest city within cityThreshold degrees, if any.
func (l *Locator) nearestCity(lat, lon float64) (string, bool) {
	best := ""
	bestD := math.MaxFloat64
	cosLat := math.Cos(lat * math.Pi / 180)
	for _, c := range l.cities {
		dLat := lat - c.Lat
		dLon := shortestLonDelta(lon, c.Lon) * cosLat
		d := math.Sqrt(dLat*dLat + dLon*dLon)
		if d < bestD {
			bestD = d
			best = c.Name
		}
	}
	if bestD <= cityThreshold {
		return best, true
	}
	return "", false
}

// countryAt is the name of the country the point is in, or "".
func (l *Locator) countryAt(lat, lon float64) string {
	for i := range l.countries {
		if l.countries[i].Contains(lon, lat) {
			return l.countries[i].Name
		}
	}
	return ""
}

/**
 * Find - The country or state a person named
 *
 * One part names a country: by name, by three-letter code ("USA") or by
 * alias. Two parts name a state within that country, by name or by code
 * ("MX-DUR"). Case does not matter. An exact match wins; failing that,
 * the beginning of a name will do ("durang" finds Durango).
 *
 * @param parts - The country, then optionally the state
 * @returns geo.Feature - The place
 * @returns bool - False when nothing matches
 */
func (l *Locator) Find(parts []string) (geo.Feature, bool) {
	if len(parts) == 0 {
		return geo.Feature{}, false
	}

	q := strings.ToLower(strings.TrimSpace(parts[0]))
	if alias, ok := countryAliases[q]; ok {
		q = alias
	}
	country, ok := matchFeature(l.countries, q, "")
	if !ok {
		return geo.Feature{}, false
	}
	if len(parts) == 1 {
		return country, true
	}

	sq := strings.ToLower(strings.TrimSpace(parts[1]))
	return matchFeature(l.states, sq, country.Name)
}

/**
 * matchFeature - Finds a feature by name or code
 *
 * @param fs - The features to look through
 * @param q - The name, lowercased
 * @param parent - The country a state must belong to; "" for any
 * @returns geo.Feature - An exact match, else the first whose name
 *                        begins with q
 * @returns bool - False when nothing matches
 */
func matchFeature(fs []geo.Feature, q, parent string) (geo.Feature, bool) {
	if q == "" {
		return geo.Feature{}, false
	}
	for _, f := range fs {
		if parent != "" && !strings.EqualFold(f.Parent, parent) {
			continue
		}
		if strings.EqualFold(f.Name, q) || strings.EqualFold(f.ID, q) {
			return f, true
		}
	}
	for _, f := range fs {
		if parent != "" && !strings.EqualFold(f.Parent, parent) {
			continue
		}
		if strings.HasPrefix(strings.ToLower(f.Name), q) {
			return f, true
		}
	}
	return geo.Feature{}, false
}

// countryAliases are the names people use for a country, each with the
// name Natural Earth gives it, lowercased.
var countryAliases = map[string]string{
	"usa":            "united states of america",
	"us":             "united states of america",
	"united states":  "united states of america",
	"america":        "united states of america",
	"uk":             "united kingdom",
	"britain":        "united kingdom",
	"great britain":  "united kingdom",
	"uae":            "united arab emirates",
	"czech republic": "czechia",
	"drc":            "dem. rep. congo",
	"ivory coast":    "côte d'ivoire",
}

// oceanAt names the ocean at a position, by coarse boxes.
func oceanAt(lat, lon float64) string {
	switch {
	case lat >= 66:
		return "Arctic Ocean"
	case lat <= -60:
		return "Southern Ocean"
	}
	switch {
	case lon >= -70 && lon <= 20:
		return "Atlantic Ocean"
	case lon > 20 && lon <= 146:
		return "Indian Ocean"
	default:
		return "Pacific Ocean"
	}
}

// shortestLonDelta is the difference between two longitudes the short way
// round, in degrees, signed.
func shortestLonDelta(a, b float64) float64 {
	d := a - b
	for d > 180 {
		d -= 360
	}
	for d < -180 {
		d += 360
	}
	return d
}

// defaultCities are the major cities a nearby point takes its name from.
var defaultCities = []City{
	{"New York", 40.71, -74.01},
	{"Los Angeles", 34.05, -118.24},
	{"Chicago", 41.88, -87.63},
	{"Mexico City", 19.43, -99.13},
	{"Toronto", 43.65, -79.38},
	{"Bogotá", 4.71, -74.07},
	{"Lima", -12.05, -77.04},
	{"Santiago", -33.45, -70.67},
	{"Buenos Aires", -34.60, -58.38},
	{"São Paulo", -23.55, -46.63},
	{"Rio de Janeiro", -22.91, -43.17},
	{"London", 51.51, -0.13},
	{"Paris", 48.86, 2.35},
	{"Madrid", 40.42, -3.70},
	{"Lisbon", 38.72, -9.14},
	{"Rome", 41.90, 12.50},
	{"Berlin", 52.52, 13.40},
	{"Moscow", 55.76, 37.62},
	{"Istanbul", 41.01, 28.98},
	{"Cairo", 30.04, 31.24},
	{"Lagos", 6.52, 3.38},
	{"Nairobi", -1.29, 36.82},
	{"Johannesburg", -26.20, 28.05},
	{"Dubai", 25.20, 55.27},
	{"Tehran", 35.69, 51.39},
	{"Mumbai", 19.08, 72.88},
	{"Delhi", 28.61, 77.21},
	{"Bangkok", 13.76, 100.50},
	{"Singapore", 1.35, 103.82},
	{"Jakarta", -6.21, 106.85},
	{"Hong Kong", 22.32, 114.17},
	{"Shanghai", 31.23, 121.47},
	{"Beijing", 39.90, 116.41},
	{"Seoul", 37.57, 126.98},
	{"Tokyo", 35.68, 139.69},
	{"Sydney", -33.87, 151.21},
	{"Auckland", -36.85, 174.76},
	{"Honolulu", 21.31, -157.86},
}

/**
 * Region - The country or state an identifier names, for data files
 *
 * Stricter than Find, which is for a person typing: a file's "ind" must
 * not quietly become Indonesia, so nothing is matched by its beginning.
 * Understood, whatever the case:
 *   a country   its name ("Mexico"), an alias ("usa"), its three-letter
 *               code ("MEX") or its two-letter one ("MX")
 *   a state     its code ("US-CA", "MX-OAX"), its country then its name
 *               ("usa,california", "mexico.oaxaca"), or its name alone
 *               when only one state in the world has it
 *
 * @param id - The identifier
 * @returns *geo.Feature - The place; the pointer stays good for the
 *                         locator's life
 * @returns bool - False when nothing, or more than one thing, is meant
 */
func (l *Locator) Region(id string) (*geo.Feature, bool) {
	q := strings.ToLower(strings.TrimSpace(id))
	if q == "" {
		return nil, false
	}
	country := func(q string) *geo.Feature {
		if alias, ok := countryAliases[q]; ok {
			q = alias
		}
		for i := range l.countries {
			if c := &l.countries[i]; strings.EqualFold(c.Name, q) || strings.EqualFold(c.ID, q) {
				return c
			}
		}
		// The two letters a country's states are coded under.
		if len(q) == 2 {
			for i := range l.states {
				if s := &l.states[i]; len(s.ID) > 3 && s.ID[2] == '-' && strings.EqualFold(s.ID[:2], q) {
					for j := range l.countries {
						if strings.EqualFold(l.countries[j].Name, s.Parent) {
							return &l.countries[j]
						}
					}
					return nil
				}
			}
		}
		return nil
	}

	// The whole of it first: some names have a separator in them
	// ("Dem. Rep. Congo").
	if c := country(q); c != nil {
		return c, true
	}
	if at := strings.IndexAny(q, ",./"); at > 0 {
		c := country(strings.TrimSpace(q[:at]))
		name := strings.TrimSpace(q[at+1:])
		if c != nil && name != "" {
			for i := range l.states {
				if s := &l.states[i]; strings.EqualFold(s.Parent, c.Name) && (strings.EqualFold(s.Name, name) || strings.EqualFold(s.ID, name)) {
					return s, true
				}
			}
			return nil, false
		}
	}
	var found *geo.Feature
	for i := range l.states {
		s := &l.states[i]
		if strings.EqualFold(s.ID, q) {
			return s, true
		}
		if strings.EqualFold(s.Name, q) {
			if found != nil {
				return nil, false // two states of that name: say which country
			}
			found = s
		}
	}
	return found, found != nil
}
