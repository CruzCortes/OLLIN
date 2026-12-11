// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Scene: tests
//
// Whole frames painted from the real data and compared cell by cell:
// what is kept between frames, day and night, a marked place, ruin and
// waves, and the faults, airports and flights layers.

package scene

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/CruzCortes/OLLIN/internal/geo"
	"github.com/CruzCortes/OLLIN/internal/globe"
	"github.com/CruzCortes/OLLIN/internal/ui/overlay"
	"github.com/CruzCortes/OLLIN/internal/ui/screen"
	"github.com/CruzCortes/OLLIN/internal/world/aviation"
	"github.com/CruzCortes/OLLIN/internal/world/faults"
	"github.com/CruzCortes/OLLIN/internal/world/ocean"
	"github.com/CruzCortes/OLLIN/internal/world/ruin"
	"github.com/CruzCortes/OLLIN/internal/world/sky"
	"github.com/CruzCortes/OLLIN/res"
)

// A long winter night over Europe, and the middle of the same day.
var (
	night = time.Date(2026, time.December, 21, 0, 0, 0, 0, time.UTC)
	noon  = time.Date(2026, time.December, 21, 12, 0, 0, 0, time.UTC)
)

// newPainter is a painter over the real countries, states and lights.
func newPainter(t testing.TB) *Painter {
	t.Helper()
	world, err := geo.LoadFeatures(res.Countries)
	if err != nil {
		t.Fatal(err)
	}
	states, err := geo.LoadFeatures(res.States)
	if err != nil {
		t.Fatal(err)
	}
	lights, err := sky.LoadLights(res.Lights)
	if err != nil {
		t.Fatal(err)
	}
	if err := lights.AddDetail(res.LightsDetail); err != nil {
		t.Fatal(err)
	}
	styles := screen.NewStyles()
	palette := overlay.Palette(styles, sky.Palette(globe.Color))
	return New(world, states, sky.NewDayNight(lights), styles, palette)
}

// aim points a globe of the given size at a place, the way /tp does.
func aim(w, h int, lat, lon, zoom float64) globe.Config {
	cfg := globe.NewConfig(w, h)
	cfg.RotationX = lat * math.Pi / 180
	cfg.RotationY = (-90 - lon) * math.Pi / 180
	cfg.Radius = cfg.BaseRadius * zoom
	return cfg
}

// paint is one frame of the globe, nothing marked.
func paint(p *Painter, cfg globe.Config, strength float64, now time.Time, seconds float64) *screen.Frame {
	f := screen.NewFrame(p.styles, cfg.Width, cfg.Height)
	p.Paint(f, cfg, strength, now, seconds, nil)
	return f
}

// changed counts the cells that differ between two frames.
func changed(a, b *screen.Frame) int {
	n := 0
	for i := range a.Cells {
		if a.Cells[i] != b.Cells[i] {
			n++
		}
	}
	return n
}

// TestStillViewIsBuiltOnce: the expensive picture is worked out when the
// view changes (a turn, a step of the sun, a step of the fade, the layer
// going off) and at no other time; with the layer off the clock does not
// count.
func TestStillViewIsBuiltOnce(t *testing.T) {
	p := newPainter(t)
	cfg := aim(120, 40, 51, 10, 8)

	for i := 0; i < 10; i++ {
		paint(p, cfg, 1, night.Add(time.Duration(i)*100*time.Millisecond), float64(i)*0.1)
	}
	if n := p.Builds(); n != 1 {
		t.Fatalf("ten frames of one view within a second built the picture %d times, want 1", n)
	}

	turned := cfg
	turned.RotationY += 0.01
	paint(p, turned, 1, night, 1)
	if n := p.Builds(); n != 2 {
		t.Errorf("turning the globe: %d builds, want 2", n)
	}

	paint(p, turned, 1, night.Add(sunStep), 1)
	if n := p.Builds(); n != 3 {
		t.Errorf("a step of the sun: %d builds, want 3", n)
	}

	paint(p, turned, 0.5, night.Add(sunStep), 1)
	if n := p.Builds(); n != 4 {
		t.Errorf("a step of the fade: %d builds, want 4", n)
	}

	// With the layer off the clock does not matter at all.
	paint(p, turned, 0, night, 1)
	paint(p, turned, 0, night.Add(time.Hour), 99)
	if n := p.Builds(); n != 5 {
		t.Errorf("layer off, an hour apart: %d builds, want 5 (one for switching off)", n)
	}
}

