// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Data Layer: Reading a File
//
// Turns a file somebody collected into a Set. Three kinds are read:
//
//   OLLIN's own JSON   an object with any of "regions", "points",
//                     "circles", "paths", "grid", "frames" (and, to dress
//                     up a GeoJSON, "geojson"). The full reference is
//                     res/docs/commands/data.txt.
//   GeoJSON           a FeatureCollection, a Feature or a bare geometry
//                     (RFC 7946: longitude first). Points become points
//                     (circles with a "radius_km" property), lines become
//                     paths, polygons become regions of their own shape.
//   CSV               a header row, then one thing per row. A "region"
//                     column makes regions; "lat" and "lon" make points,
//                     circles with "radius_km", and paths where rows
//                     share a "path" column.
//
// NOTHING IN A FILE IS TRUSTED. A file may have come from anywhere, so:
//   - it is only ever read as data: nothing in it is run, fetched or
//     followed, and no file it names is opened;
//   - every number is checked (a latitude past 90, a radius of no size,
//     a value that is not a number) and the first one wrong stops the
//     read with a message that says where;
//   - every piece of text that could reach the screen is stripped of
//     control characters and cut short, so a name cannot carry terminal
//     escape codes or flood the legend;
//   - sizes are capped (see the limits in dataset.go);
//   - OLLIN's own JSON may hold only the fields this file knows. A
//     misspelt field is an error, not a silently empty map.
// A region OLLIN does not know is left out and reported as a warning, as
// long as something else in the file can be drawn.

package dataset

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/CruzCortes/OLLIN/internal/geo"
)

// Options is what the reader is told from outside the file.
type Options struct {
	// Title replaces the file's own, when given.
	Title string
	// ValueField, TimeField and LabelField name the property (GeoJSON) or
	// column (CSV) to read each from, when it is not one of the usual
	// names.
	ValueField, TimeField, LabelField string
	// Resolve finds the country or state an identifier names ("usa",
	// "US-CA", "mexico,oaxaca"). The pointer must stay good for as long as
	// the Set is used.
	Resolve func(id string) (*geo.Feature, bool)
}

// stamp is a time as a file gave it.
type stamp struct {
	has  bool
	text string  // as it will be shown
	num  float64 // for putting stamps in order
	ok   bool    // num means something
}

// look is how one thing is to be coloured and named.
type look struct {
	value           *float64
	color, category string
	label           string
}

// dRegion, dPoint, dCircle, dPath and dGrid are the five shapes as a file
// gave them; where is the place in the file, for error messages.
type dRegion struct {
	id      string
	feature *geo.Feature // a shape the file brought; nil = look id up
	look
	t     stamp
	where string
}

type dPoint struct {
	lat, lon float64
	marker   string
	look
	t     stamp
	where string
}

type dCircle struct {
	lat, lon, km float64
	look
	t     stamp
	where string
}

// dPathPoint is one place on a path, with its time if it has one.
type dPathPoint struct {
	lat, lon float64
	t        stamp
}

type dPath struct {
	pts []dPathPoint
	look
	where string
}

type dGrid struct {
	north, west, dlat, dlon float64
	rows                    [][]*float64
	t                       stamp
	where                   string
}

// draft is a file read but not yet checked against the world.
type draft struct {
	title, note, unit string
	colors, scale     string
	keep              bool
	min, max, mid     *float64
	breaks            []float64
	categories        map[string]string
	regions           []dRegion
	points            []dPoint
	circles           []dCircle
	paths             []dPath
	grids             []dGrid
	vertices          int
}

/**
 * Read - Turns a file's contents into a Set
 *
 * A file whose name ends in ".csv", or whose first character is neither
 * "{" nor "[", is read as CSV; anything else as JSON.
 *
 * @param data - The file
 * @param name - Its name, used only to tell a CSV by its ending
 * @param opt - What the caller knows that the file does not
 * @returns *Set - The set
 * @returns error - What is wrong with the file, and where
 */
func Read(data []byte, name string, opt Options) (*Set, error) {
	if len(data) > MaxFileBytes {
		return nil, fmt.Errorf("the file is %.1f MB; at most %d MB is read", float64(len(data))/(1<<20), MaxFileBytes>>20)
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	body := bytes.TrimSpace(data)
	if len(body) == 0 {
		return nil, errors.New("the file is empty")
	}

	var d *draft
	var err error
	switch {
	case strings.HasSuffix(strings.ToLower(name), ".csv") || (body[0] != '{' && body[0] != '['):
		d, err = readCSV(body, opt)
	default:
		d, err = readJSON(body, opt)
	}
	if err != nil {
		return nil, err
	}
	if opt.Title != "" {
		d.title = opt.Title
	}
	return d.build(opt)
}

// ---------------------------------------------------------------------------
// OLLIN's own JSON
// ---------------------------------------------------------------------------

// jLook is what any thing in OLLIN's JSON may carry. The j types below
// are the file's objects, field for field.
type jLook struct {
	Value    *float64        `json:"value"`
	Color    string          `json:"color"`
	Category string          `json:"category"`
	Label    string          `json:"label"`
	T        json.RawMessage `json:"t"`
}

// look is the jLook without its time.
func (l jLook) look() look { return look{l.Value, l.Color, l.Category, l.Label} }

type jRegion struct {
	ID string `json:"id"`
	jLook
}

type jPoint struct {
	Lat    *float64 `json:"lat"`
	Lon    *float64 `json:"lon"`
	Marker string   `json:"marker"`
	jLook
}

type jCircle struct {
	Lat      *float64 `json:"lat"`
	Lon      *float64 `json:"lon"`
	RadiusKm *float64 `json:"radius_km"`
	jLook
}

type jPathPoint struct {
	Lat *float64        `json:"lat"`
	Lon *float64        `json:"lon"`
	T   json.RawMessage `json:"t"`
}

type jPath struct {
	Points   []jPathPoint `json:"points"`
	Value    *float64     `json:"value"`
	Color    string       `json:"color"`
	Category string       `json:"category"`
	Label    string       `json:"label"`
}

type jGrid struct {
	North *float64        `json:"north"`
	West  *float64        `json:"west"`
	DLat  *float64        `json:"dlat"`
	DLon  *float64        `json:"dlon"`
	Rows  [][]*float64    `json:"rows"`
	T     json.RawMessage `json:"t"`
}

// jFrame is one entry of "frames": a time and what shows at it.
type jFrame struct {
	T       json.RawMessage `json:"t"`
	Label   string          `json:"label"`
	Regions json.RawMessage `json:"regions"`
	Points  []jPoint        `json:"points"`
	Circles []jCircle       `json:"circles"`
	Grid    *jGrid          `json:"grid"`
}

// jFile is the whole of a file in OLLIN's JSON.
type jFile struct {
	Ollin      json.RawMessage   `json:"ollin"` // marks the format; accepted, not read
	Title      string            `json:"title"`
	Note       string            `json:"note"`
	Unit       string            `json:"unit"`
	Colors     string            `json:"colors"`
	Scale      string            `json:"scale"`
	Keep       bool              `json:"keep"`
	Min        *float64          `json:"min"`
	Max        *float64          `json:"max"`
	Mid        *float64          `json:"mid"`
	Breaks     []float64         `json:"breaks"`
	Categories map[string]string `json:"categories"`
	Regions    json.RawMessage   `json:"regions"`
	Points     []jPoint          `json:"points"`
	Circles    []jCircle         `json:"circles"`
	Paths      []jPath           `json:"paths"`
	Grid       *jGrid            `json:"grid"`
	Frames     []jFrame          `json:"frames"`
	GeoJSON    json.RawMessage   `json:"geojson"`
	ValueField string            `json:"value_field"`
	TimeField  string            `json:"time_field"`
	LabelField string            `json:"label_field"`
}

// strict decodes JSON that may hold only the fields its target has.
func strict(raw []byte, into any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return tidy(err)
	}
	if dec.More() {
		return errors.New("there is something after the end of the JSON")
	}
	return nil
}

