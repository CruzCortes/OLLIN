// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Splash Dial
//
// The ring of ticks round the globe on the title screen, like the
// bezel of an instrument: a small tick every few degrees, a large one
// and a number every thirty, counted clockwise from the top.
//
// Two things move on it, and both are true:
//
//   the pointer   a short bright arc just inside the ticks, at the
//                 longitude facing the viewer read as a bearing. It
//                 goes once round as the globe turns once
//   the sun       a long tick and the word SUN, the way the place
//                 where the sun is overhead lies from the middle of
//                 the globe. It is quiet while that place is on the
//                 far side
//
// The ticks are drawn only where the screen is empty.

package splash

import (
	"fmt"
	"math"

	"github.com/CruzCortes/OLLIN/internal/ui/screen"
)

// The dial's measures, in dots out from the globe's edge.
const (
	dialPointer = 3.0  // the pointer's arc
	dialFrom    = 5.0  // where the ticks begin
	dialMinor   = 3.0  // how long a small tick is
	dialMajor   = 6.0  // and a large one
	dialSun     = 9.0  // and the sun's, which starts a dot further in
	dialWords   = 16.0 // where the numbers are written

	pointerSpread = 7.0  // degrees the pointer reaches each side
	sunKeepOut    = 13.0 // degrees round the sun in which no number is written
)

// drawDial draws the dial on rows above bottom.
func (e hud) drawDial(f *screen.Frame, bottom int) {
	fx := e.facts
	if fx.GlobeR <= 0 || bottom <= 0 {
		return
	}
	gx, gy := float64(fx.GlobeX*2+1), float64(fx.GlobeY*4+2)
	edge := fx.GlobeR * 2
	step := 6
	if fx.GlobeR < 30 {
		step = 10
	}
	at := func(deg, r float64) (x, y float64) {
		sin, cos := math.Sincos(deg * math.Pi / 180)
		return gx + r*sin, gy - r*cos
	}
	sun := fx.SunBearing * 180 / math.Pi

	s := blankSheet(&e.HUD.ticks, e.width, min(e.height, bottom))
	for deg := 0; deg < 360; deg += step {
		long, t := dialMinor, toneTick
		if deg%30 == 0 {
			long, t = dialMajor, toneMajor
		}
		x0, y0 := at(float64(deg), edge+dialFrom)
		x1, y1 := at(float64(deg), edge+dialFrom+long)
		s.line(x0, y0, x1, y1, t)
	}
	sunTone := toneMajor
	if fx.SunInView {
		sunTone = toneGlow
	}
	x0, y0 := at(sun, edge+dialFrom-1)
	x1, y1 := at(sun, edge+dialFrom+dialSun)
	s.line(x0, y0, x1, y1, sunTone)
	a := (fx.Lon - 90) * math.Pi / 180 // the sheet's angles run from the right
	s.arc(gx, gy, edge+dialPointer, 0.5, a-pointerSpread*math.Pi/180, a+pointerSpread*math.Pi/180, toneAccent)
	s.draw(f, e.opacity, true)

	// The numbers, and the sun's name.
	word := func(deg float64, text string, c rgb) {
		x, y := at(deg, edge+dialWords)
		row := int(math.Floor(y / 4))
		if row < 0 || row >= bottom {
			return
		}
		col := int(math.Round(x/2 - float64(len(text))/2))
		st := ink(f, c, e.opacity)
		for i, r := range text {
			f.Set(col+i, row, r, st)
		}
	}
	for deg := 0; deg < 360; deg += 30 {
		if math.Abs(math.Remainder(float64(deg)-sun, 360)) < sunKeepOut {
			continue
		}
		word(float64(deg), fmt.Sprintf("%03d", deg), inkDim)
	}
	if fx.SunInView {
		word(sun, "SUN", white)
	} else {
		word(sun, "SUN", inkDim)
	}
}
