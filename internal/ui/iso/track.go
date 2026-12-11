// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Focus Tracker
//
// Blob tracking: the look of a machine watching the picture. It does to
// the drawn landscape what a camera tracker does to video. Nothing in it
// knows what a mountain is; it sees only where the picture is bright.
//
//   1. Every cell's brightness is read off the canvas (Canvas.Light).
//   2. Cells brighter than most of the picture (a threshold set from the
//      picture itself, so a dim view is tracked as well as a bright one)
//      are joined to their bright neighbours into blobs, and a box is
//      put round each. This is done twice: a middling threshold gives
//      the large boxes, a high one the small boxes inside them.
//   3. A blob that takes up much of the screen is cut into a three by
//      three of smaller boxes, so one mountain range is not one box.
//   4. Boxes are followed from frame to frame: a new box near an old one
//      of the same size class is the same thing, moved. Each thing keeps
//      its number, glides to where it was last seen instead of jumping,
//      and fades when it is lost.
//
// With the boxes: a line threading them from one to its nearest
// neighbour, and leaders from the three oldest large boxes out to a list
// at the right. What is written by a box is true: the height and
// position of the ground behind its middle.

package iso

import (
	"fmt"
	"math"
	"sort"
	"time"
)

const (
	trackMost      = 28   // things followed at once
	bigMost        = 8    // large boxes found in a frame
	smallMost      = 10   // small boxes found in a frame
	bigShare       = 0.87 // a large blob is brighter than this share of the picture
	smallShare     = 0.965
	bigFloor       = 0.22 // and at least this bright
	smallFloor     = 0.42
	bigCells       = 6 // the fewest cells that make a large blob
	smallCells     = 2
	splitWide      = 0.35 // a blob wider than this share of the screen is cut up
	splitTall      = 0.40
	glide          = 10.0 // how quickly a box closes on where its blob is, per second
	threadMost     = 14
	leaderMinWidth = 110 // cells: narrower than this, no list at the side
)

// box is a blob found in one frame, in cells.
type box struct {
	x0, y0, x1, y1 int // x1, y1 are one past the last cell
	cells, level   int
}

// tracked is a thing being followed.
type tracked struct {
	id             int
	level          int
	tx, ty, tw, th float64 // where it was last seen: centre and size, cells
	x, y, w, h     float64 // where its box is drawn
	alpha, life    float64 // how much it shows; what is left of it once lost
	hit, accent    bool    // found this frame; drawn in the accent tone
	born           time.Time
}

// Tracker follows the bright parts of the picture.
type Tracker struct {
	things []*tracked
	last   time.Time
	dice   uint64
	// scratch
	light  []float64
	marked []bool
	stack  []int32
	blob   []int32
}

// Count is how many things are being followed and showing: those that
// have not faded.
func (t *Tracker) Count() int {
	n := 0
	for _, th := range t.things {
		if th.alpha > 0.3 {
			n++
		}
	}
	return n
}

// Reset forgets everything followed.
func (t *Tracker) Reset() { t.things, t.last = nil, time.Time{} }

// roll is the tracker's next random number: the same run of them for
// every Tracker. Reset does not start the run again.
func (t *Tracker) roll() uint64 {
	t.dice = mixBits(t.dice + 0x51ED)
	return t.dice
}

/**
 * Watch - Reads the canvas and follows what is bright on it
 *
 * A box found near a thing of the same level is that thing, moved; any
 * other box is a new thing, while there is room for one. Every thing
 * then glides towards where it was last seen, and one not found in this
 * frame fades and is dropped.
 *
 * @param cv - The canvas, with the ground and layers drawn
 * @param now - Wall-clock time
 * @returns caught - The centres, in dots, of anything caught for the
 *                   first time
 */