// TestAnimationFrameSendsOnlyTwinkles: over Germany at night, at four
// zooms, the screen holds up to thousands of lights. One animation frame
// later the cells that differ must be no more than the lights that
// animate, the bytes sent a small fraction of a whole frame, and the
// picture built once per zoom.
func TestAnimationFrameSendsOnlyTwinkles(t *testing.T) {
	p := newPainter(t)

	for _, zoom := range []float64{1, 6, 12, 20} {
		cfg := aim(240, 65, 51, 10, zoom)

		first := paint(p, cfg, 1, night, 30.0)
		lit, twinkling := p.Lights()
		whole := len(screen.Diff(nil, first))

		worst, total := 0, 0
		prev := first
		const frames = 50
		for i := 1; i <= frames; i++ {
			next := paint(p, cfg, 1, night, 30.0+float64(i)*0.1)
			if n := changed(prev, next); n > twinkling {
				t.Fatalf("zoom %v: %d cells changed in one frame but only %d lights animate", zoom, n, twinkling)
			}
			n := len(screen.Diff(prev, next))
			total += n
			worst = max(worst, n)
			prev = next
		}
		t.Logf("zoom %4.1f: %5d lights, %3d animating | whole frame %6d bytes | animation frame avg %5d, worst %5d bytes",
			zoom, lit, twinkling, whole, total/frames, worst)

		if lit > 2000 && worst > whole/8 {
			t.Errorf("zoom %v: an animation frame sent %d bytes, a whole frame is %d: the animation is not bounded",
				zoom, worst, whole)
		}
		if worst > 12000 {
			t.Errorf("zoom %v: an animation frame sent %d bytes, want under 12000 at any zoom", zoom, worst)
		}
	}
	if n := p.Builds(); n != 4 {
		t.Errorf("4 views built the picture %d times: animation frames must reuse it", n)
	}
}

// TestLayerOffIsThePlainGlobe: with no layer showing, the frame is the
// globe's own grid in the globe's own colour, nothing more.
func TestLayerOffIsThePlainGlobe(t *testing.T) {
	p := newPainter(t)
	cfg := aim(120, 40, 20, -100, 2)
	f := paint(p, cfg, 0, night, 5)

	grid := globe.Grid(cfg, p.world, p.states)
	for y, row := range f.Text() {
		if want := string(grid[y]); row != want {
			t.Fatalf("row %d differs from the globe's own grid:\n got %q\nwant %q", y, row, want)
		}
	}
	for i, c := range f.Cells {
		if c.R != ' ' && c.Style != p.palette[0] {
			t.Fatalf("cell %d has style %d, want the globe's own (%d)", i, c.Style, p.palette[0])
		}
	}
	if lit, _ := p.Lights(); lit != 0 {
		t.Errorf("%d lights with the layer off", lit)
	}
}

// TestDayAndNight: the same view of Europe shows lights at midnight and
// none at noon.
func TestDayAndNight(t *testing.T) {
	p := newPainter(t)
	cfg := aim(120, 40, 48, 8, 6)

	paint(p, cfg, 1, noon, 0)
	if lit, _ := p.Lights(); lit != 0 {
		t.Errorf("%d lights over Europe at noon", lit)
	}
	f := paint(p, cfg, 1, night, 0)
	if lit, _ := p.Lights(); lit < 500 {
		t.Errorf("only %d lights over Europe at midnight", lit)
	}
	if !strings.ContainsAny(strings.Join(f.Text(), ""), ".:*") {
		t.Error("no light glyphs in the frame at midnight")
	}
}

// TestPaintIntoAnotherSize: painting into a frame that is smaller than
// the view, larger, or empty (the instant between a resize and the globe
// hearing about it) must not panic. What is drawn is not checked.
func TestPaintIntoAnotherSize(t *testing.T) {
	p := newPainter(t)
	cfg := aim(120, 40, 51, 10, 12)
	for _, size := range [][2]int{{80, 24}, {200, 60}, {0, 0}} {
		f := screen.NewFrame(p.styles, size[0], size[1])
		p.Paint(f, cfg, 1, night, 3, nil)
	}
}

