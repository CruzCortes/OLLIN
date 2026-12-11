// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Data Layer: tests
//
// Reads small files in each format and checks what Trace draws of them on
// a flat one-degree map: the five shapes, frames and keep, scales and
// legends, what is refused and why, and that text is made safe.

package dataset

import (
	"math"
	"strings"
	"testing"

	"github.com/CruzCortes/OLLIN/internal/geo"
)

// west and east are a world of two square countries, for looking regions
// up in.
var (
	west = &geo.Feature{ID: "WST", Name: "Westland", BBox: [4]float64{-20, -10, 0, 10}, Centroid: [2]float64{-10, 0},
		Geometry: [][][][]float64{{{{-20, -10}, {0, -10}, {0, 10}, {-20, 10}, {-20, -10}}}}}
	east = &geo.Feature{ID: "EST", Name: "Eastland", BBox: [4]float64{0, -10, 20, 10}, Centroid: [2]float64{10, 0},
		Geometry: [][][][]float64{{{{0, -10}, {20, -10}, {20, 10}, {0, 10}, {0, -10}}}}}
)

// resolve finds west or east by code or name, as Options.Resolve.
func resolve(id string) (*geo.Feature, bool) {
	switch strings.ToLower(id) {
	case "wst", "westland":
		return west, true
	case "est", "eastland":
		return east, true
	}
	return nil, false
}

// read is Read on a JSON text with the two-country world; it fails the
// test on an error.
func read(t *testing.T, text string) *Set {
	t.Helper()
	s, err := Read([]byte(text), "file.json", Options{Resolve: resolve})
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return s
}

// flat is a view in which column x, row y shows longitude x-30, latitude
// 15-y: a plain map, one degree a cell.
func flat() View {
	const w, h = 60, 30
	v := View{W: w, H: h, Span: 1, Places: make([]float32, 2*w*h)}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v.Places[2*(y*w+x)], v.Places[2*(y*w+x)+1] = float32(15-y), float32(x-30)
		}
	}
	v.Point = func(u [3]float64) (int, int, bool) {
		lat := math.Asin(u[1]) * 180 / math.Pi
		lon := math.Atan2(u[2], u[0]) * 180 / math.Pi
		return int(math.Round(lon)) + 30, 15 - int(math.Round(lat)), true
	}
	return v
}

// at is what the layer drew in one cell: the last mark there.
func at(marks []Mark, x, y int) (Mark, bool) {
	for i := len(marks) - 1; i >= 0; i-- {
		if marks[i].X == x && marks[i].Y == y {
			return marks[i], true
		}
	}
	return Mark{}, false
}

// TestRegionsByValueAndCategory: regions keyed by id fill their own ground
// with the two ends of the ramp and a five-row legend; categories take a
// listed or a dealt colour, and an unknown region is a warning.
func TestRegionsByValueAndCategory(t *testing.T) {
	s := read(t, `{"title":"Rates","unit":"%","regions":{"WST":10,"EST":90}}`)
	marks := s.Trace(flat(), 0, &Cache{})
	lo, ok1 := at(marks, 20, 15) // 10W 0N: Westland
	hi, ok2 := at(marks, 40, 15) // 10E 0N: Eastland
	if !ok1 || !ok2 || !lo.Fill || lo.Glyph != glyphFill {
		t.Fatalf("regions are not filled: %+v %+v", lo, hi)
	}
	if lo.Tone != rampTone(0, 0) || hi.Tone != rampTone(0, rampSteps-1) {
		t.Errorf("tones %d and %d, want the two ends of the heat ramp", lo.Tone, hi.Tone)
	}
	if _, ok := at(marks, 55, 15); ok {
		t.Error("ground outside every region is coloured")
	}
	if len(s.Legend) != rampSteps || s.Legend[0].Text != "under 26" || s.Unit != "%" {
		t.Errorf("legend %+v unit %q", s.Legend, s.Unit)
	}

	s = read(t, `{"categories":{"A":"blue"},"regions":[{"id":"westland","category":"A"},{"id":"EST","category":"B"},{"id":"nowhere","category":"A"}]}`)
	marks = s.Trace(flat(), 0, &Cache{})
	a, _ := at(marks, 20, 15)
	b, _ := at(marks, 40, 15)
	if a.Tone != namedTone("blue") || b.Tone == a.Tone || b.Tone == 0 {
		t.Errorf("category tones %d and %d", a.Tone, b.Tone)
	}
	if len(s.Legend) != 2 || s.Legend[0].Text != "A" {
		t.Errorf("legend %+v", s.Legend)
	}
	if len(s.Warnings) != 1 || !strings.Contains(s.Warnings[0], "nowhere") {
		t.Errorf("warnings %v", s.Warnings)
	}
}