func (t *Tracker) Watch(cv *Canvas, now time.Time) (caught [][2]float64) {
	n := cv.W * cv.H
	if cap(t.light) < n {
		t.light, t.marked = make([]float64, n), make([]bool, n)
		t.stack, t.blob = make([]int32, n), make([]int32, n)
	}
	t.light = t.light[:n]
	var hist [256]int
	lit := 0
	for y := 0; y < cv.H; y++ {
		for x := 0; x < cv.W; x++ {
			l := cv.Light(x, y)
			t.light[y*cv.W+x] = l
			if l > 0 {
				hist[int(l*255)]++
				lit++
			}
		}
	}
	// The brightness a share of the lit picture falls under.
	share := func(q float64) float64 {
		sum, want := 0, int(q*float64(lit))
		for v := 0; v < 256; v++ {
			if sum += hist[v]; sum >= want {
				return float64(v) / 255
			}
		}
		return 1
	}
	var found []box
	if lit > 0 {
		found = t.blobs(cv, math.Max(share(bigShare), bigFloor), bigCells, 1, bigMost, found)
		found = t.blobs(cv, math.Max(share(smallShare), smallFloor), smallCells, 2, smallMost, found)
	}

	for _, th := range t.things {
		th.hit = false
	}
	for _, b := range found {
		w, h := float64(b.x1-b.x0), float64(b.y1-b.y0)
		cx, cy := float64(b.x0+b.x1)/2, float64(b.y0+b.y1)/2
		var best *tracked
		bestD := math.Inf(1)
		for _, th := range t.things {
			if th.hit || th.level != b.level {
				continue
			}
			// Cells are twice as tall as wide: measure in cell widths.
			d := math.Hypot(th.tx-cx, (th.ty-cy)*2)
			if d < 2+0.6*math.Max(math.Max(w, h*2), math.Max(th.tw, th.th*2)) && d < bestD {
				best, bestD = th, d
			}
		}
		if best != nil {
			best.tx, best.ty, best.tw, best.th, best.hit, best.life = cx, cy, w, h, true, 1
			continue
		}
		if len(t.things) >= trackMost {
			continue
		}
		t.things = append(t.things, &tracked{
			id: 100000 + int(t.roll()%899999), level: b.level,
			tx: cx, ty: cy, tw: w, th: h, x: cx, y: cy, w: w * 0.3, h: h * 0.3,
			life: 1, hit: true, born: now, accent: t.roll()%100 < 22,
		})
		caught = append(caught, [2]float64{cx * 2, cy * 4})
	}

	// Glide, fade, forget.
	dt := 0.1
	if !t.last.IsZero() {
		dt = math.Min(now.Sub(t.last).Seconds(), 0.5)
	}
	t.last = now
	k := 1 - math.Exp(-dt*glide)
	kept := t.things[:0]
	for _, th := range t.things {
		if !th.hit {
			th.life -= 2 * dt
		}
		th.x += (th.tx - th.x) * k
		th.y += (th.ty - th.y) * k
		th.w += (th.tw - th.w) * k
		th.h += (th.th - th.h) * k
		want := 0.0
		if th.life > 0 {
			want = math.Min(1, th.life*1.5)
		}
		th.alpha += (want - th.alpha) * k
		if th.life > 0 || th.alpha > 0.05 {
			kept = append(kept, th)
		}
	}
	t.things = kept
	return caught
}

/**
 * blobs - Joins bright cells into blobs and boxes the largest
 *
 * Cells at or over the threshold that touch, corners included, are one
 * blob. A blob wider than splitWide of the canvas or taller than
 * splitTall is cut into a three by three of boxes, each round its own
 * cells. It reads the brightness Watch has just taken.
 *
 * @param cv - The canvas, for its size
 * @param threshold - How bright a cell must be, 0 to 1
 * @param fewest - The fewest cells that make a blob
 * @param level - The level its boxes are given: 1 large, 2 small
 * @param most - How many boxes to add at most
 * @param out - The boxes so far
 * @returns []box - out, with a box added for each of the largest blobs
 */
