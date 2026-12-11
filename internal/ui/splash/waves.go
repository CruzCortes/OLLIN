// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Splash Logo: The Waves
//
// The rings that run out from the mark when the title screen is left:
// round, flat on the screen, each a thin line that is bright while it
// is young and cools as it goes. They are the focus view's landing
// rings, without a ground to lie on.
//
//   echoes   one short-lived ring for each beat of the heart
//   waves    the mark letting go: its ring first, then its three
//            circles from where each stood, then one from its very
//            centre, all running out past the corners of the screen
//
// What the first wave has passed is uncovered: the title screen's
// dressing is taken off there (hud.go) and whatever the caller has
// waiting underneath is shown (Uncover).

package splash

import (
	"math"

	"github.com/CruzCortes/OLLIN/internal/ui/overlay"
	"github.com/CruzCortes/OLLIN/internal/ui/screen"
)

const (
	// waveCount is how many waves run out, and waveApart how long after
	// one the next sets off, as a share of the letting go.
	waveCount = 5
	waveApart = 0.11

	// clearBy is how much further than the corner of the screen a wave
	// runs before it is over.
	clearBy = 1.08

	// youngUntil is how far through its run a wave stays bright.
	youngUntil = 0.55
)

// waveFrom is where each wave sets off from, as a share of the mark's
// radius: the ring, the three circles, the centre.
var waveFrom = [waveCount]float64{1, circles[0].r, circles[1].r, circles[2].r, 0}

// wave is one ring at one moment, measured in dots.
type wave struct {
	r, half float64
	tone    tone
}

// field is where the waves run: their centre, the mark's radius (0 on a
// screen with no mark) and how far they go, all in dots.
type field struct {
	cx, cy, mark, reach float64
}

// field is the field of a logo as it leaves: the mark has by then
// come to the middle of the screen.
func (d leave) field() field {
	e := d.rest
	fl := field{cx: float64(e.width), cy: float64(d.height/2) * 4}
	if e.mark {
		fl.cx = float64(e.markX()*2 + markCols)
		fl.mark = markCols / extent
	}
	fl.reach = clearBy * math.Hypot(float64(e.width), float64(d.height)*2)
	return fl
}

// letGo is how far through letting go the leaving is: 0 before, 1 over.
func letGo(progress float64) float64 {
	return min(max((progress-beatUntil)/(1-beatUntil), 0), 1)
}

// run is how far through its own run wave k is at this moment; at or
// below 0 it has not set off.
func run(progress float64, k int) float64 {
	return (letGo(progress) - float64(k)*waveApart) / (1 - waveApart*(waveCount-1))
}

// left is how many parts of the mark have let go: the ring, then each
// circle.
func (d leave) left() int {
	n := 0
	for k := 0; k < waveCount-1; k++ {
		if run(d.progress, k) > 0 {
			n++
		}
	}
	return n
}

// radius is how far out a wave is that set off from dots out and is own
// (0 to 1) of the way through its run: fast at first, slower as it goes.
func (fl field) radius(from, own float64) float64 {
	return from + (1-(1-own)*(1-own))*(fl.reach-from)
}

// uncovered is how far out the first wave has got: inside it the title
// screen is over. 0 until it sets off.
func (fl field) uncovered(progress float64) float64 {
	own := run(progress, 0)
	if own <= 0 {
		return 0
	}
	return fl.radius(fl.mark, min(own, 1))
}

// waves is every ring showing at this moment of the leaving.
func (fl field) waves(progress float64) []wave {
	var out []wave
	if fl.mark > 0 {
		b := (progress - alignUntil) / (beatUntil - alignUntil)
		for _, beat := range beats {
			if e := (b - beat[0]) / echoFor; e > 0 && e < 1 {
				out = append(out, wave{r: fl.mark * (1.12 + echoReach*(1-(1-e)*(1-e))), tone: toneWarm})
			}
		}
	}
	for k := 0; k < waveCount; k++ {
		own := run(progress, k)
		if own <= 0 || own >= 1 {
			continue
		}
		w := wave{r: fl.radius(waveFrom[k]*fl.mark, own), tone: toneGlow}
		if own > youngUntil {
			w.tone = toneWarm
		}
		if k == 0 { // the mark's ring thins to a line as it leaves
			w.half = 2 - 2*min(own*6, 1)
		}
		out = append(out, w)
	}
	return out
}

// heat is how lit a point (in dots) is by the rings passing it: 1 on a
// ring, falling to 0 a little way either side.
func (fl field) heat(ws []wave, x, y float64) float64 {
	const width = 9.0
	rho, h := math.Hypot(x-fl.cx, y-fl.cy), 0.0
	for _, w := range ws {
		h = math.Max(h, 1-math.Abs(rho-w.r)/width)
	}
	return h
}

// drawWaves draws the rings over whatever is there.
func (d leave) drawWaves(f *screen.Frame) {
	fl := d.field()
	ws := fl.waves(d.progress)
	if len(ws) == 0 {
		return
	}
	s := blankSheet(&d.rest.logo.rings, f.W, f.H)
	for _, w := range ws {
		s.arc(fl.cx, fl.cy, w.r, w.half, 0, 2*math.Pi, w.tone)
	}
	s.draw(f, 1, false)
}

/**
 * Uncover - What is waiting under the title screen, as far as it shows
 *
 * @param width, height - The screen, in cells
 * @param progress - How far along the leaving is, 0 to 1
 * @param reserve - Rows at the bottom of the screen kept clear at rest
 * @param under - What the screen will show once the title screen is
 *                gone
 * @returns overlay.Element - Draws under, but only inside the first
 *                            wave: nothing until it sets off
 */
func (l *Logo) Uncover(width, height int, progress float64, reserve int, under []overlay.Element) overlay.Element {
	d := l.Leave(width, height, 0, progress, reserve).(leave)
	return uncover{field: d.field(), r: d.field().uncovered(d.progress), under: under}
}

// Letting reports whether, this far into the leaving, the mark has
// begun to let go: from then on the title screen is being taken away.
func Letting(progress float64) bool { return progress > beatUntil }

// uncover is what waits underneath, shown out to r dots from the centre.
type uncover struct {
	field field
	r     float64
	under []overlay.Element
}

// Draw paints the cells of what is underneath that the first wave has
// passed. A cell underneath that shows nothing is left as it is.
func (u uncover) Draw(f *screen.Frame) {
	if u.r <= 0 || len(u.under) == 0 {
		return
	}
	below := screen.NewFrame(f.Styles, f.W, f.H)
	overlay.Draw(below, u.under)
	for y := 0; y < f.H; y++ {
		for x := 0; x < f.W; x++ {
			c := below.At(x, y)
			if c.R == 0 || (c.R == ' ' && c.Style == 0) {
				continue
			}
			if math.Hypot(float64(x*2+1)-u.field.cx, float64(y*4+2)-u.field.cy) <= u.r {
				f.Set(x, y, c.R, c.Style)
			}
		}
	}
}
