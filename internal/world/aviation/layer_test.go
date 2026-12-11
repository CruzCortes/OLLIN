// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Airports Layer: tests
//
// Which airports a view shows, with what marks and codes, what happens
// where they crowd, and the layer's descriptor and palette.

package aviation

import (
	"math"
	"testing"

	"github.com/CruzCortes/OLLIN/internal/geo"
)

// flat is a view that lays longitude and latitude straight onto the
// screen: one column per `span` degrees, centred on (lat, lon).
func flat(w, h int, lat, lon, span float64) View {
	return View{
		W: w, H: h, Span: span, Reach: math.Pi,
		Centre: geo.UnitVector(lat, lon),
		Point: func(v [3]float64) (int, int, bool) {
			la := math.Asin(v[1]) * 180 / math.Pi
			lo := math.Atan2(v[2], v[0]) * 180 / math.Pi
			return w/2 + int(math.Round((lo-lon)/span)), h/2 - int(math.Round((la-lat)/span)), true
		},
	}
}

// glyphAt is the glyph of the first mark on a cell; 0 when it has none.
func glyphAt(marks []Mark, x, y int) rune {
	for _, m := range marks {
		if m.X == x && m.Y == y {
			return m.Glyph
		}
	}
	return 0
}

// sizesOf counts the airports among the marks, by size.
func sizesOf(marks []Mark) (shown [3]int) {
	for _, m := range marks {
		if IsMark(m.Glyph) {
			shown[m.Tone]++
		}
	}
	return shown
}

// text lays marks out as rows of a screen; a later mark covers an
// earlier one on the same cell.
func text(marks []Mark, w, h int) []string {
	rows := make([][]rune, h)
	for y := range rows {
		rows[y] = make([]rune, w)
		for x := range rows[y] {
			rows[y][x] = ' '
		}
	}
	for _, m := range marks {
		rows[m.Y][m.X] = m.Glyph
	}
	out := make([]string, h)
	for y := range rows {
		out[y] = string(rows[y])
	}
	return out
}

// TestTraceBySize: from far out only hubs show; closer, the regional
// airports join them, then the local ones; -hubs keeps it to hubs.
func TestTraceBySize(t *testing.T) {
	s := FromAirports(sample())
	for _, tc := range []struct {
		span     float64
		hubsOnly bool
		want     [3]int
	}{
		{2.0, false, [3]int{2, 0, 0}},
		{0.8, false, [3]int{2, 1, 0}},
		{0.3, false, [3]int{2, 1, 1}},
		{0.3, true, [3]int{2, 0, 0}},
	} {
		v := flat(400, 200, 45, -40, tc.span)
		v.HubsOnly = tc.hubsOnly
		if shown := sizesOf(s.Trace(v, nil)); shown != tc.want {
			t.Errorf("span %.1f hubsOnly %v: shown %v, want %v", tc.span, tc.hubsOnly, shown, tc.want)
		}
	}
}

// TestTraceMarksAndCodes: each size has its mark, and a code is written
// beside it once the view is close enough, on the left when the right is
// not free; from far out there are no codes.
func TestTraceMarksAndCodes(t *testing.T) {
	s := FromAirports(sample())
	v := flat(80, 40, 41.5, -73.8, 0.1)
	marks := s.Trace(v, nil)
	rows := text(marks, v.W, v.H)

	x, y, _ := v.Point(geo.UnitVector(40.6398, -73.7789))
	if g := glyphAt(marks, x, y); g != '◉' {
		t.Errorf("JFK is drawn %q, want ◉", g)
	}
	if got := string([]rune(rows[y])[x+1 : x+4]); got != "JFK" {
		t.Errorf("beside JFK is %q, want its code", got)
	}
	x, y, _ = v.Point(geo.UnitVector(42.75, -73.80))
	if g := glyphAt(marks, x, y); g != '○' {
		t.Errorf("Albany is drawn %q, want ○", g)
	}
	fx, fy, _ := v.Point(geo.UnitVector(40.73, -73.41))
	if g := glyphAt(marks, fx, fy); g != '◦' {
		t.Errorf("Farmingdale is drawn %q, want ◦", g)
	}

	// With the cells to JFK's right taken by something else, its code
	// goes to the left.
	jx, jy, _ := v.Point(geo.UnitVector(40.6398, -73.7789))
	marks = s.Trace(v, func(x, y int) bool { return !(y == jy && x > jx) })
	rows = text(marks, v.W, v.H)
	if got := string([]rune(rows[jy])[jx-3 : jx]); got != "JFK" {
		t.Errorf("left of JFK is %q, want its code", got)
	}

	// From far out there are marks and no codes.
	marks = s.Trace(flat(80, 40, 45, -40, 2), nil)
	for _, m := range marks {
		if !IsMark(m.Glyph) {
			t.Fatalf("a %q from far out, want marks only", m.Glyph)
		}
	}
}

// TestTraceSharedCell: two airports on one cell show as the bigger one,
// what is behind the Earth is not drawn, and a view with no size gives
// no marks.
func TestTraceSharedCell(t *testing.T) {
	s := FromAirports([]Airport{
		{IATA: "SML", Size: Local, Lat: 10.05, Lon: 10.05},
		{IATA: "BIG", Size: Hub, Lat: 10, Lon: 10},
	})
	v := flat(60, 30, 10, 10, 0.3)
	marks := s.Trace(v, nil)
	x, y, _ := v.Point(geo.UnitVector(10, 10))
	if g := glyphAt(marks, x, y); g != '◉' {
		t.Errorf("the shared cell is %q, want the hub", g)
	}
	if shown := sizesOf(marks); shown != [3]int{1, 0, 0} {
		t.Errorf("shown %v, want the hub alone: the local airport is under it", shown)
	}

	back := v
	back.Point = func([3]float64) (int, int, bool) { return 5, 5, false }
	if marks := s.Trace(back, nil); len(marks) != 0 {
		t.Errorf("%d marks for airports on the far side", len(marks))
	}
	if marks := s.Trace(View{}, nil); marks != nil {
		t.Error("marks for a view with no size")
	}
}

// TestTraceThinsCrowds: from far out, airports side by side on a row are
// thinned so they do not run together.
func TestTraceThinsCrowds(t *testing.T) {
	var list []Airport
	for i := 0; i < 10; i++ {
		list = append(list, Airport{IATA: "AA" + string(rune('A'+i)), Size: Hub, Lat: 0, Lon: float64(2 * i)})
	}
	s := FromAirports(list)
	marks := s.Trace(flat(60, 10, 0, 9, 2), nil) // two degrees apart, two degrees a column
	for _, m := range marks {
		if glyphAt(marks, m.X+1, m.Y) != 0 {
			t.Fatalf("airports side by side at column %d from far out", m.X)
		}
	}
	if len(marks) != 5 {
		t.Errorf("%d marks, want every other one of 10", len(marks))
	}
}

// TestLayer: the descriptor names the layer, its variant, and how many
// airports there are; the palette has a colour for every tone.
func TestLayer(t *testing.T) {
	l := FromAirports(sample()).Layer()
	if l.ID != "airports" {
		t.Errorf("ID %q", l.ID)
	}
	if v, ok := l.VariantNamed("hubs"); !ok || v.Name != OnlyHubs {
		t.Error("no -hubs variant")
	}
	if got := l.Status(); got != "4 airports, 2 of them hubs" {
		t.Errorf("status %q", got)
	}
	if len(Palette()) != int(ToneRoute)+1 {
		t.Errorf("%d colours, want one per tone", len(Palette()))
	}
}
