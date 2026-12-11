// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Focus View: tests
//
// The view painted over made-up ground, and read back from the frame or
// from its canvas: the ground and its layers, a journey, shading, a data
// set and night. The camera, the tracker and the lattice are also driven
// on their own.

package iso

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/CruzCortes/OLLIN/internal/ui/screen"
	"github.com/CruzCortes/OLLIN/internal/world/dataset"
)

// hills is made-up ground: a ridge running north through the middle of
// a square, sea to the west of it, nothing beyond the square.
type hills struct{}

// Height is the ground at a place (Heights).
func (hills) Height(lat, lon, _ float64) (float64, bool, bool) {
	if math.Abs(lat-40) > 3 || math.Abs(lon+100) > 3 {
		return 0, false, false
	}
	if lon < -101.5 {
		return 0, true, true
	}
	return 500 + 2500*math.Exp(-math.Pow((lon+100)*4, 2)) + 300*math.Sin(lat*9), false, true
}

// tones are looks that can be told apart in a frame: a colour number for
// each tone, and for each shade behind it.
func tones(styles *screen.Styles) Looks {
	ink, ground := Colours("#E5484D") // and one colour of the caller's
	l := Looks{Tones: make([]screen.Style, len(ink))}
	for i := range l.Tones {
		l.Tones[i] = styles.Intern(fmt.Sprintf("\x1b[38;5;%dm", i))
	}
	for s := range ground {
		row := make([]screen.Style, len(ink))
		for i := range row {
			row[i] = styles.Intern(fmt.Sprintf("\x1b[38;5;%d;48;5;%dm", i, 100+s))
		}
		l.Shaded = append(l.Shaded, row)
	}
	return l
}

// paint paints one frame of the view, of a size and at a time.
func paint(v *View, w, h int, at time.Time) *screen.Frame {
	styles := screen.NewStyles()
	f := screen.NewFrame(styles, w, h)
	v.Paint(f, tones(styles), at)
	return f
}

// marks counts the cells of a frame with something drawn in them.
func marks(f *screen.Frame) int {
	n := 0
	for _, c := range f.Cells {
		if c.R != ' ' && c.R != 0 {
			n++
		}
	}
	return n
}

// TestViewPaints: the view draws the ground, the layers over it and the
// lattice; each can be turned off, and no size of screen breaks it. A
// layer is given bounds that hold the camera's aim, is not asked for
// anything while it is off, and Ground reports the ridge's heights.
func TestViewPaints(t *testing.T) {
	drew := 0
	layer := &Lines{Id: "borders", Tone: ToneLine, Find: func(b Bounds, _ float64) []Line {
		drew++
		if !b.Holds(40, -100) {
			t.Errorf("the view's bounds %+v do not hold its own aim", b)
		}
		return []Line{{Points: [][]float64{{-101, 39}, {-99, 41}}, Name: "A LINE", At: [2]float64{-100, 40}}}
	}}
	v := NewView(hills{}, layer)
	v.Shading = false
	t0 := time.Now()
	v.Arrive(40, -100, 300, t0)
	later := t0.Add(5 * time.Second)

	for _, size := range [][2]int{{0, 0}, {1, 1}, {7, 3}, {40, 12}, {200, 60}} {
		paint(v, size[0], size[1], later) // must not panic
	}
	if got, want := v.Layers(), []string{TerrainID, "borders"}; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("layers %v", got)
	}

	all := marks(paint(v, 160, 48, later))
	if lo, hi, ok := v.Ground(); !ok || lo < 100 || hi > 3400 || hi-lo < 1000 {
		t.Errorf("the ground in view: %v to %v, ok %v", lo, hi, ok)
	}
	v.Lattice = false
	noGrid := marks(paint(v, 160, 48, later))
	if !v.Show(TerrainID, false) || v.Show("nothing", true) {
		t.Error("Show knows the wrong layers")
	}
	noGround := marks(paint(v, 160, 48, later))
	v.Show("borders", false)
	before := drew
	empty := marks(paint(v, 160, 48, later))
	if !(all > noGrid && noGrid > noGround && noGround > empty) || empty != 0 || drew != before {
		t.Errorf("marks: everything %d, no lattice %d, no ground %d, nothing %d", all, noGrid, noGround, empty)
	}
}

