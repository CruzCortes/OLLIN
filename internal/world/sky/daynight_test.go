// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Day/Night Cycle Layer: tests
//
// The day side left untouched, the night side darkened and lit, the
// fade and the rim, the twinkle budget, the banded refresh and its
// sparkle, the palette, and Night at a single place.

package sky

import (
	"testing"
	"time"
)

// flat lays a tiny "globe" out as a strip of places, one per column, so the
// layer can be tested without the projection.
func flat(places [][2]float64) Locate {
	return func(x, _ int) (float64, float64, bool, bool) {
		if x >= len(places) {
			return 0, 0, false, false
		}
		return places[x][0], places[x][1], false, true
	}
}

// europe is a block of north-west Europe, one of the most densely lit
// regions on Earth, as a w x h grid of places a quarter degree apart.
func europe(w, h int) (grid [][]rune, at Locate) {
	grid = make([][]rune, h)
	for y := range grid {
		grid[y] = make([]rune, w)
		for x := range grid[y] {
			grid[y][x] = ' '
		}
	}
	return grid, func(x, y int) (float64, float64, bool, bool) {
		return 54 - float64(y)*0.25, -2 + float64(x)*0.25, false, true
	}
}

// noonUTC and midnightUTC put Europe in full daylight and in full night.
var (
	noonUTC     = time.Date(2026, time.June, 21, 12, 0, 0, 0, time.UTC)
	midnightUTC = time.Date(2026, time.June, 21, 0, 0, 0, 0, time.UTC)
)

// TestDaySideUntouched is the user-facing promise: with the layer on, the
// lit half of the Earth looks exactly as it does with the layer off.
func TestDaySideUntouched(t *testing.T) {
	d := NewDayNight(loadLights(t))

	// Paris at noon in June: broad daylight over one of the brightest
	// cities in the grid.
	grid := [][]rune{{'▪', ' ', '·'}}
	paris := [2]float64{48.86, 2.35}
	f := d.Lay(grid, flat([][2]float64{paris, paris, paris}), 0.25, SunAt(noonUTC), 1)

	if got := string(grid[0]); got != "▪ ·" {
		t.Errorf("day side glyphs changed: %q", got)
	}
	for x, tone := range f.Tones[0] {
		if tone != 0 {
			t.Errorf("day side cell %d has tone %d, want 0", x, tone)
		}
	}
	if f.Lit != 0 || f.Twinkling() != 0 {
		t.Errorf("day side has %d lights, %d twinkling; want none", f.Lit, f.Twinkling())
	}
}

// TestNightSide checks the dark half: lines sink to navy, cities light up,
// empty ocean stays empty.
func TestNightSide(t *testing.T) {
	d := NewDayNight(loadLights(t))

	paris := [2]float64{48.86, 2.35}
	sahara := [2]float64{23, 10}
	grid := [][]rune{{' ', '▪', ' ', '·'}}
	f := d.Lay(grid, flat([][2]float64{paris, sahara, sahara, sahara}), 0.25, SunAt(midnightUTC), 1)

	if g := grid[0][0]; g != '*' && g != ':' {
		t.Errorf("Paris at night drew %q, want a bright light glyph", g)
	}
	if tone := f.Tones[0][0]; tone < lightBase {
		t.Errorf("Paris at night has tone %d, want a light tone (>= %d)", tone, lightBase)
	}
	if grid[0][1] != '▪' || f.Tones[0][1] != navySteps {
		t.Errorf("border in the dark: glyph %q tone %d, want '▪' at full navy (%d)",
			grid[0][1], f.Tones[0][1], navySteps)
	}
	if grid[0][2] != ' ' || f.Tones[0][2] != 0 {
		t.Errorf("empty desert at night was drawn: glyph %q tone %d", grid[0][2], f.Tones[0][2])
	}
	if grid[0][3] != '·' || f.Tones[0][3] != navySteps {
		t.Errorf("grid dot in the dark: glyph %q tone %d, want '·' at full navy", grid[0][3], f.Tones[0][3])
	}
}

// TestStrengthAndRim: at strength 0 the layer is invisible (the fade's
// starting point), and the rim never receives a light.
func TestStrengthAndRim(t *testing.T) {
	d := NewDayNight(loadLights(t))
	sun := SunAt(midnightUTC)
	paris := [][2]float64{{48.86, 2.35}}

	grid := [][]rune{{' '}}
	if f := d.Lay(grid, flat(paris), 0.25, sun, 0); grid[0][0] != ' ' || f.Tones[0][0] != 0 {
		t.Errorf("strength 0 still painted: glyph %q tone %d", grid[0][0], f.Tones[0][0])
	}

	onRim := func(int, int) (float64, float64, bool, bool) { return 48.86, 2.35, true, true }
	grid = [][]rune{{' '}}
	if d.Lay(grid, onRim, 0.25, sun, 1); grid[0][0] != ' ' {
		t.Errorf("a light was drawn on the rim: %q", grid[0][0])
	}
}