// TestFramesPathsAndCircles: a timed path grows behind its head, a timed
// circle shows in its own frame only, an untimed point always shows with
// its name, an untimed path makes its own steps, and keep keeps.
func TestFramesPathsAndCircles(t *testing.T) {
	s := read(t, `{
	  "paths":[{"label":"Storm","points":[
	     {"lat":0,"lon":-20,"t":"2026-09-01T00:00Z"},{"lat":0,"lon":-10,"t":"2026-09-01T12:00Z"},{"lat":0,"lon":0,"t":"2026-09-02T00:00Z"}]}],
	  "circles":[{"lat":0,"lon":-20,"radius_km":667,"t":"2026-09-01T00:00Z"},{"lat":0,"lon":0,"radius_km":667,"t":"2026-09-02T00:00Z"}],
	  "points":[{"lat":5,"lon":15,"label":"Port","marker":"square"}]}`)
	if !s.Animated() || s.Steps() != 3 || s.FrameLabel(1) != "2026-09-01 12:00" {
		t.Fatalf("frames %q", s.Frames)
	}
	v := flat()
	c := &Cache{}
	first, last := s.Trace(v, 0, c), s.Trace(v, 2, c)

	// The path grows; its head is where it has got to.
	if m, ok := at(first, 10, 15); !ok || m.Glyph != glyphHead {
		t.Errorf("first frame: head %+v", m)
	}
	if _, ok := at(first, 20, 15); ok {
		t.Error("the path is drawn ahead of its time")
	}
	if m, ok := at(last, 22, 15); !ok || m.Glyph != '─' {
		t.Errorf("last frame: the line behind the head is %+v", m)
	}
	if m, _ := at(last, 30, 15); m.Glyph != glyphHead {
		t.Errorf("last frame: head %+v", m)
	}
	// A circle shows in its own frame only: 667 km is 6 degrees.
	if m, ok := at(first, 10, 13); !ok || !m.Fill {
		t.Errorf("first frame: inside the circle %+v", m)
	}
	if m, ok := at(first, 10, 10); !ok || m.Glyph != glyphRing {
		t.Errorf("first frame: the circle's edge %+v", m)
	}
	if _, ok := at(last, 10, 13); ok {
		t.Error("the first frame's circle is still there in the last")
	}
	// What has no time is always there, with its name beside it.
	for _, marks := range [][]Mark{first, last} {
		if m, _ := at(marks, 45, 10); m.Glyph != '■' {
			t.Errorf("the point is %+v", m)
		}
		if m, _ := at(marks, 47, 10); m.Glyph != 'P' || m.Tone != toneLabel {
			t.Errorf("its name starts with %+v", m)
		}
	}

	// A path with no times at all draws itself from end to end.
	s = read(t, `{"paths":[{"points":[{"lat":0,"lon":0},{"lat":0,"lon":5},{"lat":0,"lon":10}]}]}`)
	if s.Steps() != 3 || s.FrameLabel(0) != "" {
		t.Errorf("an untimed path has %d steps", s.Steps())
	}
	// With keep, what has appeared stays.
	s = read(t, `{"keep":true,"points":[{"lat":0,"lon":0,"t":1},{"lat":0,"lon":5,"t":2}]}`)
	if n := len(s.Trace(v, 1, &Cache{})); n != 2 {
		t.Errorf("keep: %d points in the last frame, want 2", n)
	}
	if n := len(s.Trace(v, 0, &Cache{})); n != 1 {
		t.Errorf("keep: %d points in the first frame, want 1", n)
	}
}