// TestGroundRises: Settling holds from arrival until the rise and the rings
// are over, and a camera with no rise draws the ground with no height.
func TestGroundRises(t *testing.T) {
	v := NewView(hills{})
	t0 := time.Now()
	v.Arrive(40, -100, 300, t0)
	if !v.Settling(t0) || v.Settling(t0.Add(max(riseTime, ringTime)+time.Millisecond)) {
		t.Error("Settling does not follow the rise")
	}
	c := Camera{Span: 300, Rise: 0}
	if c.Stretch() != 0 {
		t.Error("ground with no rise is drawn with height")
	}
}

// TestCamera: the camera flies over the ground the way it faces, and stays
// in bounds; a place turned into km and back is the same place.
func TestCamera(t *testing.T) {
	c := Camera{Lat: 40, Lon: -100, Span: 111.2, Tilt: DefaultTilt}
	c.Fly(1, 0) // a screen forward, facing north
	if math.Abs(c.Lat-41) > 0.01 || math.Abs(c.Lon+100) > 0.01 {
		t.Errorf("north by a span: %v, %v", c.Lat, c.Lon)
	}
	c.Heading = 90
	c.Fly(1, 0)
	if c.Lon <= -100 || math.Abs(c.Lat-41) > 0.01 {
		t.Errorf("east by a span: %v, %v", c.Lat, c.Lon)
	}
	c.Span, c.Tilt, c.Heading = 1, 500, -90
	c.Clamp()
	if c.Span != MinSpan || c.Tilt != MaxTilt || c.Heading != 270 {
		t.Errorf("clamped to %+v", c)
	}
	// A place and back again.
	o := c.optics(200, 100, 0)
	e, n := o.ground(41.5, -98)
	if lat, lon := o.place(e, n); math.Abs(lat-41.5) > 1e-9 || math.Abs(lon+98) > 1e-9 {
		t.Errorf("there and back: %v, %v", lat, lon)
	}
}

// TestTracker: the tracker boxes what is bright, follows it from frame to
// frame under one number, and lets it go when it is gone.
func TestTracker(t *testing.T) {
	var cv Canvas
	draw := func(x0 int) {
		cv.Reset(80, 24)
		for y := 20; y < 44; y++ { // a bright block, 12 cells by 6
			for x := x0 * 2; x < x0*2+24; x++ {
				cv.Dot(x, y, TonePeak)
			}
		}
		for x := 0; x < 160; x += 7 { // and some dim scatter
			cv.Dot(x, 90, ToneLow)
		}
	}
	var tr Tracker
	now := time.Now()
	draw(10)
	if caught := tr.Watch(&cv, now); len(caught) == 0 {
		t.Fatal("nothing was caught")
	}
	for i := 0; i < 20; i++ {
		now = now.Add(100 * time.Millisecond)
		tr.Watch(&cv, now)
	}
	if tr.Count() == 0 {
		t.Fatal("nothing is being followed")
	}
	id := tr.things[0].id
	// It moves a little: the same thing, the same number, nothing new.
	draw(13)
	now = now.Add(100 * time.Millisecond)
	if caught := tr.Watch(&cv, now); len(caught) != 0 || tr.things[0].id != id {
		t.Errorf("a blob that moved was taken for a new one: %v", caught)
	}
	tr.Draw(&cv, func(x, y int) (Spot, bool) { return Spot{Lat: 40, Lon: -100, Metres: 1234, Land: true}, true })
	framed := false
	for _, g := range cv.glyph {
		framed = framed || g == '┌'
	}
	if !framed {
		t.Error("no box was drawn")
	}
	// Gone: it fades and is forgotten.
	cv.Reset(80, 24)
	for i := 0; i < 30; i++ {
		now = now.Add(100 * time.Millisecond)
		tr.Watch(&cv, now)
	}
	if tr.Count() != 0 || len(tr.things) != 0 {
		t.Errorf("still following %d things on an empty screen", len(tr.things))
	}
}