// indiana is the state of Indiana, found by name in the states data.
func indiana(t testing.TB) *geo.Feature {
	t.Helper()
	states, err := geo.LoadFeatures(res.States)
	if err != nil {
		t.Fatal(err)
	}
	for i := range states {
		if states[i].Name == "Indiana" {
			return &states[i]
		}
	}
	t.Fatal("no Indiana in the states data")
	return nil
}

// withMark gives the painter the styles a marked place is drawn with,
// and returns them.
func withMark(p *Painter) (line screen.Style, receded []screen.Style) {
	line = overlay.Foreground(p.styles, "#FFFFFF")
	receded = overlay.Palette(p.styles, sky.Receded(globe.Color))
	p.MarkWith(line, receded)
	return line, receded
}

// TestMarkedPlaceStandsOut: the marked place's outline is in the mark's
// style, every other line is dulled, no glyph moves, and taking the mark
// away gives back exactly the picture there was before.
func TestMarkedPlaceStandsOut(t *testing.T) {
	p := newPainter(t)
	line, receded := withMark(p)
	in := indiana(t)
	cfg := aim(240, 65, in.Centroid[1], in.Centroid[0], 20)

	plain := paint(p, cfg, 0, noon, 0)
	f := screen.NewFrame(p.styles, cfg.Width, cfg.Height)
	p.Paint(f, cfg, 0, noon, 0, in)

	marked, dulled := 0, 0
	for i, c := range f.Cells {
		was := plain.Cells[i]
		switch {
		case c.Style == line:
			marked++
			if c.R != markGlyph || was.R != markGlyph {
				t.Fatalf("cell %d: marked cell is %q over %q, want a border on a border", i, c.R, was.R)
			}
		case c.R != was.R:
			t.Fatalf("cell %d: glyph changed from %q to %q", i, was.R, c.R)
		case c.R != 0 && c.R != ' ':
			if c.Style != receded[0] {
				t.Fatalf("cell %d (%q): not dulled", i, c.R)
			}
			dulled++
		}
	}
	if marked < 100 {
		t.Errorf("only %d cells marked; Indiana fills this view", marked)
	}
	if dulled == 0 {
		t.Error("nothing else on screen was dulled")
	}

	after := paint(p, cfg, 0, noon, 0)
	if n := changed(plain, after); n != 0 {
		t.Errorf("%d cells differ after the mark was taken away", n)
	}
}

// TestMarkSurvivesTheLights: at night, lights are drawn over borders and
// twinkle; the marked outline stays whole through all of it.
func TestMarkSurvivesTheLights(t *testing.T) {
	p := newPainter(t)
	line, _ := withMark(p)
	in := indiana(t)
	cfg := aim(240, 65, in.Centroid[1], in.Centroid[0], 20)
	deepNight := time.Date(2026, time.December, 21, 7, 0, 0, 0, time.UTC) // 2 a.m. in Indiana

	want := len(outline(cfg, in))
	for step := 0; step < 30; step++ {
		f := screen.NewFrame(p.styles, cfg.Width, cfg.Height)
		p.Paint(f, cfg, 1, deepNight, float64(step)*0.1, in)
		got := 0
		for _, c := range f.Cells {
			if c.Style == line && c.R == markGlyph {
				got++
			}
		}
		if got != want {
			t.Fatalf("frame %d: %d outline cells in the mark's style, want all %d", step, got, want)
		}
	}
	if lit, _ := p.Lights(); lit == 0 {
		t.Error("no lights in view; this test proves nothing")
	}
	if p.Builds() != 1 {
		t.Errorf("picture built %d times for one still view, want 1", p.Builds())
	}
}

// TestMarkOffScreenDullsNothing: a marked place that is not in view (the
// first frames of a teleport) leaves the picture as it was.
func TestMarkOffScreenDullsNothing(t *testing.T) {
	p := newPainter(t)
	withMark(p)
	cfg := aim(120, 40, 51, 10, 12) // Germany
	plain := paint(p, cfg, 0, noon, 0)
	f := screen.NewFrame(p.styles, cfg.Width, cfg.Height)
	p.Paint(f, cfg, 0, noon, 0, indiana(t))
	if n := changed(plain, f); n != 0 {
		t.Errorf("%d cells changed for a mark that is not on screen", n)
	}
}