// tidy puts encoding/json's errors in plain words.
func tidy(err error) error {
	msg := err.Error()
	if name, ok := strings.CutPrefix(msg, "json: unknown field "); ok {
		return fmt.Errorf("unknown field %s (the fields are listed by /agent=data and in res/docs/commands/data.txt)", name)
	}
	var syn *json.SyntaxError
	if errors.As(err, &syn) {
		return fmt.Errorf("not valid JSON at byte %d: %s", syn.Offset, syn.Error())
	}
	var typ *json.UnmarshalTypeError
	if errors.As(err, &typ) {
		return fmt.Errorf("%q should be a %s, not a %s", typ.Field, typ.Type, typ.Value)
	}
	return fmt.Errorf("not valid JSON: %s", strings.TrimPrefix(msg, "json: "))
}

/**
 * readJSON - Reads a JSON file: GeoJSON, or OLLIN's own format
 *
 * An object with a "type" is GeoJSON. Anything else is OLLIN's own and
 * may hold only the fields of jFile. What a frame holds takes the frame's
 * time unless it carries one of its own; a frame with no "t" is placed by
 * its position in the list.
 *
 * @param body - The file, trimmed; it starts with "{" or "["
 * @param opt - The caller's field names, used for GeoJSON
 * @returns *draft - What was read
 * @returns error - What is wrong, and where
 */
func readJSON(body []byte, opt Options) (*draft, error) {
	// GeoJSON is told by its "type".
	var probe struct {
		Type string `json:"type"`
	}
	if body[0] == '[' {
		return nil, errors.New("the file is a bare JSON list; it must be an object (OLLIN's format or GeoJSON)")
	}
	if err := json.Unmarshal(body, &probe); err != nil {
		return nil, tidy(err)
	}
	d := &draft{}
	if probe.Type != "" {
		return d, d.addGeoJSON(body, opt)
	}

	var f jFile
	if err := strict(body, &f); err != nil {
		return nil, err
	}
	d.title, d.note, d.unit = f.Title, f.Note, f.Unit
	d.colors, d.scale, d.keep = f.Colors, f.Scale, f.Keep
	d.min, d.max, d.mid, d.breaks, d.categories = f.Min, f.Max, f.Mid, f.Breaks, f.Categories

	add := func(where string, t stamp, regions json.RawMessage, points []jPoint, circles []jCircle, g *jGrid) error {
		if err := d.addRegions(where+"regions", regions, t); err != nil {
			return err
		}
		for i, p := range points {
			at := fmt.Sprintf("%spoints[%d]", where, i)
			lat, lon, err := place(p.Lat, p.Lon, at)
			if err != nil {
				return err
			}
			st, err := own(p.T, t, at)
			if err != nil {
				return err
			}
			d.points = append(d.points, dPoint{lat, lon, p.Marker, p.look(), st, at})
		}
		for i, c := range circles {
			at := fmt.Sprintf("%scircles[%d]", where, i)
			lat, lon, err := place(c.Lat, c.Lon, at)
			if err != nil {
				return err
			}
			if c.RadiusKm == nil {
				return fmt.Errorf("%s: needs \"radius_km\"", at)
			}
			st, err := own(c.T, t, at)
			if err != nil {
				return err
			}
			d.circles = append(d.circles, dCircle{lat, lon, *c.RadiusKm, c.look(), st, at})
		}
		if g != nil {
			at := where + "grid"
			if g.North == nil || g.West == nil || g.DLat == nil || g.DLon == nil {
				return fmt.Errorf("%s: needs \"north\", \"west\", \"dlat\" and \"dlon\"", at)
			}
			st, err := own(g.T, t, at)
			if err != nil {
				return err
			}
			d.grids = append(d.grids, dGrid{*g.North, *g.West, *g.DLat, *g.DLon, g.Rows, st, at})
		}
		return nil
	}

	if err := add("", stamp{}, f.Regions, f.Points, f.Circles, f.Grid); err != nil {
		return nil, err
	}
	for i, p := range f.Paths {
		at := fmt.Sprintf("paths[%d]", i)
		dp := dPath{look: look{p.Value, p.Color, p.Category, p.Label}, where: at}
		for j, pt := range p.Points {
			pat := fmt.Sprintf("%s.points[%d]", at, j)
			lat, lon, err := place(pt.Lat, pt.Lon, pat)
			if err != nil {
				return nil, err
			}
			st, err := stampOf(pt.T, pat)
			if err != nil {
				return nil, err
			}
			dp.pts = append(dp.pts, dPathPoint{lat, lon, st})
		}
		d.paths = append(d.paths, dp)
	}
	for i, fr := range f.Frames {
		at := fmt.Sprintf("frames[%d]", i)
		t, err := stampOf(fr.T, at)
		if err != nil {
			return nil, err
		}
		if !t.has {
			// A frame with no time is placed by its position.
			t = stamp{has: true, num: float64(i), ok: true, text: clean(fr.Label)}
		} else if fr.Label != "" {
			t.text = clean(fr.Label)
		}
		if err := add(at+".", t, fr.Regions, fr.Points, fr.Circles, fr.Grid); err != nil {
			return nil, err
		}
	}
	if len(f.GeoJSON) > 0 {
		o := opt
		if f.ValueField != "" {
			o.ValueField = f.ValueField
		}
		if f.TimeField != "" {
			o.TimeField = f.TimeField
		}
		if f.LabelField != "" {
			o.LabelField = f.LabelField
		}
		if err := d.addGeoJSON(f.GeoJSON, o); err != nil {
			return nil, fmt.Errorf("geojson: %w", err)
		}
	}
	return d, nil
}