// TestLattice: the lattice is the same at the same moment, lights nothing
// left alone, lights where a pulse passes (which Busy follows), and at rest
// stays off what is already drawn.
func TestLattice(t *testing.T) {
	now := time.Now()
	draw := func(l *Lattice, free bool, at time.Time) *Canvas {
		cv := &Canvas{}
		cv.Reset(60, 20)
		mask := make([]bool, 60*20)
		for i := range mask {
			mask[i] = free
		}
		l.Draw(cv, mask, at)
		return cv
	}
	lit := func(cv *Canvas) (rest, glow int) {
		for i, d := range cv.dots {
			if d != 0 && cv.tone[i] == ToneGrid {
				rest++
			} else if d != 0 {
				glow++
			}
		}
		return
	}
	a, b := &Lattice{}, &Lattice{}
	ca, cb := draw(a, true, now.Add(3*time.Second)), draw(b, true, now.Add(3*time.Second))
	for i := range ca.dots {
		if ca.dots[i] != cb.dots[i] || ca.tone[i] != cb.tone[i] {
			t.Fatal("the same moment drew two lattices")
		}
	}
	if rest, _ := lit(ca); rest == 0 {
		t.Error("no lattice at rest on an empty screen")
	}
	if rest, _ := lit(draw(&Lattice{}, false, now.Add(3*time.Second))); rest != 0 {
		t.Error("the lattice at rest was drawn over the picture")
	}
	// Left alone it is still: nothing lit, now or later.
	_, quiet := lit(ca)
	if _, later := lit(draw(a, true, now.Add(47*time.Second))); quiet != 0 || later != 0 || a.Busy(now) {
		t.Errorf("the lattice lit itself: %d strokes, then %d", quiet, later)
	}
	a.Pulse(60, 40, now.Add(3*time.Second))
	if !a.Busy(now.Add(3500*time.Millisecond)) || a.Busy(now.Add(time.Minute)) {
		t.Error("Busy does not follow the pulse")
	}
	if _, glow := lit(draw(a, false, now.Add(3500*time.Millisecond))); glow <= quiet {
		t.Errorf("a pulse lit nothing: %d lit, %d without it", glow, quiet)
	}
}

// TestTravel: a journey turns the camera to face the place, draws something
// at each part of the crossing, and ends with the camera there, facing the
// way it came. The portal's floor is wider than deep, rings run over the
// ground after landing, and a place next door is gone to without turning.
func TestTravel(t *testing.T) {
	v := NewView(hills{})
	v.Lattice = false
	t0 := time.Now()
	v.Arrive(40, -100, 300, t0)
	paint(v, 160, 48, t0.Add(5*time.Second))

	start := t0.Add(10 * time.Second)
	v.Travel(40, -98.5, 200, start) // due east, near enough
	if !v.Travelling() || !v.Settling(start) {
		t.Fatal("no journey under way")
	}
	paint(v, 160, 48, start.Add(turnTime/2))
	if h := v.Cam.Heading; h <= 5 || h >= 85 || v.Cam.Lat != 40 || v.Cam.Lon != -100 {
		t.Errorf("half way through the turn: heading %v at %v, %v", h, v.Cam.Lat, v.Cam.Lon)
	}
	// The crossing: something is drawn when the diamonds have gathered,
	// when the portal has opened and when it has tipped; and the floor it
	// tips onto is wider than it is deep, as level ground is.
	at := func(share float64) int {
		return marks(paint(v, 160, 48, start.Add(turnTime+time.Duration(share*float64(crossTime)))))
	}
	gathered, portal, tipped := at(untilGathered), at(untilPortal), at(untilTipped)
	if gathered == 0 || portal == 0 || tipped == 0 {
		t.Errorf("the crossing drew %d, %d and %d marks", gathered, portal, tipped)
	}
	o := v.Cam.optics(320, 192, 0)
	floor, ok := o.tile(portalTile, 0)
	if !ok || floor[1][0]-floor[0][0] <= (floor[3][1]-floor[0][1])*1.2 {
		t.Errorf("the floor the portal lies on is %v", floor)
	}
	landed := start.Add(turnTime + crossTime)
	paint(v, 160, 48, landed)
	if v.Travelling() || v.Cam.Lon != -98.5 || v.Cam.Span != 200 || math.Abs(v.Cam.Heading-90) > 2 {
		t.Errorf("landed with the camera at %+v", v.Cam)
	}
	if !v.Settling(landed) || v.Settling(landed.Add(max(riseTime, ringTime)+time.Millisecond)) {
		t.Error("the ground does not stand up after landing")
	}
	// The rings run out over the ground: more is drawn than when they
	// have gone.
	ringing := marks(paint(v, 160, 48, landed.Add(ringTime/2)))
	if still := marks(paint(v, 160, 48, landed.Add(ringTime+riseTime))); ringing <= still {
		t.Errorf("the rings added nothing: %d marks with them, %d without", ringing, still)
	}
	// A place close by is gone to without turning.
	v.Travel(40.05, -98.5, 200, landed)
	if v.trip.by != 0 {
		t.Errorf("turned %v degrees for a place next door", v.trip.by)
	}
	if b := bearing(40, -100, 50, -100); math.Abs(b) > 0.01 {
		t.Errorf("due north is %v", b)
	}
}