// TestRestTonesAreFew: at rest in full night, a light's tone depends only
// on its glyph. A block of Europe shows all three glyphs, each with one
// tone, ordered faint, medium, bright; so neighbouring lights share
// colours and a full repaint of a dense city stays cheap.
func TestRestTonesAreFew(t *testing.T) {
	d := NewDayNight(loadLights(t))
	grid, at := europe(80, 40)
	f := d.Lay(grid, at, 0.25, SunAt(midnightUTC), 1)

	toneOf := map[rune]uint8{}
	for y, row := range grid {
		for x, g := range row {
			if g == ' ' {
				continue
			}
			tone := f.Tones[y][x]
			if seen, ok := toneOf[g]; ok && seen != tone {
				t.Fatalf("glyph %q has tones %d and %d at rest; want one tone per glyph", g, seen, tone)
			}
			toneOf[g] = tone
		}
	}
	if len(toneOf) != 3 {
		t.Fatalf("saw glyphs %v, want all three light glyphs in a block of Europe", toneOf)
	}
	if !(toneOf['.'] < toneOf[':'] && toneOf[':'] < toneOf['*']) {
		t.Errorf("rest tones %v are not ordered faint < medium < bright", toneOf)
	}
}

// TestTwinkleBudget is the cost guarantee. A dense view holds thousands of
// lights; only a bounded number may animate, however many there are — and
// a sparse view, under the budget, animates every one.
func TestTwinkleBudget(t *testing.T) {
	d := NewDayNight(loadLights(t))
	sun := SunAt(midnightUTC)

	grid, at := europe(160, 60)
	dense := d.Lay(grid, at, 0.25, sun, 1)
	if dense.Lit < 3*twinkleBudget {
		t.Fatalf("test view holds only %d lights; it needs several times the budget (%d)", dense.Lit, twinkleBudget)
	}
	if n := dense.Twinkling(); n != twinkleBudget {
		t.Errorf("%d of %d lights twinkle, want exactly the budget (%d)", n, dense.Lit, twinkleBudget)
	}

	// The same view always picks the same lights.
	grid2, at2 := europe(160, 60)
	again := d.Lay(grid2, at2, 0.25, sun, 1)
	picked := map[[2]int32]bool{}
	for _, l := range dense.twinkling {
		picked[[2]int32{l.x, l.y}] = true
	}
	for _, l := range again.twinkling {
		if !picked[[2]int32{l.x, l.y}] {
			t.Fatalf("light at (%d,%d) twinkles in one build of the view and not the other", l.x, l.y)
		}
	}

	grid, at = europe(12, 6)
	sparse := d.Lay(grid, at, 0.25, sun, 1)
	if sparse.Lit == 0 || sparse.Twinkling() != sparse.Lit {
		t.Errorf("sparse view: %d lights, %d twinkling; want all of them", sparse.Lit, sparse.Twinkling())
	}

	// And an animation frame only ever touches the twinkling lights.
	touched := map[[2]int]bool{}
	for _, seconds := range []float64{0, 0.1, 1.7, 42} {
		dense.Twinkle(seconds, func(x, y int, _ uint8) { touched[[2]int{x, y}] = true })
	}
	if len(touched) != dense.Twinkling() {
		t.Errorf("animation touched %d cells over time, want exactly the %d twinkling lights",
			len(touched), dense.Twinkling())
	}
}

// TestTwinkleMovesAndIsDeterministic: lights really do change over time,
// stay within the light tones, and the same instant always gives the same
// frame.
func TestTwinkleMovesAndIsDeterministic(t *testing.T) {
	d := NewDayNight(loadLights(t))
	grid, at := europe(40, 20)
	f := d.Lay(grid, at, 0.25, SunAt(midnightUTC), 1)

	at12 := func() map[[2]int]uint8 {
		out := map[[2]int]uint8{}
		f.Twinkle(12.5, func(x, y int, tone uint8) { out[[2]int{x, y}] = tone })
		return out
	}
	a, b := at12(), at12()
	for cell, tone := range a {
		if b[cell] != tone {
			t.Fatalf("cell %v: tone %d then %d for the same instant", cell, tone, b[cell])
		}
		if tone < lightBase || tone >= lightBase+lightSteps {
			t.Fatalf("cell %v: tone %d is outside the light ramp", cell, tone)
		}
	}

	changed := 0
	f.Twinkle(13.5, func(x, y int, tone uint8) {
		if a[[2]int{x, y}] != tone {
			changed++
		}
	})
	if changed == 0 {
		t.Error("no light changed tone in a second: nothing is animating")
	}
}

// TestPalette: every tone has a colour, tone 0 is the globe's own and the
// deepest line tone is navy.
func TestPalette(t *testing.T) {
	p := Palette("#536378")
	if len(p) != lightBase+lightSteps {
		t.Fatalf("palette has %d colours, want %d", len(p), lightBase+lightSteps)
	}
	if p[0] != "#536378" {
		t.Errorf("tone 0 = %s, want the globe colour", p[0])
	}
	if p[navySteps] != navy.hex() {
		t.Errorf("deepest line tone = %s, want navy %s", p[navySteps], navy.hex())
	}
}