// own is a thing's own time, or the time of the frame it sits in.
func own(raw json.RawMessage, frame stamp, where string) (stamp, error) {
	st, err := stampOf(raw, where)
	if err != nil || st.has {
		return st, err
	}
	return frame, nil
}

/**
 * addRegions - Reads "regions" into the draft
 *
 * Either a list of objects, or an object keyed by region whose values are
 * numbers, category names or objects. Keyed regions are taken in the
 * order of their keys, sorted.
 *
 * @param where - The place in the file, for error messages
 * @param raw - The JSON of "regions"; empty or null adds nothing
 * @param t - The time of the frame the regions sit in, if any
 * @returns error - What is wrong, and where
 */
func (d *draft) addRegions(where string, raw json.RawMessage, t stamp) error {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if raw[0] == '[' {
		var list []jRegion
		if err := strict(raw, &list); err != nil {
			return fmt.Errorf("%s: %w", where, err)
		}
		for i, r := range list {
			at := fmt.Sprintf("%s[%d]", where, i)
			if strings.TrimSpace(r.ID) == "" {
				return fmt.Errorf("%s: needs an \"id\" (a country or state: \"usa\", \"US-CA\", \"mexico,oaxaca\")", at)
			}
			st, err := own(r.T, t, at)
			if err != nil {
				return err
			}
			d.regions = append(d.regions, dRegion{id: r.ID, look: r.look(), t: st, where: at})
		}
		return nil
	}
	var byID map[string]json.RawMessage
	if err := json.Unmarshal(raw, &byID); err != nil {
		return fmt.Errorf("%s: must be a list or an object keyed by region", where)
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		at := fmt.Sprintf("%s[%q]", where, id)
		v := bytes.TrimSpace(byID[id])
		r := dRegion{id: id, t: t, where: at}
		switch {
		case len(v) > 0 && v[0] == '{':
			var jl jLook
			if err := strict(v, &jl); err != nil {
				return fmt.Errorf("%s: %w", at, err)
			}
			st, err := own(jl.T, t, at)
			if err != nil {
				return err
			}
			r.look, r.t = jl.look(), st
		case len(v) > 0 && v[0] == '"':
			if err := json.Unmarshal(v, &r.category); err != nil {
				return fmt.Errorf("%s: %w", at, tidy(err))
			}
		default:
			var n float64
			if err := json.Unmarshal(v, &n); err != nil {
				return fmt.Errorf("%s: must be a number, a category name or an object", at)
			}
			r.value = &n
		}
		d.regions = append(d.regions, r)
	}
	return nil
}

// ---------------------------------------------------------------------------
// GeoJSON
// ---------------------------------------------------------------------------

// gNode is any object of a GeoJSON file: a collection, a feature or a
// geometry.
type gNode struct {
	Type        string          `json:"type"`
	Features    []gNode         `json:"features"`
	Geometry    *gNode          `json:"geometry"`
	Geometries  []gNode         `json:"geometries"`
	Coordinates json.RawMessage `json:"coordinates"`
	Properties  map[string]any  `json:"properties"`
	ID          any             `json:"id"`
}

/**
 * addGeoJSON - Reads a GeoJSON document into the draft
 * @param raw - A FeatureCollection, a Feature or a bare geometry
 * @param opt - The property names to read value, time and label from
 * @returns error - What is wrong, and where
 */
func (d *draft) addGeoJSON(raw []byte, opt Options) error {
	var root gNode
	if err := json.Unmarshal(raw, &root); err != nil {
		return tidy(err)
	}
	switch root.Type {
	case "FeatureCollection":
		for i := range root.Features {
			if err := d.addFeature(&root.Features[i], fmt.Sprintf("features[%d]", i), opt); err != nil {
				return err
			}
		}
	case "Feature":
		return d.addFeature(&root, "feature", opt)
	default:
		return d.addGeometry(&root, nil, "geometry", opt)
	}
	return nil
}

/**
 * addFeature - Reads one GeoJSON Feature
 *
 * A feature with no geometry is a region named by its "id", or by its
 * "region" or "id" property; with none of them it is passed over.
 *
 * @param f - The feature
 * @param where - The place in the file, for error messages
 * @param opt - The property names to read value, time and label from
 * @returns error - What is wrong, and where
 */
func (d *draft) addFeature(f *gNode, where string, opt Options) error {
	if f.Type != "Feature" {
		return fmt.Errorf("%s: is a %q, not a Feature", where, f.Type)
	}
	if f.Geometry == nil {
		// No shape of its own: a region named by its id, if it has one.
		id := text(f.ID)
		if id == "" {
			id = prop(f.Properties, "", "region", "id")
		}
		if id == "" {
			return nil
		}
		lk, t, err := propsLook(f.Properties, where, opt)
		if err != nil {
			return err
		}
		d.regions = append(d.regions, dRegion{id: id, look: lk, t: t, where: where})
		return nil
	}
	return d.addGeometry(f.Geometry, f.Properties, where, opt)
}

/**
 * addGeometry - Reads one GeoJSON geometry
 *
 * Points become points, or circles when the properties hold "radius_km";
 * lines become paths with no times; polygons become regions of their own
 * shape, their corners counted against MaxVertices. A collection's parts
 * all take the same properties. Outlines keep their longitudes as
 * written.
 *
 * @param g - The geometry
 * @param props - The properties of the feature it belongs to, if any
 * @param where - The place in the file, for error messages
 * @param opt - The property names to read value, time and label from
 * @returns error - What is wrong, and where
 */