// withRuin gives the painter a record of ruin, and its tones after the
// sky's.
func withRuin(p *Painter) *ruin.State {
	st := ruin.New()
	tone := uint8(len(sky.Palette(globe.Color)))
	p.palette = overlay.Palette(p.styles, append(sky.Palette(globe.Color), ruin.Palette()...))
	p.RuinWith(st, tone)
	return st
}

// lightsNear counts the lights drawn within a few cells of the screen centre.
func lightsNear(f *screen.Frame, reach int) int {
	n := 0
	for y := f.H/2 - reach; y <= f.H/2+reach; y++ {
		for x := f.W/2 - 2*reach; x <= f.W/2+2*reach; x++ {
			switch f.At(x, y).R {
			case '.', ':', '*':
				n++
			}
		}
	}
	return n
}

// TestQuakePutsTheLightsOut: an earthquake under a lit city at night takes
// its lights and leaves ash; far from it nothing changes; the scar shows
// by day too; Reset gives the picture back exactly.
func TestQuakePutsTheLightsOut(t *testing.T) {
	p := newPainter(t)
	st := withRuin(p)
	ash := p.palette[int(p.ruinTone)+int(ruin.ToneAsh)]
	ember := p.palette[int(p.ruinTone)+int(ruin.ToneEmber)]
	label := p.palette[int(p.ruinTone)+int(ruin.ToneBroken)]
	cfg := aim(160, 50, 48.86, 2.35, 14) // Paris

	before := paint(p, cfg, 1, night, 3)
	if lightsNear(before, 3) < 10 {
		t.Fatal("Paris is not lit; this test proves nothing")
	}

	st.AddQuake(48.86, 2.35, 8, night.Add(-time.Minute)) // long over
	after := paint(p, cfg, 1, night, 3)

	lit, ashes := 0, 0
	for y := cfg.Height/2 - 3; y <= cfg.Height/2+3; y++ {
		for x := cfg.Width/2 - 6; x <= cfg.Width/2+6; x++ {
			c := after.At(x, y)
			switch {
			case c.Style == ash || c.Style == ember:
				ashes++
			case c.Style == label:
				// the epicentre's "M8.0"
			case c.R == '.' || c.R == ':' || c.R == '*':
				lit++
			}
		}
	}
	if lit != 0 {
		t.Errorf("%d lights still on at the epicentre", lit)
	}
	if ashes == 0 {
		t.Error("nothing was left where the city stood")
	}
	// The corners are over a thousand kilometres from an M8's 250 km of ruin.
	for _, c := range [][2]int{{0, 0}, {cfg.Width - 1, 0}, {0, cfg.Height - 1}, {cfg.Width - 1, cfg.Height - 1}} {
		for dy := 0; dy < 6; dy++ {
			for dx := 0; dx < 12; dx++ {
				x, y := c[0]+dx*sign(c[0]), c[1]+dy*sign(c[1])
				if after.At(x, y) != before.At(x, y) {
					t.Fatalf("cell (%d,%d), far from the earthquake, changed", x, y)
				}
			}
		}
	}

	// By day the lights are not drawn, but the ruin still is.
	day := paint(p, cfg, 1, noon, 3)
	seen := false
	for _, c := range day.Cells {
		if c.Style == ash || c.Style == ember {
			seen = true
			break
		}
	}
	if !seen {
		t.Error("the scar is invisible by day")
	}

	st.Reset()
	if n := changed(before, paint(p, cfg, 1, night, 3)); n != 0 {
		t.Errorf("%d cells differ after Reset; the world should be as it was", n)
	}
}

// sign is the step inwards from a corner: +1 from 0, -1 from the far edge.
func sign(at int) int {
	if at == 0 {
		return 1
	}
	return -1
}

