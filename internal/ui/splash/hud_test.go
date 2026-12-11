// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Title Screen Instruments: tests
//
// The instruments drawn round a globe that is described, not drawn: the
// readouts, the room kept clear, the scan, the locks, and leaving.

package splash

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/CruzCortes/OLLIN/internal/ui/screen"
	"github.com/CruzCortes/OLLIN/res"
)

// facts is a globe in the middle of a w x h screen, facing the Atlantic.
func facts(w, h int) Facts {
	return Facts{
		Now: time.Date(2026, 12, 9, 22, 24, 31, 0, time.UTC),
		Lat: 17.2, Lon: -45.6, Over: "Atlantic Ocean", Tilt: 17.2, Spin: 17.2, Zoom: 1,
		SunLat: -22.9, SunLon: -156.1, SunBearing: 4.4, SunInView: true,
		GlobeX: w / 2, GlobeY: h / 2, GlobeR: float64(h) * 0.7,
	}
}

// hudAt tracks the facts and draws the instruments on a fresh frame,
// three rows kept clear below.
func hudAt(h *HUD, fx Facts, w, ht int, elapsed time.Duration) *screen.Frame {
	f := screen.NewFrame(styles, w, ht)
	h.Track(fx, w, ht, elapsed, 3)
	h.Element(w, ht, elapsed, 3).Draw(f)
	return f
}

// TestReadouts: on a large screen the four tables are there and say
// what they were told, and the dial has its numbers; on a small one
// there is no room and no table is shown. A screen far too small must
// not panic.
func TestReadouts(t *testing.T) {
	l := New(res.Title)
	text := strings.Join(hudAt(l.HUD(), facts(200, 60), 200, 60, 2*time.Second).Text(), "\n")
	for _, want := range []string{"VIEW ─", "SUN ─", "SCAN ─", "LOCKS ─", "17.2°N", "45.6°W",
		"ATLANTIC OCEAN", "17.2°/s", "22:24:31", "22.9°S 156.1°W", "NIGHT", "0/5", "000", "270", "SUN"} {
		if !strings.Contains(text, want) {
			t.Errorf("the title screen does not show %q", want)
		}
	}
	small := strings.Join(hudAt(l.HUD(), facts(80, 24), 80, 24, 2*time.Second).Text(), "\n")
	if strings.Contains(small, "VIEW") || strings.Contains(small, "LOCKS") {
		t.Error("tables on a screen with no room for them")
	}
	hudAt(l.HUD(), Facts{}, 3, 2, time.Second) // nothing known, no room: must not panic
	hudAt(New("").HUD(), facts(10, 5), 10, 5, time.Second)
	for rows := 0; rows < 3; rows++ { // fewer rows than are kept clear
		hudAt(New("").HUD(), facts(80, 24), 80, rows, time.Second)
	}
}

// TestDressingKeepsClear: a strip already drawn on is left as it was
// between the tables, no dots go on the bottom rows, there is a
// screenful of lattice and dial, and the middle of the globe is empty.
func TestDressingKeepsClear(t *testing.T) {
	l := New(res.Title)
	const w, h = 200, 60
	h1 := l.HUD()
	fx := facts(w, h)
	f := screen.NewFrame(styles, w, h)
	for y := 0; y < h; y++ {
		for x := 0; x < 12; x++ {
			f.Set(x, y, 'x', 0)
		}
	}
	h1.Track(fx, w, h, time.Second, 3)
	h1.Element(w, h, time.Second, 3).Draw(f)
	lattice := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := f.At(x, y)
			if x < 12 && y > 12 && y < h-12 && c.R != 'x' {
				t.Fatalf("cell %d,%d was taken from what was already there", x, y)
			}
			if isBraille(c.R) {
				lattice++
				if y >= h-3 {
					t.Fatalf("dots on row %d, kept for the hint", y)
				}
			}
		}
	}
	if lattice < 200 {
		t.Errorf("%d cells of lattice and dial, want a screenful", lattice)
	}
	if c := f.At(w/2, h/2); c.R != ' ' {
		t.Errorf("the middle of the globe shows %q", c.R)
	}
}

// TestScan: the ring runs out from the middle of the screen and sets
// off again. It lights nothing but a few diamonds, each as it is
// reached, and different ones each pass.
func TestScan(t *testing.T) {
	const w, h = 200, 60
	if a, b := scanAt(1, w, h), scanAt(2, w, h); b.r <= a.r || a.pass != 0 || a.cx != w || a.cy != h*2 {
		t.Errorf("the ring is %.0f then %.0f out from %.0f,%.0f on pass %d", a.r, b.r, a.cx, a.cy, a.pass)
	}
	if sc := scanAt(scanTravel, w, h); sc.share() != 1 {
		t.Errorf("after its run the ring is %.2f of the way out, want 1", sc.share())
	}
	if sc := scanAt(scanEvery+0.1, w, h); sc.pass != 1 || sc.share() > 0.05 {
		t.Errorf("after one pass: pass %d, %.2f out; want pass 1 near the middle", sc.pass, sc.share())
	}

	// Over a pass, few diamonds are lit, none before the ring is there,
	// and the next pass lights others.
	lit := func(pass int) map[[2]int]bool {
		out := map[[2]int]bool{}
		for at := 0.0; at < scanEvery; at += 0.1 {
			sc := scanAt(float64(pass)*scanEvery+at, w, h)
			for j := 0; j*latticeReach < h*4; j++ {
				for i := 0; i*latticeReach < w*2; i++ {
					if sc.heat(i, j) == 0 {
						continue
					}
					out[[2]int{i, j}] = true
					if away := math.Hypot(float64(i*latticeReach)-sc.cx, float64(j*latticeReach)-sc.cy); away > sc.r {
						t.Fatalf("diamond %d,%d is lit before the ring reaches it", i, j)
					}
				}
			}
		}
		return out
	}
	first, second := lit(0), lit(1)
	all := (w * 2 / latticeReach) * (h * 4 / latticeReach)
	if len(first) == 0 || len(first) > all/8 {
		t.Errorf("%d of %d diamonds lit in a pass, want a few", len(first), all)
	}
	same := 0
	for d := range first {
		if second[d] {
			same++
		}
	}
	if same > len(first)/2 {
		t.Errorf("%d of the %d diamonds lit are lit again the next pass", same, len(first))
	}

	// With the ring far from any of its diamonds, the lattice is at rest:
	// every dot of it the one colour.
	l := New(res.Title)
	f := hudAt(l.HUD(), Facts{}, w, h, 0)
	var rest screen.Style
	for _, c := range f.Cells {
		if isBraille(c.R) {
			if rest == 0 {
				rest = c.Style
			}
			if c.Style != rest {
				t.Fatal("the lattice is lit as the ring sets off: the ring itself must not glow")
			}
		}
	}
}