func (d *draft) addGeometry(g *gNode, props map[string]any, where string, opt Options) error {
	lk, t, err := propsLook(props, where, opt)
	if err != nil {
		return err
	}
	coords := func(into any) error {
		if err := json.Unmarshal(g.Coordinates, into); err != nil {
			return fmt.Errorf("%s: the coordinates of a %s are not in the shape GeoJSON gives them", where, g.Type)
		}
		return nil
	}
	point := func(c []float64) error {
		lat, lon, err := lonLat(c, where)
		if err != nil {
			return err
		}
		if km, ok := number(props["radius_km"]); ok {
			d.circles = append(d.circles, dCircle{lat, lon, km, lk, t, where})
		} else {
			d.points = append(d.points, dPoint{lat, lon, prop(props, "", "marker"), lk, t, where})
		}
		return nil
	}
	line := func(cs [][]float64) error {
		p := dPath{look: lk, where: where}
		for _, c := range cs {
			lat, lon, err := lonLat(c, where)
			if err != nil {
				return err
			}
			p.pts = append(p.pts, dPathPoint{lat: lat, lon: lon})
		}
		d.paths = append(d.paths, p)
		return nil
	}
	shape := func(polys [][][][]float64) error {
		for _, poly := range polys {
			for _, ring := range poly {
				d.vertices += len(ring)
				for _, c := range ring {
					if _, _, err := lonLat(c, where); err != nil {
						return err
					}
				}
			}
		}
		if d.vertices > MaxVertices {
			return fmt.Errorf("the outlines have more than %d corners between them; simplify them first", MaxVertices)
		}
		f := &geo.Feature{Name: lk.label, Geometry: polys, BBox: geo.BBox(polys), Centroid: geo.Centroid(polys)}
		d.regions = append(d.regions, dRegion{feature: f, look: lk, t: t, where: where})
		return nil
	}

	switch g.Type {
	case "Point":
		var c []float64
		if err := coords(&c); err != nil {
			return err
		}
		return point(c)
	case "MultiPoint":
		var cs [][]float64
		if err := coords(&cs); err != nil {
			return err
		}
		for _, c := range cs {
			if err := point(c); err != nil {
				return err
			}
		}
	case "LineString":
		var cs [][]float64
		if err := coords(&cs); err != nil {
			return err
		}
		return line(cs)
	case "MultiLineString":
		var ls [][][]float64
		if err := coords(&ls); err != nil {
			return err
		}
		for _, cs := range ls {
			if err := line(cs); err != nil {
				return err
			}
		}
	case "Polygon":
		var poly [][][]float64
		if err := coords(&poly); err != nil {
			return err
		}
		return shape([][][][]float64{poly})
	case "MultiPolygon":
		var polys [][][][]float64
		if err := coords(&polys); err != nil {
			return err
		}
		return shape(polys)
	case "GeometryCollection":
		for i := range g.Geometries {
			if err := d.addGeometry(&g.Geometries[i], props, where, opt); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("%s: %q is not a kind of GeoJSON geometry", where, g.Type)
	}
	return nil
}

// lonLat reads a GeoJSON position: longitude first.
func lonLat(c []float64, where string) (lat, lon float64, err error) {
	if len(c) < 2 {
		return 0, 0, fmt.Errorf("%s: a position needs a longitude and a latitude", where)
	}
	return place(&c[1], &c[0], where)
}

/**
 * propsLook - How a GeoJSON feature is to be coloured, named and timed
 * @param props - The feature's properties
 * @param where - The place in the file, for error messages
 * @param opt - The property names asked for, in place of the usual ones
 * @returns look - Value, colour, category and label
 * @returns stamp - Its time, if it has one
 * @returns error - A time that is neither a number nor text
 */
func propsLook(props map[string]any, where string, opt Options) (look, stamp, error) {
	var lk look
	if v, ok := number(find(props, opt.ValueField, "value")); ok {
		lk.value = &v
	}
	lk.color = prop(props, "", "color", "colour")
	lk.category = prop(props, "", "category")
	lk.label = prop(props, opt.LabelField, "label", "name", "title")
	t, err := stampAny(find(props, opt.TimeField, "t", "time", "datetime", "date", "timestamp"), where)
	return lk, t, err
}

/**
 * find - The first of a feature's properties to be there
 *
 * The names are tried as written first, then whatever their case. A
 * property that is null counts as not there.
 *
 * @param props - The feature's properties
 * @param asked - The one name to look for, when the caller gave one
 * @param usual - The names to look for otherwise, in order
 * @returns any - The property's value, or nil
 */
func find(props map[string]any, asked string, usual ...string) any {
	if asked != "" {
		usual = []string{asked}
	}
	for _, want := range usual {
		if v, ok := props[want]; ok && v != nil {
			return v
		}
	}
	for _, want := range usual {
		for k, v := range props {
			if v != nil && strings.EqualFold(k, want) {
				return v
			}
		}
	}
	return nil
}

// prop is find, with what it finds as a word.
func prop(props map[string]any, asked string, usual ...string) string {
	return text(find(props, asked, usual...))
}

// text is a JSON value as a word: a string as it is, a number in digits.
func text(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}

// number is a JSON value as a number: a number, or a string that
// strconv.ParseFloat reads (which takes "NaN" and "Inf" too).
func number(v any) (float64, bool) {
	switch v := v.(type) {
	case float64:
		return v, true
	case string:
		n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return n, err == nil
	}
	return 0, false
}

// ---------------------------------------------------------------------------
// CSV
// ---------------------------------------------------------------------------

// The columns a CSV may have, by any of these names.
var csvColumns = map[string][]string{
	"region":   {"region", "id", "code", "state", "country", "iso", "fips"},
	"lat":      {"lat", "latitude", "y"},
	"lon":      {"lon", "lng", "long", "longitude", "x"},
	"radius":   {"radius_km", "radius"},
	"value":    {"value"},
	"label":    {"label", "name", "title"},
	"t":        {"t", "time", "datetime", "date", "timestamp"},
	"color":    {"color", "colour"},
	"category": {"category"},
	"marker":   {"marker"},
	"path":     {"path", "track"},
}

/**
 * readCSV - Reads a CSV file
 *
 * The header row says which column is which (csvColumns). A row with a
 * latitude and a longitude is a point, a circle when it has a radius, or
 * the next point of a path when it names one; any other row must name a
 * region. Blank rows are passed over.
 *
 * @param body - The file, trimmed
 * @param opt - The columns to read value, time and label from
 * @returns *draft - What was read
 * @returns error - What is wrong, and in which row
 */
func readCSV(body []byte, opt Options) (*draft, error) {
	r := csv.NewReader(bytes.NewReader(body))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	r.TrimLeadingSpace = true
	rows, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("not a readable CSV: %s", err)
	}
	if len(rows) < 2 {
		return nil, errors.New("a CSV needs a header row and at least one row of data")
	}

	col := map[string]int{}
	header := rows[0]
	pick := func(key, asked string) {
		names := csvColumns[key]
		if asked != "" {
			names = []string{asked}
		}
		for _, want := range names {
			for i, h := range header {
				if strings.EqualFold(strings.TrimSpace(h), want) {
					col[key] = i
					return
				}
			}
		}
	}
	for key := range csvColumns {
		switch key {
		case "value":
			pick(key, opt.ValueField)
		case "t":
			pick(key, opt.TimeField)
		case "label":
			pick(key, opt.LabelField)
		default:
			pick(key, "")
		}
	}
	_, hasLat := col["lat"]
	_, hasLon := col["lon"]
	_, hasRegion := col["region"]
	if !(hasLat && hasLon) && !hasRegion {
		return nil, errors.New("the CSV needs a \"lat\" and a \"lon\" column, or a \"region\" column (its header row has neither)")
	}
	for _, f := range []struct{ asked, key string }{{opt.ValueField, "value"}, {opt.TimeField, "t"}, {opt.LabelField, "label"}} {
		if _, ok := col[f.key]; f.asked != "" && !ok {
			return nil, fmt.Errorf("the CSV has no column named %q", f.asked)
		}
	}

	d := &draft{}
	tracks := map[string]int{}
	for n, row := range rows[1:] {
		where := fmt.Sprintf("row %d", n+2)
		cell := func(key string) string {
			if i, ok := col[key]; ok && i < len(row) {
				return strings.TrimSpace(row[i])
			}
			return ""
		}
		num := func(key string) (*float64, error) {
			s := cell(key)
			if s == "" {
				return nil, nil
			}
			v, err := strconv.ParseFloat(s, 64)
			if err != nil {
				return nil, fmt.Errorf("%s: %q in the %s column is not a number", where, s, header[col[key]])
			}
			return &v, nil
		}
		blank := true
		for _, c := range row {
			blank = blank && strings.TrimSpace(c) == ""
		}
		if blank {
			continue
		}

		value, err := num("value")
		if err != nil {
			return nil, err
		}
		lk := look{value, cell("color"), cell("category"), cell("label")}
		t := stampText(cell("t"))

		latP, err := num("lat")
		if err != nil {
			return nil, err
		}
		lonP, err := num("lon")
		if err != nil {
			return nil, err
		}
		if latP == nil || lonP == nil {
			id := cell("region")
			if id == "" {
				return nil, fmt.Errorf("%s: has no place (no latitude and longitude, no region)", where)
			}
			d.regions = append(d.regions, dRegion{id: id, look: lk, t: t, where: where})
			continue
		}
		lat, lon, err := place(latP, lonP, where)
		if err != nil {
			return nil, err
		}
		km, err := num("radius")
		if err != nil {
			return nil, err
		}
		switch track := cell("path"); {
		case track != "":
			i, ok := tracks[track]
			if !ok {
				i = len(d.paths)
				tracks[track] = i
				if lk.label == "" {
					lk.label = track
				}
				d.paths = append(d.paths, dPath{look: lk, where: where})
			}
			d.paths[i].pts = append(d.paths[i].pts, dPathPoint{lat, lon, t})
		case km != nil:
			d.circles = append(d.circles, dCircle{lat, lon, *km, lk, t, where})
		default:
			d.points = append(d.points, dPoint{lat, lon, cell("marker"), lk, t, where})
		}
	}
	return d, nil
}