// TestQuakeMovesTheMap: an earthquake is not an explosion. Nothing is
// drawn in the fire's colours; the map itself reddens and is shoved about
// as the waves pass, the globe is knocked, and afterwards the epicentre
// stays marked on a picture that is built once and stays put.
func TestQuakeMovesTheMap(t *testing.T) {
	p := newPainter(t)
	st := withRuin(p)
	style := func(tone uint8) screen.Style { return p.palette[int(p.ruinTone)+int(tone)] }
	cfg := aim(160, 50, 48.86, 2.35, 6)

	q := st.AddQuake(48.86, 2.35, 7.5, noon)
	count := func(f *screen.Frame, tones ...uint8) int {
		n := 0
		for _, c := range f.Cells {
			for _, tone := range tones {
				if c.Style == style(tone) && c.R != 0 && c.R != ' ' {
					n++
				}
			}
		}
		return n
	}

	still := paint(p, cfg, 0, noon.Add(-time.Second), 0)
	if n := count(still, ruin.ToneBreak, ruin.ToneBroken); n != 0 {
		t.Errorf("%d red cells before the earthquake began", n)
	}
	drawn := 0
	for _, c := range still.Cells {
		if c.R != 0 && c.R != ' ' {
			drawn++
		}
	}

	red, moved := 0, false
	for at := 50 * time.Millisecond; at < q.Duration; at += 50 * time.Millisecond {
		f := paint(p, cfg, 0, noon.Add(at), 0)
		red = max(red, count(f, ruin.ToneBreak))
		if n := count(f, ruin.ToneFlash, ruin.ToneHot, ruin.ToneEmber); n != 0 {
			t.Fatalf("at %v: %d cells in an explosion's colours", at, n)
		}
		// The wave is seen by what it moves: it adds almost nothing of
		// its own (the epicentre and its label).
		now := 0
		for _, c := range f.Cells {
			if c.R != 0 && c.R != ' ' {
				now++
			}
		}
		if now > drawn+drawn/8+12 {
			t.Fatalf("at %v: %d cells drawn against %d at rest; the wave is drawing shapes of its own", at, now, drawn)
		}
		if dx, dy := st.Shake(noon.Add(at)); dx != 0 || dy != 0 {
			moved = true
			if f.Text()[0] == still.Text()[0] && f.Text()[cfg.Height/2] == still.Text()[cfg.Height/2] {
				t.Fatalf("at %v the globe should be knocked by (%d,%d) but was drawn in place", at, dx, dy)
			}
		}
	}
	if red < 20 {
		t.Errorf("at most %d cells of the map reddened as the wave passed", red)
	}
	if !moved {
		t.Error("an M7.5 never shook the screen")
	}

	over := noon.Add(q.Duration + 5*time.Second)
	first := paint(p, cfg, 0, over, 0)
	builds := p.Builds()
	second := paint(p, cfg, 0, over.Add(time.Minute), 0)
	if p.Builds() != builds || changed(first, second) != 0 {
		t.Error("the picture keeps being rebuilt after everything has settled")
	}
	if !strings.Contains(strings.Join(first.Text(), "\n"), "◎ M7.5") {
		t.Error("the epicentre is not left marked with its magnitude")
	}
}

// TestStrikeOnScreen: the missile is drawn in flight; at detonation the
// whole screen flashes; then a fireball burns at the target; and when it
// is over the lights there are out and the picture is still.
func TestStrikeOnScreen(t *testing.T) {
	p := newPainter(t)
	st := withRuin(p)
	flash := p.palette[int(p.ruinTone)+int(ruin.ToneFlash)]
	cfg := aim(160, 50, 48.86, 2.35, 12) // Paris

	before := paint(p, cfg, 1, night, 3)
	k := st.AddStrike(40.4, -3.7, 48.86, 2.35, 80, night, 3*time.Second)
	count := func(f *screen.Frame, r rune) int {
		n := 0
		for _, c := range f.Cells {
			if c.R == r {
				n++
			}
		}
		return n
	}

	flying := paint(p, cfg, 1, night.Add(2700*time.Millisecond), 3)
	if changed(before, flying) == 0 {
		t.Error("nothing of the missile is drawn as it comes in")
	}
	if lightsNear(flying, 3) < 10 {
		t.Error("the lights went out before the missile landed")
	}

	boom := k.Detonation()
	glare := paint(p, cfg, 1, boom.Add(30*time.Millisecond), 3)
	for i, c := range glare.Cells {
		if c.R != 0 && c.R != ' ' && c.Style != flash {
			t.Fatalf("cell %d (%q) is not lit by the flash", i, c.R)
		}
	}

	burning := paint(p, cfg, 1, boom.Add(900*time.Millisecond), 3)
	if n := count(burning, '█') + count(burning, '▓'); n < 20 {
		t.Errorf("fireball covers %d cells, want something to look at", n)
	}
	if got := burning.At(cfg.Width/2, cfg.Height/2).R; got != '█' && got != '▓' {
		dx, dy := st.Shake(boom.Add(900 * time.Millisecond))
		if dx == 0 && dy == 0 {
			t.Errorf("the middle of the fireball is %q", got)
		}
	}

	over := boom.Add(10 * time.Second)
	after := paint(p, cfg, 1, over, 3)
	if count(after, '█')+count(after, '▓')+count(after, '▒') != 0 {
		t.Error("the fireball is still drawn after it is over")
	}
	// What is left at the target is rubble, in ruin's tones, not lights.
	ash := p.palette[int(p.ruinTone)+int(ruin.ToneAsh)]
	ember := p.palette[int(p.ruinTone)+int(ruin.ToneEmber)]
	for y := cfg.Height/2 - 1; y <= cfg.Height/2+1; y++ {
		for x := cfg.Width/2 - 2; x <= cfg.Width/2+2; x++ {
			c := after.At(x, y)
			if (c.R == '.' || c.R == ':' || c.R == '*') && c.Style != ash && c.Style != ember {
				t.Fatalf("a light is still on at the target (%d,%d)", x, y)
			}
		}
	}
	// A second later: the same step of the sun, so only ruin could change it.
	builds := p.Builds()
	if changed(after, paint(p, cfg, 1, over.Add(time.Second), 3)) != 0 || p.Builds() != builds {
		t.Error("the picture keeps changing after everything has settled")
	}
}