// TestGrid: grid cells are painted by class with the density glyphs, 0
// and null are left out, and each frame shows its own grid.
func TestGrid(t *testing.T) {
	s := read(t, `{"colors":"cloud","min":0,"max":100,"frames":[
	  {"t":"06:00","grid":{"north":10,"west":-10,"dlat":5,"dlon":5,"rows":[[100,0],[null,30]]}},
	  {"t":"09:00","grid":{"north":10,"west":-10,"dlat":5,"dlon":5,"rows":[[0,100],[30,0]]}}]}`)
	v := flat()
	a := s.Trace(v, 0, &Cache{})
	if m, ok := at(a, 22, 7); !ok || m.Glyph != '▓' || m.Tone != rampTone(2, rampSteps-1) || !m.Fill {
		t.Errorf("a full cell is %+v", m)
	}
	if _, ok := at(a, 27, 7); ok {
		t.Error("a cell of 0 is painted")
	}
	if _, ok := at(a, 22, 12); ok {
		t.Error("a null cell is painted")
	}
	if m, _ := at(a, 27, 12); m.Glyph != '░' {
		t.Errorf("a thin cell is %+v", m)
	}
	if m, ok := at(s.Trace(v, 1, &Cache{}), 27, 7); !ok || m.Glyph != '▓' {
		t.Errorf("the second frame's cell is %+v", m)
	}
	if got := s.Summary(); got != "2 grids, 2 time steps" {
		t.Errorf("summary %q", got)
	}
}