// ---------------------------------------------------------------------------
// Checking what was read
// ---------------------------------------------------------------------------

/**
 * place - Checks a latitude and a longitude
 *
 * Latitude must be within -90 to 90 and longitude within -180 to 360; a
 * longitude past 180 is brought back by a full turn.
 *
 * @param latP, lonP - The two as read; nil for one that was not given
 * @param where - The place in the file, for error messages
 * @returns lat, lon - Degrees, the longitude within -180 to 180
 * @returns err - What is wrong, and where
 */
func place(latP, lonP *float64, where string) (lat, lon float64, err error) {
	if latP == nil || lonP == nil {
		return 0, 0, fmt.Errorf("%s: needs \"lat\" and \"lon\"", where)
	}
	lat, lon = *latP, *lonP
	if math.IsNaN(lat) || math.IsNaN(lon) || math.IsInf(lat, 0) || math.IsInf(lon, 0) {
		return 0, 0, fmt.Errorf("%s: the latitude and longitude must be numbers", where)
	}
	if lat < -90 || lat > 90 {
		if lon >= -90 && lon <= 90 && lat >= -180 && lat <= 360 {
			return 0, 0, fmt.Errorf("%s: latitude %g is out of range (-90 to 90); are latitude and longitude swapped?", where, lat)
		}
		return 0, 0, fmt.Errorf("%s: latitude %g is out of range (-90 to 90)", where, lat)
	}
	if lon < -180 || lon > 360 {
		return 0, 0, fmt.Errorf("%s: longitude %g is out of range (-180 to 180, or 0 to 360)", where, lon)
	}
	if lon > 180 {
		lon -= 360
	}
	return lat, lon, nil
}

// clean makes a piece of a file's text safe and short enough to show: no
// control characters (a name must not carry terminal escape codes), runs
// of space made one, cut at maxText runes.
func clean(s string) string {
	var b strings.Builder
	n, space := 0, false
	for _, r := range strings.TrimSpace(s) {
		if unicode.IsSpace(r) {
			space = true
			continue
		}
		if unicode.IsControl(r) || !unicode.IsPrint(r) || r == unicode.ReplacementChar {
			continue
		}
		if space && n > 0 {
			b.WriteByte(' ')
			n++
		}
		space = false
		if n >= maxText {
			break
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimRight(b.String(), " ")
}

// Layouts a time may be written in, most exact first.
var timeLayouts = []string{
	time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04Z07:00", "2006-01-02T15:04",
	"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02", "2006-01", "15:04",
}

// stampOf reads a "t" from its JSON; none or null is no time.
func stampOf(raw json.RawMessage, where string) (stamp, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return stamp{}, nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return stamp{}, fmt.Errorf("%s: \"t\" is not valid JSON", where)
	}
	return stampAny(v, where)
}

// stampAny reads a time from a decoded JSON value: a number or text.
func stampAny(v any, where string) (stamp, error) {
	switch v := v.(type) {
	case nil:
		return stamp{}, nil
	case float64:
		return stampNumber(v), nil
	case string:
		return stampText(v), nil
	}
	return stamp{}, fmt.Errorf("%s: a time must be a number or a piece of text", where)
}

// stampNumber reads a time given as a number. Large ones are taken for
// seconds or milliseconds since 1970, which is how feeds write instants;
// anything else is just a position in line (a year, a step, an hour).
func stampNumber(v float64) stamp {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return stamp{}
	}
	switch {
	case v >= 1e11 && v < 1e14:
		return stamp{true, time.UnixMilli(int64(v)).UTC().Format("2006-01-02 15:04"), v / 1000, true}
	case v >= 1e9 && v < 1e11:
		return stamp{true, time.Unix(int64(v), 0).UTC().Format("2006-01-02 15:04"), v, true}
	}
	return stamp{true, strconv.FormatFloat(v, 'f', -1, 64), v, true}
}