// TestWaveCrossesTheSea: a tsunami is drawn in the sea's own tones, only
// where the wave has got to, and only in cells nothing else is drawn in.
func TestWaveCrossesTheSea(t *testing.T) {
	p := newPainter(t)
	st := withRuin(p)
	sea, err := ocean.Load(res.Depth)
	if err != nil {
		t.Fatal(err)
	}
	st.SetSea(sea)
	cfg := aim(160, 50, 30, -170, 1.3) // the north Pacific
	wave := map[screen.Style]bool{}
	for _, tone := range []uint8{ruin.ToneCrest, ruin.ToneWave, ruin.ToneSwell, ruin.ToneWake} {
		wave[p.palette[int(p.ruinTone)+int(tone)]] = true
	}
	count := func(f *screen.Frame) (n int) {
		for _, c := range f.Cells {
			if wave[c.Style] {
				n++
			}
		}
		return n
	}

	calm := paint(p, cfg, 0, noon, 0)
	if n := count(calm); n != 0 {
		t.Fatalf("%d cells of wave on a calm sea", n)
	}

	st.AddQuake(38.3, 142.37, 9.1, noon.Add(10*time.Second))
	if n := count(paint(p, cfg, 0, noon, 0)); n != 0 {
		t.Errorf("%d cells of wave before the earthquake", n)
	}

	mid := paint(p, cfg, 0, noon.Add(17*time.Second), 0) // seven hours out
	if n := count(mid); n < 20 {
		t.Errorf("%d cells of wave in mid-ocean, want a front", n)
	}
	for i, c := range mid.Cells {
		if was := calm.Cells[i]; wave[c.Style] && was.R != 0 && was.R != ' ' {
			t.Fatalf("the wave was drawn over %q", was.R)
		}
	}

	if n := count(paint(p, cfg, 0, noon.Add(3*time.Minute), 0)); n != 0 {
		t.Errorf("%d cells of wave after it is spent", n)
	}
}