func (t *Tracker) blobs(cv *Canvas, threshold float64, fewest, level, most int, out []box) []box {
	w, h := cv.W, cv.H
	clear(t.marked[:w*h])
	var found []box
	for i := 0; i < w*h; i++ {
		if t.marked[i] || t.light[i] < threshold {
			continue
		}
		sp, n := 0, 0
		t.stack[sp] = int32(i)
		sp++
		t.marked[i] = true
		b := box{x0: w, y0: h, level: level}
		for sp > 0 {
			sp--
			c := int(t.stack[sp])
			t.blob[n] = int32(c)
			n++
			x, y := c%w, c/w
			b.x0, b.y0, b.x1, b.y1 = min(b.x0, x), min(b.y0, y), max(b.x1, x+1), max(b.y1, y+1)
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					nx, ny := x+dx, y+dy
					if nx < 0 || ny < 0 || nx >= w || ny >= h {
						continue
					}
					if j := ny*w + nx; !t.marked[j] && t.light[j] >= threshold {
						t.marked[j] = true
						t.stack[sp] = int32(j)
						sp++
					}
				}
			}
		}
		if n < fewest {
			continue
		}
		b.cells = n
		if float64(b.x1-b.x0) <= splitWide*float64(w) && float64(b.y1-b.y0) <= splitTall*float64(h) {
			found = append(found, b)
			continue
		}
		// Too big for one box: a three by three of them.
		var parts [9]box
		for p := range parts {
			parts[p] = box{x0: w, y0: h, level: level}
		}
		gw, gh := float64(b.x1-b.x0)/3, float64(b.y1-b.y0)/3
		for _, c := range t.blob[:n] {
			x, y := int(c)%w, int(c)/w
			p := &parts[min(2, int(float64(x-b.x0)/gw))+3*min(2, int(float64(y-b.y0)/gh))]
			p.cells++
			p.x0, p.y0, p.x1, p.y1 = min(p.x0, x), min(p.y0, y), max(p.x1, x+1), max(p.y1, y+1)
		}
		for _, p := range parts {
			if p.cells >= fewest {
				found = append(found, p)
			}
		}
	}
	sort.SliceStable(found, func(a, b int) bool { return found[a].cells > found[b].cells })
	if len(found) > most {
		found = found[:most]
	}
	return append(out, found...)
}

/**
 * Draw - Lays the boxes, the thread and the leaders over the canvas
 *
 * Only things that have not faded are drawn. The thread and the leaders
 * go down first, then the boxes and what is written by them, then the
 * thread's knots.
 *
 * @param cv - The canvas
 * @param spot - Says what ground is behind a cell, if any
 */