// TestShading: shading gives the land a surface and leaves the sea black:
// the land has a background, the open sea has none, the high ridge is
// lighter than the low ground beside it, and it can be turned off.
func TestShading(t *testing.T) {
	v := NewView(hills{})
	v.Lattice = false
	t0 := time.Now()
	v.Arrive(40, -100, 420, t0)
	later := t0.Add(5 * time.Second)
	paint(v, 160, 48, later)
	paint(v, 160, 48, later)

	land, sea, ridge, ridges, low, lows := 0, 0, 0, 0, 0, 0
	for i, sp := range v.g.spot {
		sh := int(v.cv.shade[i])
		switch {
		case sp.Land && sh > 0:
			land++
			if sp.Metres > 2400 {
				ridge, ridges = ridge+sh, ridges+1
			} else if sp.Metres < 900 {
				low, lows = low+sh, lows+1
			}
		case !sp.Land && sh > 0 && sp.Lat != 0:
			sea++
		}
	}
	// A cell on the shore holds both; nowhere else may the sea be shaded.
	if land < 500 || sea*50 > land {
		t.Fatalf("shaded cells: %d of land, %d of sea", land, sea)
	}
	if ridges == 0 || lows == 0 || float64(ridge)/float64(ridges) <= float64(low)/float64(lows) {
		t.Errorf("the ridge (%d cells) is not lighter than the low ground (%d cells)", ridges, lows)
	}
	for i, sh := range v.cv.shade {
		if sh > Shades {
			t.Fatalf("cell %d has shade %d", i, sh)
		}
	}
	v.Shading = false
	paint(v, 160, 48, later)
	for _, sh := range v.cv.shade {
		if sh != 0 {
			t.Fatal("shading is off and a cell is shaded")
		}
	}
}

// TestProportions: a square of level ground at the middle of the view is
// drawn as deep as the sine of the tilt says: never deeper than it is wide,
// and all but square from nearly straight above.
func TestProportions(t *testing.T) {
	for _, tilt := range []float64{MinTilt, DefaultTilt, 45, 62, MaxTilt} {
		o := Camera{Lat: 40, Lon: -100, Span: 100, Tilt: tilt, Rise: 1}.optics(320, 192, 0)
		x0, y0, _ := o.project(-1, o.back-1, 0)
		x1, y1, _ := o.project(1, o.back+1, 0)
		// The near edge is a little wider than the far one; across the
		// middle the square is 2 km of o.focal/o.back dots each.
		wide := 2 * o.focal / o.back
		deep := y0 - y1
		want := math.Sin(tilt * math.Pi / 180)
		if got := deep / wide; math.Abs(got-want) > 0.03 || x1 <= x0 {
			t.Errorf("tilt %v: a square is drawn %.2f as deep as wide, want %.2f", tilt, got, want)
		}
	}
}