// TestFaultLayer: off, nothing of it is drawn; on, plate boundaries show
// in their own colour and are named from far out, and the faults inside
// the plates join them close in; lights twinkling underneath never break
// a line; it is a map, not an animation, built once per view; and each
// kind of line can be shown without the other.
func TestFaultLayer(t *testing.T) {
	p := newPainter(t)
	set, err := faults.Load(res.Faults)
	if err != nil {
		t.Fatal(err)
	}
	tone := uint8(len(p.palette))
	p.palette = append(p.palette, overlay.Palette(p.styles, faults.Palette())...)
	p.FaultsWith(set, tone)
	major, other := p.palette[int(tone)+int(faults.ToneMajor)], p.palette[int(tone)+int(faults.ToneOther)]
	count := func(f *screen.Frame, st screen.Style) (n int) {
		for _, c := range f.Cells {
			if c.Style == st {
				n++
			}
		}
		return n
	}

	world := aim(160, 50, 20, -120, 1)
	if f := paint(p, world, 0, noon, 0); count(f, major)+count(f, other) != 0 {
		t.Fatal("fault lines are drawn with the layer off")
	}

	p.ShowFaults(true, "")
	far := paint(p, world, 0, noon, 0)
	if n := count(far, major); n < 100 {
		t.Errorf("%d cells of plate boundary on a whole hemisphere", n)
	}
	if n := count(far, other); n != 0 {
		t.Errorf("%d cells of the faults inside plates from far out", n)
	}
	if !strings.Contains(strings.Join(far.Text(), "\n"), " / ") {
		t.Error("no plate boundary is named")
	}

	california := aim(160, 50, 36, -120, 9)
	near := paint(p, california, 1, night, 3)
	if count(near, major) == 0 || count(near, other) < 50 {
		t.Errorf("over California: %d cells of plate boundary, %d of other faults", count(near, major), count(near, other))
	}

	// Night, lights twinkling: the lines hold from frame to frame.
	builds := p.Builds()
	for s := 3.0; s < 6; s += 0.1 {
		f := paint(p, california, 1, night, s)
		if count(f, major) != count(near, major) || count(f, other) != count(near, other) {
			t.Fatalf("at %.1f s the twinkle broke a fault line", s)
		}
	}
	if p.Builds() != builds {
		t.Error("the fault layer is rebuilt while nothing moves")
	}

	// One kind without the other.
	p.ShowFaults(true, faults.OnlyMain)
	if f := paint(p, california, 0, noon, 0); count(f, major) == 0 || count(f, other) != 0 {
		t.Errorf("main only: %d cells of plate boundary, %d of other faults", count(f, major), count(f, other))
	}
	p.ShowFaults(true, faults.OnlyOthers)
	if f := paint(p, california, 0, noon, 0); count(f, major) != 0 || count(f, other) < 50 {
		t.Errorf("others only: %d cells of plate boundary, %d of other faults", count(f, major), count(f, other))
	}
	if f := paint(p, world, 0, noon, 0); count(f, major)+count(f, other) != 0 {
		t.Error("others only, from far out: something is drawn")
	}

	p.ShowFaults(false, "")
	if f := paint(p, california, 1, night, 3); count(f, major)+count(f, other) != 0 {
		t.Error("fault lines stay after the layer is switched off")
	}
}

// TestAirportLayer: off, nothing of it is drawn; on, hubs show from far
// out and AirportsShown counts them, regional airports and the codes join
// them close in, -hubs keeps it to hubs, and lights twinkling underneath
// never change a mark.
func TestAirportLayer(t *testing.T) {
	p := newPainter(t)
	set, err := aviation.Load(res.Airports)
	if err != nil {
		t.Fatal(err)
	}
	tone := uint8(len(p.palette))
	p.palette = append(p.palette, overlay.Palette(p.styles, aviation.Palette())...)
	p.AirportsWith(set, tone)
	count := func(f *screen.Frame, glyph rune) (n int) {
		for _, c := range f.Cells {
			if c.R == glyph {
				n++
			}
		}
		return n
	}

	world := aim(160, 50, 40, -95, 1)
	if f := paint(p, world, 0, noon, 0); count(f, '◉')+count(f, '○')+count(f, '◦') != 0 {
		t.Fatal("airports are drawn with the layer off")
	}

	p.ShowAirports(true, "")
	far := paint(p, world, 0, noon, 0)
	if n := count(far, '◉'); n < 20 {
		t.Errorf("%d hubs on a whole hemisphere", n)
	}
	if n := count(far, '○') + count(far, '◦'); n != 0 {
		t.Errorf("%d smaller airports from far out", n)
	}
	if shown := p.AirportsShown(); shown[aviation.Hub] != count(far, '◉') {
		t.Errorf("AirportsShown says %d hubs, the frame has %d", shown[aviation.Hub], count(far, '◉'))
	}

	// Close in on Denver: regional airports and codes appear.
	near := aim(160, 50, 39.86, -104.67, 14)
	close := paint(p, near, 0, noon, 0)
	if count(close, '○') == 0 {
		t.Error("no regional airports close in")
	}
	if !strings.Contains(strings.Join(close.Text(), "\n"), "DEN") {
		t.Error("Denver's airport is not named close in")
	}

	p.ShowAirports(true, aviation.OnlyHubs)
	if hubs := paint(p, near, 0, noon, 0); count(hubs, '○')+count(hubs, '◦') != 0 {
		t.Error("-hubs shows smaller airports")
	}

	// At night, with the lights twinkling, every mark stays as it was.
	p.ShowAirports(true, "")
	night := noon.Add(12 * time.Hour)
	a, b := paint(p, near, 1, night, 0), paint(p, near, 1, night, 3.7)
	if count(a, '◉') == 0 || count(a, '◉') != count(b, '◉') || count(a, '○') != count(b, '○') {
		t.Errorf("marks changed as the lights twinkled: %d/%d hubs, %d/%d regional",
			count(a, '◉'), count(b, '◉'), count(a, '○'), count(b, '○'))
	}
	for i, c := range a.Cells {
		if aviation.IsMark(c.R) && b.Cells[i] != c {
			t.Fatalf("an airport's cell changed as the lights twinkled")
		}
	}

	p.ShowAirports(false, "")
	if f := paint(p, world, 0, noon, 0); count(f, '◉') != 0 || p.AirportsShown() != [3]int{} {
		t.Error("airports remain after the layer is switched off")
	}
}