// stampText reads a time given as text: a date or a clock time where it
// is one, a number where it is one, otherwise a label that has no place
// in line but the place the file gives it.
func stampText(s string) stamp {
	s = clean(s)
	if s == "" {
		return stamp{}
	}
	for _, layout := range timeLayouts {
		if at, err := time.Parse(layout, s); err == nil {
			// An instant is shown the short way; a bare date or a bare
			// clock time as it was written.
			if strings.Contains(layout, "15") && strings.Contains(layout, "2006") {
				s = at.Format("2006-01-02 15:04")
			}
			return stamp{true, s, float64(at.Unix()), true}
		}
	}
	if v, err := strconv.ParseFloat(s, 64); err == nil {
		return stampNumber(v)
	}
	return stamp{true, s, 0, false}
}

// ---------------------------------------------------------------------------
// From a draft to a Set
// ---------------------------------------------------------------------------

/**
 * build - Checks a draft and makes the Set of it
 *
 * In turn: the count limits, the timeline, one scale from every value in
 * the file, then each shape checked and given its tone and its frame,
 * and last the legend, which is cut at ten rows.
 *
 * @param opt - The caller's options; Resolve finds regions named by id
 * @returns *Set - The set
 * @returns error - What is wrong, and where
 */
func (d *draft) build(opt Options) (*Set, error) {
	if n := len(d.regions) + len(d.points) + len(d.circles); n > MaxItems {
		return nil, fmt.Errorf("the file has %d regions, points and circles; at most %d are drawn. Thin it out or sum it up first", n, MaxItems)
	}
	total := 0
	for _, p := range d.paths {
		total += len(p.pts)
	}
	if total > MaxPathPoints {
		return nil, fmt.Errorf("the paths have %d points between them; at most %d", total, MaxPathPoints)
	}

	s := &Set{Title: clean(d.title), Note: clean(d.note), Unit: clean(d.unit), Keep: d.keep}

	// The timeline: every time anything carries, in order.
	var stamps []stamp
	note := func(t stamp) {
		if t.has {
			stamps = append(stamps, t)
		}
	}
	for _, r := range d.regions {
		note(r.t)
	}
	for _, p := range d.points {
		note(p.t)
	}
	for _, c := range d.circles {
		note(c.t)
	}
	for _, g := range d.grids {
		note(g.t)
	}
	for _, p := range d.paths {
		for _, pt := range p.pts {
			note(pt.t)
		}
	}
	frameOf, labels, err := timeline(stamps)
	if err != nil {
		return nil, err
	}
	s.Frames = labels
	frame := func(t stamp) int32 {
		if !t.has {
			return -1
		}
		return frameOf(t)
	}

	// The scale: one for the whole file.
	var values []float64
	take := func(v *float64, where string) error {
		if v == nil {
			return nil
		}
		if math.IsNaN(*v) || math.IsInf(*v, 0) {
			return fmt.Errorf("%s: the value is not a number", where)
		}
		values = append(values, *v)
		return nil
	}
	for _, r := range d.regions {
		if err := take(r.value, r.where); err != nil {
			return nil, err
		}
	}
	for _, p := range d.points {
		if err := take(p.value, p.where); err != nil {
			return nil, err
		}
	}
	for _, c := range d.circles {
		if err := take(c.value, c.where); err != nil {
			return nil, err
		}
	}
	for _, p := range d.paths {
		if err := take(p.value, p.where); err != nil {
			return nil, err
		}
	}
	cells := 0
	for _, g := range d.grids {
		if len(g.rows) == 0 || len(g.rows[0]) == 0 {
			return nil, fmt.Errorf("%s: has no rows", g.where)
		}
		for y, row := range g.rows {
			if len(row) != len(g.rows[0]) {
				return nil, fmt.Errorf("%s: row %d has %d cells and the first has %d; every row must be as long", g.where, y, len(row), len(g.rows[0]))
			}
			for _, v := range row {
				if v != nil && *v != 0 {
					if err := take(v, g.where); err != nil {
						return nil, err
					}
				}
			}
			cells += len(row)
		}
		if cells > MaxGridCells {
			return nil, fmt.Errorf("the grids have more than %d cells between them; use a coarser grid or fewer time steps", MaxGridCells)
		}
		switch {
		case g.dlat <= 0 || g.dlon <= 0 || g.dlat > 90 || g.dlon > 180:
			return nil, fmt.Errorf("%s: \"dlat\" and \"dlon\" are the degrees one cell spans, and must be more than 0", g.where)
		case g.north > 90 || g.north-g.dlat*float64(len(g.rows)) < -90.0001:
			return nil, fmt.Errorf("%s: runs from latitude %g to %g, off the Earth (\"north\" is the top edge; rows go south)", g.where, g.north, g.north-g.dlat*float64(len(g.rows)))
		case g.west < -180 || g.west > 360 || g.dlon*float64(len(g.rows[0])) > 360.0001:
			return nil, fmt.Errorf("%s: \"west\" must be a longitude and the grid no wider than the Earth", g.where)
		}
	}
	sc, err := d.scaleFor(values)
	if err != nil {
		return nil, err
	}

	// Colours.
	cats := map[string]uint8{}
	var catOrder []string
	tone := func(lk look, where string) (uint8, error) {
		if lk.color != "" {
			t := namedTone(lk.color)
			if t == 0 {
				return 0, fmt.Errorf("%s: no colour is called %q (there are: %s)", where, clean(lk.color), strings.Join(ColourNames(), ", "))
			}
			return t, nil
		}
		if name := clean(lk.category); name != "" {
			if t, ok := cats[name]; ok {
				return t, nil
			}
			t := uint8(0)
			for k, v := range d.categories {
				if clean(k) == name {
					if t = namedTone(v); t == 0 {
						return 0, fmt.Errorf("categories: no colour is called %q (there are: %s)", clean(v), strings.Join(ColourNames(), ", "))
					}
				}
			}
			if t == 0 {
				t = namedTone(named[len(catOrder)%autoColours].name)
			}
			cats[name], catOrder = t, append(catOrder, name)
			return t, nil
		}
		if lk.value != nil && sc.has {
			return sc.tone(*lk.value), nil
		}
		return toneAccent, nil
	}

	// Regions.
	index := map[*geo.Feature]int32{}
	unknown := map[string]bool{}
	var unknownOrder []string
	for _, r := range d.regions {
		f := r.feature
		if f == nil {
			var ok bool
			if opt.Resolve != nil {
				f, ok = opt.Resolve(r.id)
			}
			if !ok || f == nil {
				if id := clean(r.id); !unknown[id] {
					unknown[id], unknownOrder = true, append(unknownOrder, id)
				}
				continue
			}
		}
		t, err := tone(r.look, r.where)
		if err != nil {
			return nil, err
		}
		fi, ok := index[f]
		if !ok {
			fi = int32(len(s.features))
			index[f] = fi
			s.features = append(s.features, f)
		}
		s.regions = append(s.regions, region{fi, frame(r.t), t})
	}
	if n := len(unknownOrder); n > 0 {
		shown := unknownOrder
		if n > 6 {
			shown = append(append([]string(nil), unknownOrder[:6]...), "...")
		}
		s.Warnings = append(s.Warnings, fmt.Sprintf("%d %s not recognised and left out: %s", n, plural(n, "region", "regions"), strings.Join(shown, ", ")))
	}

	// Points.
	for _, p := range d.points {
		t, err := tone(p.look, p.where)
		if err != nil {
			return nil, err
		}
		glyph, ok := markers[strings.ToLower(strings.TrimSpace(p.marker))]
		if !ok {
			return nil, fmt.Errorf("%s: no marker is called %q (there are: dot, triangle, square, diamond, cross)", p.where, clean(p.marker))
		}
		s.points = append(s.points, point{geo.UnitVector(p.lat, p.lon), frame(p.t), t, glyph, clean(p.label)})
	}

	// Circles.
	for _, c := range d.circles {
		if math.IsNaN(c.km) || c.km <= 0 || c.km > 20000 {
			return nil, fmt.Errorf("%s: a radius must be more than 0 and at most 20,000 km (got %g)", c.where, c.km)
		}
		t, err := tone(c.look, c.where)
		if err != nil {
			return nil, err
		}
		s.circles = append(s.circles, circle{geo.UnitVector(c.lat, c.lon), c.km / earthKm, frame(c.t), t, clean(c.label), c.lat, c.lon})
	}

	// Paths.
	timed := len(s.Frames) > 0
	longest := 0
	for _, p := range d.paths {
		longest = max(longest, len(p.pts))
	}
	if !timed && longest > 1 {
		// Nothing in the file has a time: a path is then drawn from its
		// first point to its last, which is what a path is for.
		steps := min(longest, MaxFrames)
		s.Frames = make([]string, steps)
	}
	for _, p := range d.paths {
		if len(p.pts) == 0 {
			return nil, fmt.Errorf("%s: has no points", p.where)
		}
		t, err := tone(p.look, p.where)
		if err != nil {
			return nil, err
		}
		out := path{tone: t, label: clean(p.label)}
		at := int32(0)
		for i, pt := range p.pts {
			switch {
			case pt.t.has:
				// A point never comes before the one it follows.
				at = max(at, frameOf(pt.t))
			case !timed && len(p.pts) > 1:
				at = int32(i * (len(s.Frames) - 1) / (longest - 1))
			}
			out.pts = append(out.pts, geo.UnitVector(pt.lat, pt.lon))
			out.at = append(out.at, at)
		}
		s.paths = append(s.paths, out)
	}

	// Grids.
	for _, g := range d.grids {
		out := grid{frame: frame(g.t), north: g.north, west: g.west, dlat: g.dlat, dlon: g.dlon, w: len(g.rows[0]), h: len(g.rows)}
		out.tones = make([]uint8, out.w*out.h)
		for y, row := range g.rows {
			for x, v := range row {
				if v != nil && *v != 0 && sc.has {
					out.tones[y*out.w+x] = sc.tone(*v)
				}
			}
		}
		s.grids = append(s.grids, out)
	}

	if len(s.regions)+len(s.points)+len(s.circles)+len(s.paths)+len(s.grids) == 0 {
		if len(unknownOrder) > 0 {
			return nil, fmt.Errorf("none of the file's regions is one OLLIN knows (%s). Use a country or state: \"usa\", \"US-CA\", \"mexico,oaxaca\"", strings.Join(unknownOrder[:min(6, len(unknownOrder))], ", "))
		}
		return nil, errors.New("the file places nothing: it needs regions, points, circles, paths or a grid")
	}

	// The legend: the classes values fall in, then the categories.
	if sc.has {
		s.Legend = append(s.Legend, sc.legend()...)
	}
	for _, name := range catOrder {
		s.Legend = append(s.Legend, Key{cats[name], name})
	}
	if len(s.Legend) > 10 {
		s.Legend = s.Legend[:10]
	}
	return s, nil
}