// TestGeoJSONAndCSV: GeoJSON points, a line and a polygon become points,
// a path and a region, longitude first, with the fields asked for; CSV
// rows become regions, points, circles and a path by their columns.
func TestGeoJSONAndCSV(t *testing.T) {
	geojson := `{"type":"FeatureCollection","bbox":[0,0,1,1],"features":[
	  {"type":"Feature","properties":{"mag":6.1,"place":"Offshore","time":1764806400000},"geometry":{"type":"Point","coordinates":[10,5,33]}},
	  {"type":"Feature","properties":{"mag":4.0,"place":"Inland","time":1764892800000},"geometry":{"type":"Point","coordinates":[-10,5]}},
	  {"type":"Feature","properties":{"name":"Track"},"geometry":{"type":"LineString","coordinates":[[0,0],[5,0]]}},
	  {"type":"Feature","properties":{"name":"Zone","color":"purple"},"geometry":{"type":"Polygon","coordinates":[[[-5,-12],[5,-12],[5,-8],[-5,-8],[-5,-12]]]}}]}`
	s, err := Read([]byte(geojson), "q.geojson", Options{ValueField: "mag", TimeField: "time", LabelField: "place"})
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Summary(); got != "1 region, 2 points, 1 path, 2 time steps" {
		t.Errorf("summary %q", got)
	}
	if !strings.HasPrefix(s.FrameLabel(0), "2025-12-04") {
		t.Errorf("a time in milliseconds reads as %q", s.FrameLabel(0))
	}
	marks := s.Trace(flat(), 0, &Cache{})
	if m, _ := at(marks, 40, 10); m.Glyph != '●' || m.Tone != rampTone(0, rampSteps-1) {
		t.Errorf("longitude comes first in GeoJSON: the point is %+v", m)
	}
	if m, ok := at(marks, 30, 25); !ok || m.Tone != namedTone("purple") || !m.Fill {
		t.Errorf("the polygon is %+v", m)
	}

	table := "Region,Value,Date\nWST,5,2026-01\nEST,9,2026-01\nWST,7,2026-02\n\n"
	s, err = Read([]byte(table), "r.csv", Options{Resolve: resolve})
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Summary(); got != "2 regions, 2 time steps" {
		t.Errorf("summary %q", got)
	}
	track := "lat,lon,track,time,radius_km\n0,0,A,1,\n0,5,A,2,\n3,3,,,200\n4,4,,,\n"
	s, err = Read([]byte(track), "t.csv", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Summary(); got != "1 point, 1 circle, 1 path, 2 time steps" {
		t.Errorf("summary %q", got)
	}
}

// TestWhatIsRefused: each kind of bad file is refused with a message that
// names the fault; one time repeated past MaxFrames is still one step;
// a file past MaxFileBytes is refused.
func TestWhatIsRefused(t *testing.T) {
	for name, c := range map[string]struct{ text, want string }{
		"empty":           {``, "empty"},
		"not json":        {`{"points":[`, "not valid JSON"},
		"a list":          {`[1,2]`, "bare JSON list"},
		"misspelt field":  {`{"pionts":[]}`, `unknown field "pionts" (the fields are listed by /agent=data`},
		"misspelt inside": {`{"circles":[{"lat":1,"lon":1,"radius":5}]}`, `unknown field "radius"`},
		"swapped":         {`{"points":[{"lat":120,"lon":35}]}`, "points[0]: latitude 120 is out of range (-90 to 90); are latitude and longitude swapped?"},
		"no lon":          {`{"points":[{"lat":1}]}`, `points[0]: needs "lat" and "lon"`},
		"far lon":         {`{"points":[{"lat":1,"lon":999}]}`, "longitude 999"},
		"no radius":       {`{"circles":[{"lat":1,"lon":1}]}`, `needs "radius_km"`},
		"radius":          {`{"circles":[{"lat":1,"lon":1,"radius_km":-4}]}`, "a radius must be more than 0"},
		"colour":          {`{"points":[{"lat":1,"lon":1,"color":"mauve"}]}`, `no colour is called "mauve"`},
		"ramp":            {`{"colors":"rainbow","points":[{"lat":1,"lon":1,"value":1}]}`, `there is no "rainbow"`},
		"marker":          {`{"points":[{"lat":1,"lon":1,"marker":"star"}]}`, `no marker is called "star"`},
		"ragged grid":     {`{"grid":{"north":10,"west":0,"dlat":1,"dlon":1,"rows":[[1,2],[3]]}}`, "every row must be as long"},
		"grid off earth":  {`{"grid":{"north":10,"west":0,"dlat":60,"dlon":1,"rows":[[1],[2]]}}`, "off the Earth"},
		"nothing":         {`{"title":"x"}`, "places nothing"},
		"unknown regions": {`{"regions":{"atlantis":1}}`, "none of the file's regions"},
		"breaks":          {`{"breaks":[5,1],"points":[{"lat":1,"lon":1,"value":1}]}`, "each larger than the one before"},
		"csv":             {"a,b\n1,2\n", `needs a "lat" and a "lon" column`},
		"csv number":      {"lat,lon\n1,east\n", `"east" in the lon column is not a number`},
		"geojson":         {`{"type":"Feature","geometry":{"type":"Blob","coordinates":[]}}`, `"Blob" is not a kind of GeoJSON geometry`},
	} {
		_, err := Read([]byte(c.text), "file", Options{Resolve: resolve})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want one saying %q", name, err, c.want)
		}
	}

	// The same time many times over is one step; a file past the size
	// limit is refused.
	var b strings.Builder
	b.WriteString(`{"points":[`)
	for i := 0; i <= MaxFrames; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`{"lat":1,"lon":1,"t":1}`)
	}
	b.WriteString(`]}`)
	if _, err := Read([]byte(b.String()), "f", Options{}); err != nil {
		t.Errorf("the same time many times over is one step: %v", err)
	}
	if _, err := Read(make([]byte, MaxFileBytes+1), "f", Options{}); err == nil || !strings.Contains(err.Error(), "MB") {
		t.Errorf("a file past the limit: %v", err)
	}
}