// TestFlightLayer: off, nothing is drawn; on, only the aircraft on this
// side of the Earth are drawn and counted, a tracked flight is named and
// white where traffic is steel, flights that move change the frame
// without rebuilding the picture at rest, and tracked-only leaves one.
func TestFlightLayer(t *testing.T) {
	p := newPainter(t)
	set, err := aviation.Load(res.Airports)
	if err != nil {
		t.Fatal(err)
	}
	tone := uint8(len(p.palette))
	p.palette = append(p.palette, overlay.Palette(p.styles, aviation.Palette())...)
	p.AirportsWith(set, tone)
	planes := func(f *screen.Frame) (n int) {
		for _, c := range f.Cells {
			if aviation.IsFlight(c.R) {
				n++
			}
		}
		return n
	}
	flights := []aviation.Flight{
		{ID: "QK2417", From: "JFK", To: "ORD", Lat: 41, Lon: -80, Heading: 270},
		{ID: "OL101", From: "JFK", To: "LHR", Lat: 44, Lon: -60, Heading: 60, Tracked: true},
		{ID: "ZZ0001", From: "SYD", To: "MEL", Lat: -35, Lon: 148, Heading: 200}, // the far side
	}

	cfg := aim(160, 50, 42, -72, 4)
	if f := paint(p, cfg, 0, noon, 0); planes(f) != 0 {
		t.Fatal("aircraft are drawn with the layer off")
	}

	p.ShowFlights(true, flights, false)
	first := paint(p, cfg, 0, noon, 0)
	if planes(first) != 2 || p.FlightsShown() != 2 {
		t.Errorf("%d aircraft drawn, %d counted; want the two on this side", planes(first), p.FlightsShown())
	}
	if !strings.Contains(strings.Join(first.Text(), "\n"), "OL101") {
		t.Error("the tracked flight is not named")
	}
	white := p.palette[int(tone)+int(aviation.ToneTracked)]
	steel := p.palette[int(tone)+int(aviation.ToneTraffic)]
	var seen [2]bool
	for _, c := range first.Cells {
		if aviation.IsFlight(c.R) {
			seen[0], seen[1] = seen[0] || c.Style == white, seen[1] || c.Style == steel
		}
	}
	if !seen[0] || !seen[1] {
		t.Errorf("tracked in white: %v, traffic in steel: %v", seen[0], seen[1])
	}

	// Flights move; the picture at rest does not have to be built again.
	builds := p.Builds()
	flights[0].Lon, flights[1].Lon = -82, -58
	second := paint(p, cfg, 0, noon, 0)
	if p.Builds() != builds {
		t.Error("moving flights rebuilt the picture at rest")
	}
	if changed(first, second) == 0 {
		t.Error("the flights moved and the frame did not change")
	}

	p.ShowFlights(true, flights, true)
	if n := planes(paint(p, cfg, 0, noon, 0)); n != 1 {
		t.Errorf("%d aircraft with tracked only, want 1", n)
	}
	p.ShowFlights(false, nil, false)
	if n := planes(paint(p, cfg, 0, noon, 0)); n != 0 || p.FlightsShown() != 0 {
		t.Errorf("%d aircraft after the layer is switched off", n)
	}
}