// earthKm is the Earth's mean radius.
const earthKm = 6371.0

// plural is one for a count of 1 and many otherwise.
func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

/**
 * timeline - Puts the stamps a file carries in order, a frame for each
 *
 * When every one is a date or a number they are sorted. When any is only
 * a label ("Mon", "landfall") they stay in the order they are handed in,
 * which is build's: regions, points, circles, grids, then paths.
 *
 * @param stamps - Every time in the file
 * @returns frameOf - The frame of a stamp that was among them
 * @returns labels - A label per frame
 * @returns err - More than MaxFrames different times
 */
func timeline(stamps []stamp) (frameOf func(stamp) int32, labels []string, err error) {
	if len(stamps) == 0 {
		return func(stamp) int32 { return -1 }, nil, nil
	}
	sortable := true
	for _, t := range stamps {
		sortable = sortable && t.ok
	}
	if sortable {
		byNum := map[float64]string{}
		var nums []float64
		for _, t := range stamps {
			if _, ok := byNum[t.num]; !ok {
				byNum[t.num] = t.text
				nums = append(nums, t.num)
			}
		}
		if len(nums) > MaxFrames {
			return nil, nil, fmt.Errorf("the file has %d time steps; at most %d are played. Thin them out first", len(nums), MaxFrames)
		}
		sort.Float64s(nums)
		at := make(map[float64]int32, len(nums))
		for i, n := range nums {
			at[n] = int32(i)
			labels = append(labels, byNum[n])
		}
		return func(t stamp) int32 { return at[t.num] }, labels, nil
	}
	at := map[string]int32{}
	for _, t := range stamps {
		if _, ok := at[t.text]; !ok {
			at[t.text] = int32(len(labels))
			labels = append(labels, t.text)
		}
	}
	if len(labels) > MaxFrames {
		return nil, nil, fmt.Errorf("the file has %d time steps; at most %d are played. Thin them out first", len(labels), MaxFrames)
	}
	return func(t stamp) int32 { return at[t.text] }, labels, nil
}