// TestLocks: a country that is found is taken, numbered and boxed,
// follows its country, and is let go when it is no longer found; one
// behind the logo is never taken, and no more are held than there are
// locks.
func TestLocks(t *testing.T) {
	l := New(res.Title)
	const w, h = 200, 60
	h1 := l.HUD()
	fx := facts(w, h)
	brazil := Blob{Name: "Brazil", Lat: -10, Lon: -52, X0: 40, Y0: 30, X1: 55, Y1: 36}
	hidden := Blob{Name: "Chad", Lat: 15, Lon: 19, X0: 95, Y0: 20, X1: 105, Y1: 24}
	fx.Found = []Blob{brazil, hidden}

	f := hudAt(h1, fx, w, h, time.Second)
	text := strings.Join(f.Text(), "\n")
	if !strings.Contains(text, "01 BRAZIL") || !strings.Contains(text, "10.0°S 52.0°W") || !strings.Contains(text, "1/5") {
		t.Errorf("Brazil is found and not locked")
	}
	if strings.Contains(text, "CHAD") {
		t.Error("a country behind the logo is locked")
	}
	if f.At(39, 29).R != '┌' || f.At(56, 29).R != '┐' || f.At(39, 37).R != '└' || f.At(56, 37).R != '┘' {
		t.Errorf("the brackets are %q %q %q %q, want corners round the country",
			f.At(39, 29).R, f.At(56, 29).R, f.At(39, 37).R, f.At(56, 37).R)
	}

	// It moves with its country, keeping its number.
	fx.Found[0].X0, fx.Found[0].X1 = 44, 59
	f = hudAt(h1, fx, w, h, 1100*time.Millisecond)
	if f.At(43, 29).R != '┌' || !strings.Contains(strings.Join(f.Text(), "\n"), "01 BRAZIL") {
		t.Error("the lock did not follow its country")
	}
	fx.Found = nil
	if strings.Contains(strings.Join(hudAt(h1, fx, w, h, 1200*time.Millisecond).Text(), "\n"), "BRAZIL") {
		t.Error("the lock is kept after its country is gone")
	}

	// More found than there are locks: only so many are held.
	for i := 0; i < lockMost+3; i++ {
		x, y := 8+30*(i%2), 14+7*(i/2)
		fx.Found = append(fx.Found, Blob{Name: string(rune('A' + i)), X0: x, Y0: y, X1: x + 6, Y1: y + 1})
	}
	if text := strings.Join(hudAt(h1, fx, w, h, 1300*time.Millisecond).Text(), "\n"); !strings.Contains(text, "5/5") {
		t.Error("with many countries found, the locks are not all used and no more")
	}
}

// TestLeavingTakesItAway: the words go with the wordmark, the lattice
// is taken off by the first wave, and at the end nothing is left.
func TestLeavingTakesItAway(t *testing.T) {
	l := New(res.Title)
	const w, h = 200, 60
	h1 := l.HUD()
	hudAt(h1, facts(w, h), w, h, 2*time.Second)
	at := func(p float64) *screen.Frame {
		f := screen.NewFrame(styles, w, h)
		h1.Leaving(w, h, p, 3).Draw(f)
		return f
	}
	if !strings.Contains(strings.Join(at(0).Text(), "\n"), "VIEW") {
		t.Error("the tables are gone the moment the leaving begins")
	}
	faded := at(wordGoneBy)
	if strings.Contains(strings.Join(faded.Text(), "\n"), "VIEW") {
		t.Error("the tables are still there once the wordmark has faded")
	}
	whole := inked(faded)
	if whole == 0 {
		t.Fatal("the lattice went with the words")
	}
	if part := inked(at(beatUntil + 0.05)); part == 0 || part >= whole {
		t.Errorf("%d cells of lattice as the first wave crosses, want some but fewer than %d", part, whole)
	}
	if n := inked(at(0.999)); n != 0 {
		t.Errorf("%d cells of lattice at the end, want none", n)
	}
}

// BenchmarkHUD: the instruments on a very large screen. The lattice at
// rest is kept from frame to frame, so a frame costs the copying of it
// and the few diamonds that are lit.
func BenchmarkHUD(b *testing.B) {
	const w, h = 500, 150
	hd := New(res.Title).HUD()
	fx := facts(w, h)
	f := screen.NewFrame(styles, w, h)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		f.Reset(w, h)
		elapsed := time.Duration(i) * 100 * time.Millisecond
		hd.Track(fx, w, h, elapsed, 3)
		hd.Element(w, h, elapsed, 3).Draw(f)
	}
}