// TestTextIsMadeSafe: text from a file cannot carry control characters
// to the title, note, legend, frame label or marks, and is cut at maxText.
func TestTextIsMadeSafe(t *testing.T) {
	s := read(t, `{"title":"\u001b[31mRED\u001b[0m\u0007 alert\n\n  now","note":"`+strings.Repeat("x", 300)+`",
	  "points":[{"lat":0,"lon":0,"label":"a\u001b]0;pwned\u0007b","category":"c\u001b[2Jd","t":"\u001b[1mnoon"}]}`)
	for _, text := range []string{s.Title, s.Note, s.Legend[0].Text, s.FrameLabel(0)} {
		if strings.ContainsAny(text, "\x1b\x07\n\r") {
			t.Errorf("%q still carries control characters", text)
		}
	}
	if s.Title != "[31mRED[0m alert now" {
		t.Errorf("title %q", s.Title)
	}
	if n := len([]rune(s.Note)); n != maxText {
		t.Errorf("a note of 300 runes is cut to %d, want %d", n, maxText)
	}
	for _, m := range s.Trace(flat(), 0, &Cache{}) {
		if m.Glyph < ' ' || m.Glyph == 0x7f {
			t.Errorf("a control character is drawn: %q", m.Glyph)
		}
	}
}

// TestScales: quantile gives five values five classes, diverging puts the
// neutral colour on zero, one break makes the ramp's two ends, the
// palette lines up with its tones, and Centre is the middle of the points.
func TestScales(t *testing.T) {
	// Quantile: as many things in each class, whatever the outlier.
	s := read(t, `{"scale":"quantile","points":[
	  {"lat":0,"lon":0,"value":1},{"lat":0,"lon":1,"value":2},{"lat":0,"lon":2,"value":3},{"lat":0,"lon":3,"value":4},{"lat":0,"lon":4,"value":1000}]}`)
	seen := map[uint8]bool{}
	for _, p := range s.points {
		seen[p.tone] = true
	}
	if len(seen) != rampSteps {
		t.Errorf("quantile gave %d classes to 5 values, want 5", len(seen))
	}
	// Diverging: the middle colour sits on the middle value.
	s = read(t, `{"colors":"diverging","points":[{"lat":0,"lon":0,"value":-4},{"lat":0,"lon":1,"value":0},{"lat":0,"lon":2,"value":10}]}`)
	if got := s.points[1].tone; got != rampTone(4, 2) {
		t.Errorf("zero on a diverging scale is tone %d, want the neutral %d", got, rampTone(4, 2))
	}
	if s.points[0].tone >= s.points[1].tone || s.points[2].tone != rampTone(4, 4) {
		t.Errorf("diverging tones %d %d %d", s.points[0].tone, s.points[1].tone, s.points[2].tone)
	}
	// Breaks of the file's own.
	s = read(t, `{"breaks":[50],"points":[{"lat":0,"lon":0,"value":49},{"lat":0,"lon":1,"value":50}]}`)
	if s.points[0].tone != rampTone(0, 0) || s.points[1].tone != rampTone(0, rampSteps-1) {
		t.Errorf("two classes are not the two ends of the ramp: %d %d", s.points[0].tone, s.points[1].tone)
	}
	if len(Palette()) != len(ramps)*rampSteps+len(named) || toneLabel == 0 || toneAccent == 0 {
		t.Error("the palette and its tones do not line up")
	}
	if lat, lon, ok := s.Centre(); !ok || math.Abs(lat) > 0.1 || math.Abs(lon-0.5) > 0.1 {
		t.Errorf("centre %v %v %v", lat, lon, ok)
	}
}

// TestFigure: a figure in the key has three digits at most and a K, M
// or B for the thousands, and is never written with an exponent.
func TestFigure(t *testing.T) {
	for v, want := range map[float64]string{
		0: "0", 12.5: "12.5", 999: "999", 999.9: "1K", 1500: "1.5K", 999999: "1M",
		2.5e6: "2.5M", 7.65e9: "7.65B", 1e12: "1000B", -4200: "-4.2K",
	} {
		if got := figure(v); got != want {
			t.Errorf("figure(%v) = %q, want %q", v, got, want)
		}
	}
}
