// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Splash Locks
//
// The title screen's blob detection: a few of the countries in view
// are picked out with corner brackets, a number and their name, the way
// a tracker boxes what it has found.
//
// The caller says which countries could be boxed and where each is on
// the screen (Facts.Found). A country is taken as soon as it is found,
// if there is a lock to spare and room for its box, and is then
// followed frame by frame as the globe carries it along. It is let go
// when it is no longer among those found: turned out of sight, grown
// too large or small, or gone behind the logo.
//
// A lock keeps its number for as long as it is held. It is drawn in the
// theme's blue for a moment when it is new.

package splash

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/CruzCortes/OLLIN/internal/ui/screen"
)

const (
	lockMost  = 5                      // countries held at once
	lockFresh = 900 * time.Millisecond // how long a new lock stands out

	// A country is boxed only between these sizes, in cells.
	lockMinW, lockMaxW = 4, 38
	lockMinH, lockMaxH = 2, 14
)

// lock is a country being followed.
type lock struct {
	id    int
	since time.Duration
	blob  Blob
}

// label is what is written over a lock's top corner; where it is on
// the Earth is written under its bottom one.
func (k lock) label() string { return fmt.Sprintf("%02d %s", k.id, strings.ToUpper(k.blob.Name)) }

// box is the cells a lock takes up with its brackets and its words:
// x0, y0 to x1, y1, the last included.
func (k lock) box() (x0, y0, x1, y1 int) {
	b := k.blob
	x0, y0, x1, y1 = b.X0-1, b.Y0-2, b.X1+1, b.Y1+2
	return x0, y0, max(x1, x0+max(len([]rune(k.label())), len([]rune(place(b.Lat, b.Lon))))), y1
}

/**
 * Track - Gives the instruments the facts of this frame
 *
 * Call once a frame, before drawing: this is where locks are taken,
 * moved along and let go.
 *
 * @param fx - What is known about the globe now
 * @param width, height - The screen, in cells
 * @param elapsed - Time since the app started
 * @param reserve - Rows at the bottom of the screen kept clear
 */
func (h *HUD) Track(fx Facts, width, height int, elapsed time.Duration, reserve int) {
	h.facts, h.lastAt = fx, elapsed
	logo := h.logo.Element(width, height, elapsed, 1, reserve).(element)

	// Those that may be boxed: of a fair size, on the screen, and clear
	// of the logo.
	ok := func(b Blob) bool {
		w, hh := b.X1-b.X0+1, b.Y1-b.Y0+1
		if w < lockMinW || w > lockMaxW || hh < lockMinH || hh > lockMaxH {
			return false
		}
		x0, y0, x1, y1 := lock{blob: b}.box()
		if x0 < 0 || y0 < 0 || x1 >= width || y1 >= height-reserve {
			return false
		}
		return logo.clearOf(x0, y0, x1, y1)
	}
	found := map[string]Blob{}
	var names []string
	for _, b := range fx.Found {
		if _, twice := found[b.Name]; !twice && ok(b) {
			found[b.Name] = b
			names = append(names, b.Name)
		}
	}

	// Those held move with their country, or are let go.
	kept := h.locks[:0]
	for _, k := range h.locks {
		if b, still := found[k.blob.Name]; still {
			k.blob = b
			kept = append(kept, k)
			delete(found, k.blob.Name)
		}
	}
	h.locks = kept

	// Those newly found are taken, while there are locks to spare.
	sort.Strings(names)
	for _, name := range names {
		b, free := found[name]
		if !free || len(h.locks) >= lockMost {
			continue
		}
		k := lock{blob: b, since: elapsed}
		if h.overlaps(k) {
			continue
		}
		h.named++
		k.id = (h.named-1)%99 + 1
		h.locks = append(h.locks, k)
	}
}

// overlaps reports whether a lock would be drawn over one already held.
func (h *HUD) overlaps(k lock) bool {
	x0, y0, x1, y1 := k.box()
	for _, o := range h.locks {
		ox0, oy0, ox1, oy1 := o.box()
		if x1 >= ox0 && x0 <= ox1 && y1 >= oy0 && y0 <= oy1 {
			return true
		}
	}
	return false
}

// clearOf reports whether a box of cells (x0, y0 to x1, y1, the last
// included) is clear of the logo on the title screen: of the round
// mark, and of the wordmark under it.
func (e element) clearOf(x0, y0, x1, y1 int) bool {
	l := e.logo
	w := l.wordW - l.wordIndent
	wx0, wy0 := (e.width-w)/2-1, e.y-1
	if e.mark {
		// The nearest the box comes to the middle of the mark.
		mx, my := float64(e.markX())+markCols/2, float64(e.y)+MarkRows/2
		nx := min(max(mx, float64(x0)), float64(x1)+1)
		ny := min(max(my, float64(y0)), float64(y1)+1)
		if math.Hypot(nx-mx, (ny-my)*rowAspect) < markCols/2+2 {
			return false
		}
		wy0 += MarkRows + gap
	}
	return x1 < wx0 || x0 > wx0+w+1 || y1 < wy0 || y0 > wy0+len(l.word)+1
}

// drawLocks draws the brackets and words of each lock.
func (e hud) drawLocks(f *screen.Frame, bottom int) {
	glow := ink(f, toneColours[toneGlow], e.opacity)
	name := ink(f, white, e.opacity)
	quiet := ink(f, inkLabel, e.opacity)
	fresh := ink(f, inkAccent, e.opacity)
	put := func(x, y int, text string, st screen.Style) {
		if y < 0 || y >= bottom {
			return
		}
		for i, r := range []rune(text) {
			f.Set(x+i, y, r, st)
		}
	}
	for _, k := range e.locks {
		b := k.blob
		x0, y0, x1, y1 := b.X0-1, b.Y0-1, b.X1+1, b.Y1+1
		frame, title := glow, name
		if e.elapsed-k.since < lockFresh {
			frame, title = fresh, fresh
		}
		put(x0, y0, "┌─", frame)
		put(x1-1, y0, "─┐", frame)
		put(x0, y1, "└─", frame)
		put(x1-1, y1, "─┘", frame)
		put(x0, y0-1, k.label(), title)
		put(x0, y1+1, place(b.Lat, b.Lon), quiet)
	}
}
