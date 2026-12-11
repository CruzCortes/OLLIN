// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Splash Sheet
//
// A sheet of braille dots the size of the screen, for the thin line work
// laid over the title screen: the lattice, the dial round the globe and
// the rings that run out when the screen is left. Every dot has a tone,
// and a cell takes the highest tone that touched it.
//
// A dot is half a column wide and a quarter of a row tall, and a row is
// two columns tall: so dots are square, and a circle counted in dots is
// round on the screen.

package splash

import (
	"math"

	"github.com/CruzCortes/OLLIN/internal/ui/screen"
)

// tone is what a dot is, and so its colour. Higher wins a shared cell.
type tone uint8

const (
	toneNone   tone = iota
	toneGrid        // the lattice at rest
	toneTick        // the dial's small ticks
	toneMajor       // the dial's large ticks
	toneWarm        // lit, cooling
	toneGlow        // lit
	toneAccent      // the one that is picked out
	toneCount       // how many tones there are
)

// toneColours are the theme's colours for each tone: steps of its
// blue-gray, its blue-white glow and its blue.
var toneColours = [toneCount]rgb{
	toneGrid:   {0x26, 0x32, 0x3E},
	toneTick:   {0x34, 0x43, 0x4F},
	toneMajor:  {0x6E, 0x8D, 0xA6},
	toneWarm:   {0x7F, 0xA8, 0xC4},
	toneGlow:   {0xD6, 0xF4, 0xFF},
	toneAccent: {0x7F, 0xE0, 0xFF},
}

// The colours of words: labels, rules and quiet numbers, a new lock.
var (
	inkLabel  = rgb{0x6E, 0x8D, 0xA6}
	inkDim    = rgb{0x4C, 0x62, 0x75}
	inkAccent = rgb{0x7F, 0xE0, 0xFF}
)

// sheet is the dots of a screen of w x h cells.
type sheet struct {
	w, h  int
	bits  []rune
	tones []tone
}

// newSheet is an empty sheet for a screen of w x h cells.
func newSheet(w, h int) *sheet {
	return &sheet{w: w, h: h, bits: make([]rune, w*h), tones: make([]tone, w*h)}
}

// blankSheet is a sheet of w x h cells with nothing on it. It is the one
// kept at *keep, wiped, when there is one: a sheet is as large as the
// screen, and one is wanted every frame, so they are used again and not
// made afresh. A sheet got this way is good until the next call with
// the same keep.
func blankSheet(keep **sheet, w, h int) *sheet {
	s := *keep
	if s == nil || cap(s.bits) < w*h {
		s = newSheet(w, h)
		*keep = s
		return s
	}
	s.w, s.h, s.bits, s.tones = w, h, s.bits[:w*h], s.tones[:w*h]
	clear(s.bits)
	clear(s.tones)
	return s
}

// copyOf makes this sheet the same as another.
func (s *sheet) copyOf(o *sheet) {
	s.w, s.h = o.w, o.h
	s.bits = append(s.bits[:0], o.bits...)
	s.tones = append(s.tones[:0], o.tones...)
}

// has reports whether the dot at (x, y) is lit.
func (s *sheet) has(x, y int) bool {
	if x < 0 || y < 0 || x >= s.w*2 || y >= s.h*4 {
		return false
	}
	return s.bits[(y/4)*s.w+x/2]&brailleBits[y%4][x%2] != 0
}

// wipe puts out every dot of the cells whose middle is less than r dots
// from (cx, cy).
func (s *sheet) wipe(cx, cy, r float64) {
	for y := 0; y < s.h; y++ {
		dy := float64(y*4+2) - cy
		if math.Abs(dy) >= r {
			continue
		}
		half := math.Sqrt(r*r - dy*dy)
		x0 := max(int(math.Floor((cx-half-1)/2)), 0)
		x1 := min(int(math.Ceil((cx+half-1)/2)), s.w-1)
		for x := x0; x <= x1; x++ {
			if math.Abs(float64(x*2+1)-cx) < half {
				s.bits[y*s.w+x], s.tones[y*s.w+x] = 0, toneNone
			}
		}
	}
}

// dot lights the dot at (x, y), counted in dots.
func (s *sheet) dot(x, y int, t tone) {
	if x < 0 || y < 0 || x >= s.w*2 || y >= s.h*4 {
		return
	}
	i := (y/4)*s.w + x/2
	s.bits[i] |= brailleBits[y%4][x%2]
	if t > s.tones[i] {
		s.tones[i] = t
	}
}

// line draws from one point to another, in dots.
func (s *sheet) line(x0, y0, x1, y1 float64, t tone) {
	n := int(math.Max(math.Abs(x1-x0), math.Abs(y1-y0))) + 1
	for k := 0; k <= n; k++ {
		a := float64(k) / float64(n)
		s.dot(int(math.Round(x0+(x1-x0)*a)), int(math.Round(y0+(y1-y0)*a)), t)
	}
}

// arc draws part of a circle round (cx, cy), from angle a0 to a1
// (radians), r dots out and half dots thick each side of that (0 = a
// line one dot thick).
func (s *sheet) arc(cx, cy, r, half, a0, a1 float64, t tone) {
	if r <= 0 {
		return
	}
	steps := int(math.Abs(a1-a0)*(r+half)*1.5) + 1
	for rr := r - half; rr <= r+half+1e-9; rr += 0.5 {
		for k := 0; k <= steps; k++ {
			sin, cos := math.Sincos(a0 + (a1-a0)*float64(k)/float64(steps))
			s.dot(int(math.Floor(cx+rr*cos)), int(math.Floor(cy+rr*sin)), t)
		}
	}
}

// draw puts the sheet on the frame at an opacity. With onlyFree, a cell
// that already shows something is left alone.
func (s *sheet) draw(f *screen.Frame, opacity float64, onlyFree bool) {
	if opacity <= 0 {
		return
	}
	var styles [toneCount]screen.Style
	var made [toneCount]bool
	for y := 0; y < s.h && y < f.H; y++ {
		for x := 0; x < s.w && x < f.W; x++ {
			i := y*s.w + x
			if s.bits[i] == 0 || (onlyFree && f.At(x, y).R != ' ') {
				continue
			}
			t := s.tones[i]
			if !made[t] {
				styles[t], made[t] = ink(f, toneColours[t], opacity), true
			}
			f.Set(x, y, blank+s.bits[i], styles[t])
		}
	}
}