// scale sorts values into classes, each a step of one ramp.
type scale struct {
	has    bool
	ramp   int
	breaks []float64 // class i holds values from breaks[i-1] up to breaks[i]
}

// classes is how many classes the scale has: one more than its breaks.
func (sc scale) classes() int { return len(sc.breaks) + 1 }

// step is the ramp step of a class: the classes are spread over the whole
// ramp, so two classes are its two ends.
func (sc scale) step(class int) int {
	if sc.classes() == 1 {
		return rampSteps - 1
	}
	return (class*(rampSteps-1) + (sc.classes()-1)/2) / (sc.classes() - 1)
}

// tone is the tone of a value: a value on a break is in the class above.
func (sc scale) tone(v float64) uint8 {
	class := 0
	for class < len(sc.breaks) && v >= sc.breaks[class] {
		class++
	}
	return rampTone(sc.ramp, sc.step(class))
}

// legend is a row of the key per class, lowest first.
func (sc scale) legend() []Key {
	keys := make([]Key, 0, sc.classes())
	for c := 0; c < sc.classes(); c++ {
		var txt string
		switch {
		case sc.classes() == 1:
			txt = "all values"
		case c == 0:
			txt = "under " + figure(sc.breaks[0])
		case c == sc.classes()-1:
			txt = figure(sc.breaks[c-1]) + " and over"
		default:
			txt = figure(sc.breaks[c-1]) + " to " + figure(sc.breaks[c])
		}
		keys = append(keys, Key{rampTone(sc.ramp, sc.step(c)), txt})
	}
	return keys
}

// figure writes a number the short way: three figures that matter, with
// K, M or B for thousands, millions and billions.
func figure(v float64) string {
	// The steps are where three figures round up to the next thousand,
	// so 999.9 is "1K" and never "1e+03".
	a, suffix := math.Abs(v), ""
	switch {
	case a >= 999.5e6:
		v, suffix = v/1e9, "B"
	case a >= 999.5e3:
		v, suffix = v/1e6, "M"
	case a >= 999.5:
		v, suffix = v/1e3, "K"
	}
	if math.Abs(v) >= 999.5 { // past the billions: no more suffixes
		return strconv.FormatFloat(v, 'f', 0, 64) + suffix
	}
	return strconv.FormatFloat(v, 'g', 3, 64) + suffix
}

/**
 * scaleFor - Works out the file's scale
 *
 * The file's own "breaks" are used as they are. Otherwise "quantile"
 * breaks at each fifth of the sorted values (fewer classes when values
 * repeat), and "equal" cuts min to max into five; on the diverging ramp
 * that range is first made even about "mid".
 *
 * @param values - Every value in the file
 * @returns scale - The scale; has is false for a file with no values
 * @returns error - A ramp or a scale there is not, or breaks out of order
 */
func (d *draft) scaleFor(values []float64) (scale, error) {
	sc := scale{}
	name := strings.ToLower(strings.TrimSpace(d.colors))
	if name == "" {
		name = "heat"
	}
	sc.ramp = -1
	for i, r := range ramps {
		if r.name == name {
			sc.ramp = i
		}
	}
	if sc.ramp < 0 {
		return sc, fmt.Errorf("\"colors\": there is no %q (there are: %s)", clean(d.colors), strings.Join(RampNames(), ", "))
	}
	how := strings.ToLower(strings.TrimSpace(d.scale))
	if how != "" && how != "equal" && how != "quantile" {
		return sc, fmt.Errorf("\"scale\": there is no %q (there are: equal, quantile)", clean(d.scale))
	}
	if len(values) == 0 {
		return sc, nil
	}
	sc.has = true

	if len(d.breaks) > 0 {
		if len(d.breaks) > rampSteps-1 {
			return sc, fmt.Errorf("\"breaks\": at most %d, which makes %d classes", rampSteps-1, rampSteps)
		}
		for i, b := range d.breaks {
			if math.IsNaN(b) || (i > 0 && b <= d.breaks[i-1]) {
				return sc, errors.New("\"breaks\": must be numbers, each larger than the one before")
			}
		}
		sc.breaks = d.breaks
		return sc, nil
	}

	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	lo, hi := sorted[0], sorted[len(sorted)-1]
	if d.min != nil {
		lo = *d.min
	}
	if d.max != nil {
		hi = *d.max
	}
	if name == "diverging" {
		// Both sides of the middle get the same room, so the neutral
		// colour sits on it.
		mid := 0.0
		if d.mid != nil {
			mid = *d.mid
		}
		half := math.Max(math.Abs(hi-mid), math.Abs(lo-mid))
		lo, hi = mid-half, mid+half
	}
	if !(hi > lo) {
		return sc, nil // every value the same: one class
	}
	if how == "quantile" {
		for k := 1; k < rampSteps; k++ {
			b := sorted[k*len(sorted)/rampSteps]
			if b > sorted[0] && (len(sc.breaks) == 0 || b > sc.breaks[len(sc.breaks)-1]) {
				sc.breaks = append(sc.breaks, b)
			}
		}
		return sc, nil
	}
	for k := 1; k < rampSteps; k++ {
		sc.breaks = append(sc.breaks, lo+(hi-lo)*float64(k)/rampSteps)
	}
	return sc, nil
}