func (t *Tracker) Draw(cv *Canvas, spot func(x, y int) (Spot, bool)) {
	var live []*tracked
	for _, th := range t.things {
		if th.alpha > 0.3 {
			live = append(live, th)
		}
	}
	if len(live) == 0 {
		return
	}

	// The thread: from the lowest on screen, each to its nearest not yet
	// threaded.
	rest := append([]*tracked(nil), live...)
	sort.SliceStable(rest, func(a, b int) bool { return rest[a].y > rest[b].y })
	if len(rest) > threadMost {
		rest = rest[:threadMost]
	}
	path := []*tracked{rest[0]}
	for rest = rest[1:]; len(rest) > 0; {
		p, bi, bd := path[len(path)-1], 0, math.Inf(1)
		for i, q := range rest {
			if d := math.Hypot(q.x-p.x, (q.y-p.y)*2); d < bd {
				bi, bd = i, d
			}
		}
		path = append(path, rest[bi])
		rest = append(rest[:bi], rest[bi+1:]...)
	}
	for i := 1; i < len(path); i++ {
		a, b := path[i-1], path[i]
		cv.Line(int(a.x*2), int(a.y*4), int(b.x*2), int(b.y*4), ToneDim)
	}

	// Leaders: the oldest large boxes, out to a list at the right.
	if cv.W >= leaderMinWidth {
		var big []*tracked
		for _, th := range live {
			if th.level == 1 {
				big = append(big, th)
			}
		}
		sort.SliceStable(big, func(a, b int) bool { return big[a].born.Before(big[b].born) })
		const listWidth = 30
		listX := cv.W - listWidth - 3
		for i := 0; i < len(big) && i < 3; i++ {
			th := big[i]
			row := int(float64(cv.H) * (0.30 + 0.14*float64(i)))
			edge := int(th.x + th.w/2)
			if edge+8 > listX {
				continue
			}
			sp, ok := spot(int(th.x), int(th.y))
			if !ok {
				continue
			}
			cv.Line(edge*2, int(th.y*4), edge*2+8, int(th.y*4), ToneDim)
			cv.Line(edge*2+8, int(th.y*4), listX*2-2, row*4+2, ToneDim)
			cv.Put(listX, row, '▌', ToneHUD)
			cv.Text(listX+2, row, fmt.Sprintf("%c  %s  %s", 'A'+i, metres(sp.Metres), where(sp)), ToneHUD)
		}
	}

	// The boxes, over the lines.
	for _, th := range live {
		tone := ToneHUD
		if th.accent {
			tone = ToneAccent
		}
		x0, y0 := int(math.Round(th.x-th.w/2))-1, int(math.Round(th.y-th.h/2))-1
		x1, y1 := int(math.Round(th.x+th.w/2)), int(math.Round(th.y+th.h/2))
		if th.level == 1 {
			frame(cv, x0, y0, x1, y1, tone)
			label := fmt.Sprintf("%06d", th.id)
			if sp, ok := spot(int(th.x), int(th.y)); ok {
				label = fmt.Sprintf("%06d  %s", th.id, metres(sp.Metres))
				cv.Text(x0+1, y1+1, where(sp), ToneDim)
			}
			cv.Text(x0, y0-1, label, tone)
		} else {
			corners(cv, x0, y0, x1, y1, tone)
			cv.Text(x0, y0-1, fmt.Sprintf("%04d", th.id%10000), ToneDim)
		}
	}
	// The thread's knots, and one picked out.
	for i, p := range path {
		mark, tone := '·', ToneHUD
		if i == 1 {
			mark, tone = '◉', ToneAccent
		}
		cv.Put(int(p.x), int(p.y), mark, tone)
	}
}

// frame draws a thin box.
func frame(cv *Canvas, x0, y0, x1, y1 int, t Tone) {
	for x := x0 + 1; x < x1; x++ {
		cv.Put(x, y0, '─', t)
		cv.Put(x, y1, '─', t)
	}
	for y := y0 + 1; y < y1; y++ {
		cv.Put(x0, y, '│', t)
		cv.Put(x1, y, '│', t)
	}
	corners(cv, x0, y0, x1, y1, t)
}

// corners draws only a box's corners.
func corners(cv *Canvas, x0, y0, x1, y1 int, t Tone) {
	cv.Put(x0, y0, '┌', t)
	cv.Put(x1, y0, '┐', t)
	cv.Put(x0, y1, '└', t)
	cv.Put(x1, y1, '┘', t)
}

// metres writes a height ("4,012 m").
func metres(m float64) string {
	n := int(math.Round(m))
	if n >= 1000 {
		return fmt.Sprintf("%d,%03d m", n/1000, n%1000)
	}
	return fmt.Sprintf("%d m", n)
}

// where writes a position ("39.12N 106.44W").
func where(s Spot) string {
	ns, ew := 'N', 'E'
	if s.Lat < 0 {
		ns = 'S'
	}
	if s.Lon < 0 {
		ew = 'W'
	}
	return fmt.Sprintf("%.2f%c %.2f%c", math.Abs(s.Lat), ns, math.Abs(s.Lon), ew)
}