// TestData: a data set is laid over the ground: a circle's inside tints the
// cells it covers, its rim and a path are drawn in the data's own tones, a
// point's marker and name are written, and with no set nothing is. Colours
// gives a colour for every tone and every background.
func TestData(t *testing.T) {
	set, err := dataset.Read([]byte(`{
		"circles": [{"lat": 40, "lon": -100, "radius_km": 60, "color": "red"}],
		"paths": [{"color": "green", "points": [{"lat": 39.5, "lon": -101}, {"lat": 40.5, "lon": -99}]}],
		"points": [{"lat": 40.2, "lon": -100.3, "label": "Here", "color": "yellow"}]
	}`), "test.json", dataset.Options{})
	if err != nil {
		t.Fatal(err)
	}
	v := NewView(hills{})
	v.Lattice = false
	t0 := time.Now()
	v.Arrive(40, -100, 420, t0)
	later := t0.Add(5 * time.Second)

	count := func() (washed, inked int, words string) {
		paint(v, 160, 48, later)
		for i := range v.cv.shade {
			if v.cv.shade[i] > Shades {
				washed++
			}
			if v.cv.tone[i] >= ToneData && (v.cv.dots[i] != 0 || v.cv.glyph[i] != 0) {
				inked++
			}
			if v.cv.glyph[i] != 0 && v.cv.tone[i] >= ToneData {
				words += string(v.cv.glyph[i])
			}
		}
		return
	}
	if washed, inked, _ := count(); washed != 0 || inked != 0 {
		t.Fatalf("with no data set: %d cells washed, %d inked", washed, inked)
	}
	v.ShowData(set, 0)
	washed, inked, words := count()
	if washed < 40 || inked < 40 || !strings.Contains(words, "Here") {
		t.Errorf("the set drew %d washed cells, %d inked, words %q", washed, inked, words)
	}
	// A path with no times draws itself over the set's steps: by the
	// last it is all there.
	v.ShowData(set, set.Steps()-1)
	if _, grown, _ := count(); grown <= inked {
		t.Errorf("the path added nothing: %d inked cells, then %d", inked, grown)
	}
	ink, ground := Colours()
	if len(ink) != int(ToneData)+len(dataset.Palette())+len(LitPalette()) || len(ground) != Shades+len(dataset.Palette())+nightShades {
		t.Errorf("%d inks and %d grounds", len(ink), len(ground))
	}
	v.ShowData(nil, 0)
	if washed, inked, _ := count(); washed != 0 || inked != 0 {
		t.Errorf("after the set is taken away: %d washed, %d inked", washed, inked)
	}
}

// TestNightAndLineTones: night dims the ground and lights its towns; day
// leaves it alone; a line can carry a tone of its own, and does not
// recolour a name.
func TestNightAndLineTones(t *testing.T) {
	styles := screen.NewStyles()
	looks := tones(styles)
	paint := func(night Night) *screen.Frame {
		v := NewView(hills{})
		v.Arrive(40, -100, 300, time.Now().Add(-10*time.Second))
		v.ShowNight(night)
		f := screen.NewFrame(styles, 100, 36)
		v.Paint(f, looks, time.Now())
		return f
	}
	day := paint(nil)
	also := paint(func(lat, lon, per float64) (float64, float64) { return 0, 1 })
	dark := paint(func(lat, lon, per float64) (float64, float64) { return 1, 0 })
	lit := paint(func(lat, lon, per float64) (float64, float64) { return 1, 0.9 })
	count := func(f *screen.Frame, st screen.Style) (n int) {
		for _, c := range f.Cells {
			if c.Style == st {
				n++
			}
		}
		return n
	}
	differ := func(a, b *screen.Frame) (n int) {
		for i := range a.Cells {
			if a.Cells[i] != b.Cells[i] {
				n++
			}
		}
		return n
	}
	if differ(day, also) != 0 {
		t.Error("lights show by day")
	}
	if differ(day, dark) < 200 {
		t.Errorf("night changed only %d cells", differ(day, dark))
	}
	_, grounds := Colours()
	navy := 0
	for k := len(grounds) - nightShades; k < len(grounds); k++ {
		for _, st := range looks.Shaded[k] {
			navy += count(dark, st)
		}
	}
	if navy < 200 {
		t.Errorf("%d cells of land are navy at night", navy)
	}
	glow := 0
	for k := len(grounds) - nightShades; k < len(grounds); k++ {
		glow += count(lit, looks.Shaded[k][toneLit(2)])
	}
	if glow < 100 || count(dark, looks.Tones[toneLit(2)]) != 0 {
		t.Errorf("%d cells lit where there are lights", glow)
	}

	// A line with its own tone, under a name.
	var cv Canvas
	cv.Reset(20, 5)
	cv.Text(2, 1, "NAME", ToneHUD)
	cv.Line(0, 6, 39, 6, ToneExtra(0))
	f := screen.NewFrame(styles, 20, 5)
	cv.Flush(f, looks)
	if f.At(3, 1).Style != looks.Tones[ToneHUD] || f.At(10, 1).Style != looks.Tones[ToneExtra(0)] {
		t.Error("a line recoloured the name it passes under, or lost its own tone")
	}
}