// TestTwinkleRefreshesOneBandPerTick: from one animation tick to the next,
// the lights that change tone all lie in a single horizontal band — a third
// of the rows — and over thirty ticks every band has had its turn. This is
// what lets a terminal that redraws whole row ranges redraw a third of the
// screen per tick instead of all of it.
func TestTwinkleRefreshesOneBandPerTick(t *testing.T) {
	d := NewDayNight(loadLights(t))
	grid, at := europe(160, 60)
	f := d.Lay(grid, at, 0.25, SunAt(midnightUTC), 1)

	tones := func(seconds float64) map[[2]int]uint8 {
		out := map[[2]int]uint8{}
		f.Twinkle(seconds, func(x, y int, tone uint8) { out[[2]int{x, y}] = tone })
		return out
	}

	seen := map[int]bool{}
	prev := tones(20.05)
	for tick := 1; tick <= 30; tick++ {
		next := tones(20.05 + float64(tick)*twinkleTick)
		top, bottom := len(grid), -1
		for cell, tone := range next {
			if prev[cell] != tone {
				top, bottom = min(top, cell[1]), max(bottom, cell[1])
			}
		}
		if bottom >= 0 {
			band := top * twinkleBands / len(grid)
			if last := bottom * twinkleBands / len(grid); last != band {
				t.Fatalf("tick %d changed rows %d..%d, which spans bands %d..%d; want one band", tick, top, bottom, band, last)
			}
			seen[band] = true
		}
		prev = next
	}
	if len(seen) != twinkleBands {
		t.Errorf("only bands %v were ever refreshed, want all %d", seen, twinkleBands)
	}
}

// TestSparkleSurvivesTheBands: a light's flash to white is brief, and a
// band is read only every second or fourth tick. That must not lose the
// flash: over 30 seconds at least one light has to be given one of the
// two brightest tones.
func TestSparkleSurvivesTheBands(t *testing.T) {
	d := NewDayNight(loadLights(t))
	grid, at := europe(60, 30)
	f := d.Lay(grid, at, 0.25, SunAt(midnightUTC), 1)

	top := uint8(lightBase + lightSteps - 1)
	flashes := 0
	for tick := 0; tick < 300; tick++ { // 30 seconds
		f.Twinkle(float64(tick)*twinkleTick+0.05, func(_, _ int, tone uint8) {
			if tone >= top-1 {
				flashes++
			}
		})
	}
	if flashes == 0 {
		t.Error("no light reached a near-white tone in 30 seconds: the sparkle was lost")
	}
}

// TestBandsTakeTurnsAsNeighbours: a row-range terminal starts its redraw
// at the row the cursor was left on, so the band refreshed on one tick
// must touch the one refreshed on the next, and NextRow must name a row
// inside that next band, on the side facing the current one.
func TestBandsTakeTurnsAsNeighbours(t *testing.T) {
	d := NewDayNight(loadLights(t))
	grid, at := europe(160, 60)
	f := d.Lay(grid, at, 0.25, SunAt(midnightUTC), 1)
	rows := int64(len(grid))

	for tick := int64(0); tick < 24; tick++ {
		cur, next := bandAt(tick), bandAt(tick+1)
		if d := next - cur; d != 1 && d != -1 {
			t.Fatalf("tick %d: band %d is followed by band %d, not a neighbour", tick, cur, next)
		}
		row := int64(f.NextRow(float64(tick)*twinkleTick + 0.05))
		if got := row * twinkleBands / rows; got != next {
			t.Fatalf("tick %d: NextRow = %d, in band %d; the next band is %d", tick, row, got, next)
		}
		beyond := row + (cur - next) // one row further towards the current band
		if beyond*twinkleBands/rows == next {
			t.Errorf("tick %d: NextRow = %d is not the edge of band %d facing band %d", tick, row, next, cur)
		}
	}
}

// TestNightAtAPlace: Night agrees with the sun. Dark and lit at midnight,
// not dark at noon, and no lights where the power is out or where there
// is no lights grid.
func TestNightAtAPlace(t *testing.T) {
	lights := &Lights{baseDeg: 180, levels: []level{{w: 2, h: 1, mean: []uint8{255, 255}, peak: []uint8{255, 255}}}}
	d := NewDayNight(lights)
	noon := SunAt(time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)) // over Greenwich
	if dark, bright := d.Night(0, 0, 1, noon); dark != 0 || bright != 0 {
		t.Errorf("noon: dark %v, bright %v", dark, bright)
	}
	if dark, bright := d.Night(0, 180, 1, noon); dark != 1 || bright < 0.9 {
		t.Errorf("midnight: dark %v, bright %v", dark, bright)
	}
	d.Outage = func(lat, lon float64) float64 { return 1 }
	if dark, bright := d.Night(0, 180, 1, noon); dark != 1 || bright != 0 {
		t.Errorf("midnight with the power out: dark %v, bright %v", dark, bright)
	}
	if dark, bright := NewDayNight(nil).Night(0, 180, 1, noon); dark != 1 || bright != 0 {
		t.Errorf("no lights grid: dark %v, bright %v", dark, bright)
	}
}
