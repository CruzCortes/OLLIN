// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Chart Painter
//
// Draws a chart (internal/chart) as a block of character cells exactly
// Height rows tall and as wide as it is given: the whole of the talk
// area. Nothing here knows about colours or the terminal; a cell carries
// an Ink, a role, and the talk area decides what each role looks like.
//
// The block, for the kinds with an x axis (line, area, candle, bars):
//
//     NASDAQ Composite               11:42 17,880 ▲ +0.34%    heading
//     Source: ...                                             note / legend
//     17,912 ⢀⡠⠤⠒⠉⠉⠒⠤⣀                                         plot, with the
//            ⠁        ⠉⠢⢄⣀⡠⠔⠊                                  top and bottom
//     17,790                                                  of its range
//            09:30                                  16:00     the x axis
//
// How finely each kind draws, in a cell one character big:
//
//     line     braille: 2 dots across, 4 down
//     area     eighths of a cell, upward
//     bars     eighths upward; halves when some hang below zero
//     candle   halves: body █ ▀ ▄, wick │
//     rank     eighths of a cell, sideways
//     share    whole cells
//
// Draw takes how far through its animation the chart is, 0 to 1. At 1 it
// is the finished chart; every value before that is a frame on the way.
//
// What makes these charts honest, and is held to here:
//
//   - bars and a rank always start at zero; a line, an area or candles
//     show their own range, and say so with the figures at the top and
//     bottom of the axis
//   - one y axis, never two
//   - text is written in text inks; only marks wear a series' colour
//   - several series get a legend; one series does not need one
//   - figures are put on a few things (the latest value, a marked bar,
//     the ends of the axis), never on every point; only a rank and a
//     share, a few rows each, give every row its figure

package plot

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/CruzCortes/OLLIN/internal/chart"
)

// Height is how many rows every chart takes.
const Height = 10

// Ink is the role a cell plays; the talk area gives each role its colour.
type Ink uint8

const (
	Text   Ink = iota // names and labels
	Strong            // the heading, the figures that matter, a marked bar
	Dim               // the axis, notes
	Lead              // the marks of a chart with one series
	Fill              // the body under an area's edge
	Up                // rose: a candle that closed higher, a gain
	Down              // fell: a candle that closed lower, a loss, a bar below zero
	S1                // several lines, or a share's parts, in fixed order
	S2
	S3
	S4
	S5
	S6
)

// Cell is one character of the chart.
type Cell struct {
	R   rune
	Ink Ink
}

// canvas is the block being drawn.
type canvas struct {
	w    int
	rows [][]Cell
}

// newCanvas is a blank block, Height rows of w cells.
func newCanvas(w int) *canvas {
	c := &canvas{w: w, rows: make([][]Cell, Height)}
	for y := range c.rows {
		c.rows[y] = make([]Cell, w)
		for x := range c.rows[y] {
			c.rows[y][x] = Cell{' ', Text}
		}
	}
	return c
}

// set writes one cell; a cell outside the block is skipped.
func (c *canvas) set(x, y int, r rune, ink Ink) {
	if y >= 0 && y < Height && x >= 0 && x < c.w {
		c.rows[y][x] = Cell{r, ink}
	}
}

// put writes text from x rightward and returns the column after it.
func (c *canvas) put(x, y int, s string, ink Ink) int {
	for _, r := range s {
		c.set(x, y, r, ink)
		x++
	}
	return x
}

// putRight writes text ending just before column end.
func (c *canvas) putRight(end, y int, s string, ink Ink) {
	c.put(end-runes(s), y, s, ink)
}

// runes is the width of text in cells.
func runes(s string) int { return len([]rune(s)) }

// cut shortens text to n characters, the last an ellipsis to mark that it
// did; with room for one character or none there is no mark.
func cut(s string, n int) string {
	rs := []rune(s)
	if len(rs) <= n {
		return s
	}
	if n <= 1 {
		return string(rs[:max(n, 0)])
	}
	return string(rs[:n-1]) + "…"
}

/**
 * Draw - One frame of a chart
 *
 * A chart whose animation is none is drawn finished whatever the progress.
 *
 * @param s - The chart; one that chart.Parse returned
 * @param width - Columns to fill; under 1 is taken as 1
 * @param progress - How far through its animation, 0 to 1 (1 = finished);
 *                   held to that range
 * @returns [][]Cell - Height rows of width cells
 */
func Draw(s chart.Spec, width int, progress float64) [][]Cell {
	if width < 1 {
		width = 1
	}
	c := newCanvas(width)
	p := math.Min(math.Max(progress, 0), 1)
	if s.Anim == chart.None {
		p = 1
	}
	switch s.Kind {
	case chart.Line:
		drawLine(c, s, p)
	case chart.Area:
		drawArea(c, s, p)
	case chart.Candle:
		drawCandles(c, s, p)
	case chart.Bars:
		drawBars(c, s, p)
	case chart.Rank:
		drawRank(c, s, p)
	case chart.Share:
		drawShare(c, s, p)
	}
	return c.rows
}

// easeOut makes growth quick at first and gentle at the end.
func easeOut(p float64) float64 { return 1 - math.Pow(1-p, 3) }

// ---------------------------------------------------------------------------
// Figures
// ---------------------------------------------------------------------------

// scale is how a chart's figures are written: divided by unit, with a
// suffix, to a number of decimals — chosen once from the chart's range so
// that every figure on it is written alike.
type scale struct {
	unit     float64
	suffix   string
	decimals int
	mark     string // the chart's own unit ($, %, km)
}

// whole reports whether every value is a whole number: such data is
// written without decimals ("9", not "9.0").
func whole(vals ...float64) bool {
	for _, v := range vals {
		if v != math.Trunc(v) {
			return false
		}
	}
	return true
}

/**
 * scaleFor - Decides how the figures of a chart are written
 *
 * Millions, billions and trillions are written short ("1.25M"). The
 * decimals follow the range: the narrower it is, the more are needed to
 * tell two figures apart.
 *
 * @param lo, hi - The range the chart covers
 * @param mark - The chart's unit ($, %, km); "" for none
 * @param whole - Every value is a whole number: no decimals, unless the
 *                figures are written short
 * @returns scale - The one way every figure on the chart is written
 */
func scaleFor(lo, hi float64, mark string, whole bool) scale {
	sc := scale{unit: 1, mark: mark}
	switch big := math.Max(math.Abs(lo), math.Abs(hi)); {
	case big >= 1e12:
		sc.unit, sc.suffix = 1e12, "T"
	case big >= 1e9:
		sc.unit, sc.suffix = 1e9, "B"
	case big >= 1e6:
		sc.unit, sc.suffix = 1e6, "M"
	}
	switch span := (hi - lo) / sc.unit; {
	case span >= 50 || span == 0:
		sc.decimals = 0
	case span >= 5:
		sc.decimals = 1
	case span >= 0.5:
		sc.decimals = 2
	default:
		sc.decimals = 3
	}
	if whole && sc.suffix == "" {
		sc.decimals = 0
	}
	if sc.suffix != "" && sc.decimals == 0 {
		sc.decimals = 1 // "12M" hides too much; "12.4M"
	}
	return sc
}

// plain is a value in the scale, without the chart's unit.
func (sc scale) plain(v float64) string {
	return grouped(strconv.FormatFloat(v/sc.unit, 'f', sc.decimals, 64)) + sc.suffix
}

// figure is a value in the scale, with the chart's unit.
func (sc scale) figure(v float64) string { return withMark(sc.plain(v), sc.mark) }

// withMark puts a unit on a figure: money before it, a percent or degree
// sign against it, anything else after a space.
func withMark(figure, mark string) string {
	switch mark {
	case "":
		return figure
	case "$", "€", "£", "¥", "₿":
		if strings.HasPrefix(figure, "-") {
			return "-" + mark + figure[1:]
		}
		return mark + figure
	case "%", "°":
		return figure + mark
	}
	return figure + " " + mark
}

// grouped puts commas between the thousands of a number's whole part.
func grouped(n string) string {
	sign := ""
	if strings.HasPrefix(n, "-") {
		sign, n = "-", n[1:]
	}
	whole, frac, _ := strings.Cut(n, ".")
	var b strings.Builder
	for i, d := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	if frac != "" {
		b.WriteString("." + frac)
	}
	return sign + b.String()
}

/**
 * change - Words the move from one value to another, as "▲ +0.52%"
 *
 * It is a percentage when there is something to take it of, and the plain
 * difference when the first value is zero. No move at all is "■ 0".
 *
 * @param from, to - The first value and the latest
 * @param sc - How the chart's figures are written
 * @returns string - The arrow and the figure
 * @returns Ink - Up for a rise, Down for a fall, Dim for no move
 */
func change(from, to float64, sc scale) (string, Ink) {
	d := to - from
	ink, arrow, sign := Up, "▲", "+"
	if d < 0 {
		ink, arrow, sign = Down, "▼", "-"
	}
	if d == 0 {
		return "■ 0", Dim
	}
	if from != 0 {
		return fmt.Sprintf("%s %s%.2f%%", arrow, sign, math.Abs(d/from)*100), ink
	}
	return arrow + " " + sign + sc.plain(math.Abs(d)), ink
}

// ---------------------------------------------------------------------------
// The frame every chart shares
// ---------------------------------------------------------------------------

// piece is a run of text in one ink.
type piece struct {
	text string
	ink  Ink
}

/**
 * heading - Writes row 0: the title on the left, figures on the right
 *
 * The figures win: the title is cut to leave them room and two cells
 * between.
 *
 * @param c - The block
 * @param title - The chart's title
 * @param right - The pieces of the right side, written a space apart; nil
 *                for none
 */
func heading(c *canvas, title string, right []piece) {
	wide := 0
	for i, p := range right {
		if wide += runes(p.text); i > 0 {
			wide++
		}
	}
	x := c.w - wide
	for _, p := range right {
		x = c.put(x, 0, p.text, p.ink) + 1
	}
	room := c.w
	if wide > 0 {
		room = c.w - wide - 2
	}
	c.put(0, 0, cut(title, room), Strong)
}

/**
 * under - Writes row 1: the legend of several series, and the note
 *
 * The note has the row to itself when there is no legend. Beside a legend
 * it is written at the right, and left out when there is not room for
 * eight cells of it.
 *
 * @param c - The block
 * @param s - The chart
 * @param inks - The ink of each series, for the legend; not read when the
 *               chart has one series
 * @returns int - The first row of the plot: 2, or 1 when row 1 was not
 *                needed
 */
func under(c *canvas, s chart.Spec, inks []Ink) int {
	x := 0
	if len(s.Series) > 1 {
		for i, one := range s.Series {
			if x > 0 {
				x += 2
			}
			c.set(x, 1, '■', inks[i])
			x = c.put(x+2, 1, one.Name, Text)
		}
	}
	if s.Note != "" {
		if x == 0 {
			c.put(0, 1, cut(s.Note, c.w), Dim)
			return 2
		}
		if room := c.w - x - 3; room >= 8 {
			c.putRight(c.w, 1, cut(s.Note, room), Dim)
		}
	}
	if x > 0 {
		return 2
	}
	return 1
}

// box is where the marks go, inside the axes.
type box struct {
	x, y, w, h int // top-left cell, size in cells
}

/**
 * axes - Writes the ends of the range and of the x axis
 *
 * The top and bottom of the range go in a gutter left of the plot, which
 * is given up when it would leave the plot under 12 cells wide. The last
 * row is kept for the x axis whether or not its ends are named.
 *
 * @param c - The block
 * @param s - The chart; From and To name the ends of the x axis
 * @param top - The first row of the plot
 * @param lo, hi - The range the plot covers
 * @param sc - How the chart's figures are written
 * @returns box - Where the marks go
 */
func axes(c *canvas, s chart.Spec, top int, lo, hi float64, sc scale) box {
	b := box{y: top, h: Height - 1 - top}
	hiText, loText := sc.plain(hi), sc.plain(lo)
	gutter := max(runes(hiText), runes(loText))
	if c.w-gutter-1 >= 12 {
		b.x = gutter + 1
		c.putRight(gutter, b.y, hiText, Dim)
		c.putRight(gutter, b.y+b.h-1, loText, Dim)
	}
	b.w = c.w - b.x
	if s.From != "" {
		c.put(b.x, Height-1, s.From, Dim)
		c.putRight(c.w, Height-1, s.To, Dim)
	}
	return b
}

// clock is the time of day reached at a point in the animation, when the
// two ends of the x axis are times of day; "" otherwise.
func clock(s chart.Spec, p float64) string {
	from, ok1 := minutes(s.From)
	to, ok2 := minutes(s.To)
	if !ok1 || !ok2 {
		return ""
	}
	if to <= from {
		to += 24 * 60 // through midnight
	}
	at := int(math.Round(from+(to-from)*p)) % (24 * 60)
	return fmt.Sprintf("%02d:%02d", at/60, at%60)
}

// minutes reads "9:30" or "16:00" as minutes after midnight, and reports
// whether the text is a time of day: an hour to 24, two digits of minutes.
func minutes(s string) (float64, bool) {
	h, m, ok := strings.Cut(strings.TrimSpace(s), ":")
	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)
	if !ok || err1 != nil || err2 != nil || hh < 0 || hh > 24 || mm < 0 || mm > 59 || len(m) != 2 {
		return 0, false
	}
	return float64(hh*60 + mm), true
}

/**
 * latest - The heading's right side for a trend
 *
 * @param s - The chart; its From and To decide whether there is a clock
 * @param p - How far through the animation, 0 to 1
 * @param first - The value the trend began at
 * @param now - The value it has reached
 * @param sc - How the chart's figures are written
 * @returns []piece - The time reached, while it is still being drawn and
 *                    the x axis runs between two times of day; the value
 *                    reached; and how it has changed since the first
 */
func latest(s chart.Spec, p, first, now float64, sc scale) []piece {
	var out []piece
	if t := clock(s, p); t != "" && p < 1 {
		out = append(out, piece{t, Dim})
	}
	out = append(out, piece{sc.figure(now), Strong})
	text, ink := change(first, now, sc)
	return append(out, piece{text, ink})
}

// span is the range of some values, never empty: flat data gets room
// either side (a hundredth of its size, at least 1) so that it is drawn
// across the middle.
func span(lo, hi float64) (float64, float64) {
	if hi > lo {
		return lo, hi
	}
	pad := math.Max(math.Abs(lo)*0.01, 1)
	return lo - pad, hi + pad
}

// spread stretches or gathers values to n of them: read off between the
// points when there are no more than n, averaged in groups when more. One
// alone is the last value.
func spread(vals []float64, n int) []float64 {
	out := make([]float64, n)
	switch {
	case n == 1:
		out[0] = vals[len(vals)-1]
	case len(vals) <= n:
		for i := range out {
			out[i] = at(vals, float64(i)/float64(n-1))
		}
	default:
		for i := range out {
			a, b := i*len(vals)/n, (i+1)*len(vals)/n
			sum := 0.0
			for _, v := range vals[a:b] {
				sum += v
			}
			out[i] = sum / float64(b-a)
		}
	}
	return out
}

// at reads a series at a point along it, 0 (first) to 1 (last), on the
// straight line between the two values either side.
func at(vals []float64, t float64) float64 {
	pos := t * float64(len(vals)-1)
	i := int(pos)
	if i >= len(vals)-1 {
		return vals[len(vals)-1]
	}
	f := pos - float64(i)
	return vals[i]*(1-f) + vals[i+1]*f
}

// ---------------------------------------------------------------------------
// line
// ---------------------------------------------------------------------------

// dot is the braille dot of a cell, by column (0 left, 1 right) and row
// (0 top).
var dot = [2][4]rune{{0x01, 0x02, 0x04, 0x40}, {0x08, 0x10, 0x20, 0x80}}

/**
 * drawLine - Draws one to three series as braille lines
 *
 * All share one range, taken from every value of every series. The lines
 * are revealed left to right as p goes from 0 to 1, each dot joined to the
 * one before so that a steep line has no gaps. Where two lines pass
 * through one cell, the cell wears the later series' ink.
 *
 * One series is drawn in the lead ink, and the heading gives the value it
 * has reached and its change since the first. Several are drawn in the
 * series inks under a legend, and the heading gives no figures, only the
 * clock.
 *
 * @param c - The block to draw on
 * @param s - The chart, of kind line
 * @param p - How far through the animation, 0 to 1
 */
func drawLine(c *canvas, s chart.Spec, p float64) {
	inks := []Ink{Lead}
	if len(s.Series) > 1 {
		inks = []Ink{S1, S2, S3}
	}
	lo, hi, ints := math.Inf(1), math.Inf(-1), true
	for _, one := range s.Series {
		for _, v := range one.Values {
			lo, hi = math.Min(lo, v), math.Max(hi, v)
		}
		ints = ints && whole(one.Values...)
	}
	sc := scaleFor(lo, hi, s.Unit, ints)
	lo, hi = span(lo, hi)

	if len(s.Series) == 1 {
		vals := s.Series[0].Values
		heading(c, s.Title, latest(s, p, vals[0], at(vals, p), sc))
	} else {
		var right []piece
		if t := clock(s, p); t != "" && p < 1 {
			right = []piece{{t, Dim}}
		}
		heading(c, s.Title, right)
	}
	b := axes(c, s, under(c, s, inks), lo, hi, sc)

	across, down := b.w*2, b.h*4
	shown := int(math.Ceil(p * float64(across)))
	bits := make([]rune, b.w*b.h)
	owner := make([]Ink, b.w*b.h)
	for n, one := range s.Series {
		ys := spread(one.Values, across)
		prev := -1
		for x := 0; x < shown && x < across; x++ {
			y := int(math.Round((hi - ys[x]) / (hi - lo) * float64(down-1)))
			// Join it to the dot before, so a steep line has no gaps.
			from, to := y, y
			if prev >= 0 && prev < y {
				from = prev + 1
			} else if prev > y {
				to = prev - 1
			}
			for d := from; d <= to; d++ {
				cell := (d/4)*b.w + x/2
				bits[cell] |= dot[x%2][d%4]
				owner[cell] = inks[n]
			}
			prev = y
		}
	}
	for i, m := range bits {
		if m != 0 {
			c.set(b.x+i%b.w, b.y+i/b.w, 0x2800+m, owner[i])
		}
	}
}

// ---------------------------------------------------------------------------
// area
// ---------------------------------------------------------------------------

// eighthsUp fills a cell from the bottom, none to all of it.
var eighthsUp = []rune(" ▁▂▃▄▅▆▇█")

/**
 * drawArea - Draws one series as a filled area, in eighths of a cell
 *
 * The range is the data's own, not from zero, and the lowest value still
 * stands one eighth tall. The top cell of each column is in the lead ink
 * and the cells under it in the fill ink.
 *
 * Animated as draw, the columns are revealed left to right and the heading
 * follows the value reached. Animated as grow, every column rises together
 * from nothing and the heading gives the last value throughout.
 *
 * @param c - The block to draw on
 * @param s - The chart, of kind area
 * @param p - How far through the animation, 0 to 1
 */
func drawArea(c *canvas, s chart.Spec, p float64) {
	vals := s.Series[0].Values
	lo, hi := vals[0], vals[0]
	for _, v := range vals {
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	sc := scaleFor(lo, hi, s.Unit, whole(vals...))
	lo, hi = span(lo, hi)

	t := p
	if s.Anim == chart.Grow {
		t = 1
	}
	heading(c, s.Title, latest(s, p, vals[0], at(vals, t), sc))
	b := axes(c, s, under(c, s, nil), lo, hi, sc)

	shown, rise := b.w, 1.0
	if s.Anim == chart.Grow {
		rise = easeOut(p)
	} else {
		shown = int(math.Ceil(p * float64(b.w)))
	}
	levels := b.h * 8
	for x, v := range spread(vals, b.w) {
		if x >= shown {
			break
		}
		// The lowest value still shows as a sliver: the edge is the data.
		h := int(math.Round((1 + (v-lo)/(hi-lo)*float64(levels-1)) * rise))
		column(c, b, x, h, Lead, Fill)
	}
}

/**
 * column - Draws one upward bar from the bottom of the plot
 *
 * @param c - The block
 * @param b - The plot
 * @param x - The column, counted from the plot's left edge
 * @param h - The bar's height in eighths of a cell; nothing is drawn for
 *            zero or less
 * @param top, body - The ink of the top cell, and of the cells under it
 */
func column(c *canvas, b box, x, h int, top, body Ink) {
	if h <= 0 {
		return
	}
	full, part := h/8, h%8
	for i := 0; i < full; i++ {
		ink := body
		if i == full-1 && part == 0 {
			ink = top
		}
		c.set(b.x+x, b.y+b.h-1-i, '█', ink)
	}
	if part > 0 {
		c.set(b.x+x, b.y+b.h-1-full, eighthsUp[part], top)
	}
}

// ---------------------------------------------------------------------------
// candle
// ---------------------------------------------------------------------------

/**
 * drawCandles - Draws open, high, low and close as candles
 *
 * In half cells: the body between open and close, a wick out to the high
 * and the low. A candle that closed below its open is in the Down ink and
 * any other in the Up ink; the glyphs are the same for both.
 *
 * The candles arrive one at a time as p goes from 0 to 1, the first
 * already there at 0, and the heading gives the latest close against the
 * first open. Candles stand at most three columns apart, from the left.
 * When there are more than columns, neighbours are merged.
 *
 * @param c - The block to draw on
 * @param s - The chart, of kind candle
 * @param p - How far through the animation, 0 to 1
 */
func drawCandles(c *canvas, s chart.Spec, p float64) {
	all := s.Candles
	lo, hi, ints := all[0].Low, all[0].High, true
	for _, k := range all {
		lo, hi = math.Min(lo, k.Low), math.Max(hi, k.High)
		ints = ints && whole(k.Open, k.High, k.Low, k.Close)
	}
	sc := scaleFor(lo, hi, s.Unit, ints)
	lo, hi = span(lo, hi)

	// The heading follows the candles as they arrive.
	seen := int(math.Ceil(p * float64(len(all))))
	seen = min(max(seen, 1), len(all))
	heading(c, s.Title, latest(s, p, all[0].Open, all[seen-1].Close, sc))
	b := axes(c, s, under(c, s, nil), lo, hi, sc)

	// More candles than columns: neighbours are merged, as a longer period
	// would be — first open, last close, highest high, lowest low.
	group := (len(all) + b.w - 1) / b.w
	var ks []chart.OHLC
	for i := 0; i < seen; i += group {
		k := all[i]
		for _, n := range all[i+1 : min(i+group, seen)] {
			k.High, k.Low, k.Close = math.Max(k.High, n.High), math.Min(k.Low, n.Low), n.Close
		}
		ks = append(ks, k)
	}
	columns := (len(all) + group - 1) / group
	step := min(max(b.w/columns, 1), 3)

	halves := b.h * 2
	half := func(v float64) int { return int(math.Round((hi - v) / (hi - lo) * float64(halves-1))) }
	for i, k := range ks {
		ink := Up
		if k.Close < k.Open {
			ink = Down
		}
		wickTop, wickBottom := half(k.High), half(k.Low)
		bodyTop, bodyBottom := half(math.Max(k.Open, k.Close)), half(math.Min(k.Open, k.Close))
		for row := 0; row < b.h; row++ {
			up, down := 2*row, 2*row+1
			inBody := func(h int) bool { return h >= bodyTop && h <= bodyBottom }
			var r rune
			switch {
			case inBody(up) && inBody(down):
				r = '█'
			case inBody(up):
				r = '▀'
			case inBody(down):
				r = '▄'
			case down >= wickTop && up <= wickBottom:
				r = '│'
			default:
				continue
			}
			c.set(b.x+i*step, b.y+row, r, ink)
		}
	}
}

// ---------------------------------------------------------------------------
// bars
// ---------------------------------------------------------------------------

/**
 * drawBars - Draws amounts as upright bars measured from zero
 *
 * When no value is below zero the bars stand on the bottom of the plot,
 * in eighths of a cell. When some are, the bars go both ways from a zero
 * line in half cells, those below it in the Down ink, and a "0" is
 * written on the axis where the line falls between its two ends.
 *
 * Animated as draw, the bars appear one at a time at their full height;
 * otherwise they all grow together. The marked bar is in the Strong ink,
 * and the heading gives its name and figure. The last row carries the
 * ends of the x axis when the chart names them, and otherwise the bars'
 * names. More bars than columns are averaged together, and then no bar
 * is named beneath or drawn as marked.
 *
 * @param c - The block to draw on
 * @param s - The chart, of kind bars
 * @param p - How far through the animation, 0 to 1
 */
func drawBars(c *canvas, s chart.Spec, p float64) {
	vals, names, mark := s.Series[0].Values, s.Labels, s.Mark
	lo, hi := 0.0, 0.0 // bars are measured from zero, always
	for _, v := range vals {
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	sc := scaleFor(lo, hi, s.Unit, whole(vals...))
	if hi == lo {
		hi = lo + 1
	}

	var right []piece
	if mark >= 0 {
		if names[mark] != "" {
			right = append(right, piece{names[mark], Dim})
		}
		right = append(right, piece{sc.figure(vals[mark]), Strong})
	}
	heading(c, s.Title, right)
	b := axes(c, s, under(c, s, nil), lo, hi, sc)

	// More bars than columns: neighbours are averaged, and their names go.
	if len(vals) > b.w {
		vals, names, mark = spread(vals, b.w), nil, -1
	}
	// Few bars are spread across the plot, but never fat: thin marks read
	// better than blocks.
	step := min(max(b.w/len(vals), 1), 12)
	wide := min(max(step/2, 1), 6)

	shown, rise := len(vals), 1.0
	if s.Anim == chart.Draw {
		shown = int(math.Ceil(p * float64(len(vals))))
	} else {
		rise = easeOut(p)
	}

	mixed := lo < 0
	halves := b.h * 2
	zero := int(math.Round(hi / (hi - lo) * float64(halves))) // halves above the zero line
	if row := zero / 2; mixed && b.x > 0 && row > 0 && row < b.h-1 {
		c.putRight(b.x-1, b.y+row, "0", Dim) // where zero is, between the two ends
	}
	for i, v := range vals {
		if i >= shown {
			break
		}
		ink := Lead
		if i == mark {
			ink = Strong
		}
		for dx := 0; dx < wide; dx++ {
			x := i*step + dx
			if !mixed {
				h := int(math.Round(v / hi * float64(b.h*8) * rise))
				if v > 0 && h == 0 && rise == 1 {
					h = 1 // something is not nothing
				}
				column(c, b, x, h, ink, ink)
				continue
			}
			// Some hang below zero: both directions, in half cells.
			n := int(math.Round(math.Abs(v) / (hi - lo) * float64(halves) * rise))
			if v != 0 && n == 0 && rise == 1 {
				n = 1
			}
			from, to := zero-n, zero-1
			if v < 0 {
				from, to = zero, zero+n-1
				if i != mark {
					ink = Down
				}
			}
			for row := 0; row < b.h; row++ {
				up, down := 2*row >= from && 2*row <= to, 2*row+1 >= from && 2*row+1 <= to
				switch {
				case up && down:
					c.set(b.x+x, b.y+row, '█', ink)
				case up:
					c.set(b.x+x, b.y+row, '▀', ink)
				case down:
					c.set(b.x+x, b.y+row, '▄', ink)
				}
			}
		}
	}

	// Names under the bars, as many as fit without touching. The ends of
	// the axis (already written by axes) take the row when they are given.
	if s.From != "" || names == nil {
		return
	}
	free := b.x
	for i, name := range names {
		if name == "" {
			continue
		}
		name = cut(name, 12)
		x := max(b.x+i*step+wide/2-runes(name)/2, b.x)
		if x >= free && x+runes(name) <= c.w {
			ink := Dim
			if i == mark {
				ink = Strong
			}
			free = c.put(x, Height-1, name, ink) + 1
		}
	}
}

// ---------------------------------------------------------------------------
// rank
// ---------------------------------------------------------------------------

// eighthsAcross fills a cell from the left, none to all of it.
var eighthsAcross = []rune(" ▏▎▍▌▋▊▉█")

/**
 * drawRank - Draws named amounts as bars across, a row each
 *
 * The rows are drawn in the order the chart holds them; putting the
 * largest first is chart.Parse's work. Each row is its name, its bar
 * measured from zero in eighths of a cell, and its figure just past the
 * bar's end. The bars grow together to their length. Names are cut to a
 * third of the width (never under six cells), and the figures are left
 * out when they would leave the bars under four cells.
 *
 * @param c - The block to draw on
 * @param s - The chart, of kind rank
 * @param p - How far through the animation, 0 to 1
 */
func drawRank(c *canvas, s chart.Spec, p float64) {
	vals, names := s.Series[0].Values, s.Labels
	hi := 0.0
	for _, v := range vals {
		hi = math.Max(hi, v)
	}
	sc := scaleFor(0, hi, s.Unit, whole(vals...))
	if hi == 0 {
		hi = 1
	}
	heading(c, s.Title, nil)
	top := under(c, s, nil)
	// A few rows are given air between them when there is room.
	pitch := 1
	if top+2*len(vals)-1 <= Height {
		pitch = 2
	}

	nameW, figW := 0, 0
	for i, v := range vals {
		nameW, figW = max(nameW, runes(names[i])), max(figW, runes(sc.figure(v)))
	}
	nameW = min(nameW, max(c.w/3, 6))
	room := c.w - nameW - 1 - 1 - figW // name, space, bar, space, figure
	if room < 4 {
		room = max(c.w-nameW-1, 1)
		figW = 0
	}
	rise := easeOut(p)
	for i, v := range vals {
		y := top + i*pitch
		c.put(0, y, cut(names[i], nameW), Text)
		n := int(math.Round(v / hi * float64(room*8) * rise))
		if v > 0 && n == 0 && rise == 1 {
			n = 1
		}
		x := nameW + 1
		for ; n >= 8; n -= 8 {
			c.set(x, y, '█', Lead)
			x++
		}
		if n > 0 {
			c.set(x, y, eighthsAcross[n], Lead)
			x++
		}
		if figW > 0 {
			c.put(x+1, y, sc.figure(v), Strong)
		}
	}
}

// ---------------------------------------------------------------------------
// share
// ---------------------------------------------------------------------------

/**
 * drawShare - Draws one whole as a bar split into its parts
 *
 * The bar is two rows tall and as wide as the block, each part in its own
 * series ink, and is revealed from the left as p goes from 0 to 1. Under
 * it, from row 4, a legend names every part with its percentage and its
 * figure; the legend is whole from the first frame. The heading gives the
 * total. When the unit is "%" the total and the figures are left out.
 *
 * @param c - The block to draw on
 * @param s - The chart, of kind share
 * @param p - How far through the animation, 0 to 1
 */
func drawShare(c *canvas, s chart.Spec, p float64) {
	vals, names := s.Series[0].Values, s.Labels
	inks := []Ink{S1, S2, S3, S4, S5, S6}
	total := 0.0
	for _, v := range vals {
		total += v
	}
	sc := scaleFor(0, total, s.Unit, whole(vals...))
	// Parts given as percentages already say their share: the figures
	// would only repeat it.
	percents := s.Unit == "%"
	if percents {
		heading(c, s.Title, nil)
	} else {
		heading(c, s.Title, []piece{{"total", Dim}, {sc.figure(total), Strong}})
	}
	top := under(c, s, nil)

	// The bar: every part at least one cell, a cell of air between parts,
	// and the cells left over given to whichever part is owed the most.
	room := c.w - (len(vals) - 1)
	wide := make([]int, len(vals))
	used := 0
	for i, v := range vals {
		wide[i] = max(int(v/total*float64(room)), 1)
		used += wide[i]
	}
	for ; used < room; used++ {
		best, owed := 0, math.Inf(-1)
		for i, v := range vals {
			if d := v/total*float64(room) - float64(wide[i]); d > owed {
				best, owed = i, d
			}
		}
		wide[best]++
	}
	for ; used > room; used-- {
		big := 0
		for i := range wide {
			if wide[i] > wide[big] {
				big = i
			}
		}
		wide[big]--
	}
	shown := int(math.Ceil(easeOut(p) * float64(c.w)))
	x := 0
	for i, w := range wide {
		for ; w > 0; w-- {
			if x < shown {
				c.set(x, top, '█', inks[i])
				c.set(x, top+1, '█', inks[i])
			}
			x++
		}
		x++ // air
	}

	// The legend names every part: a share is never colour alone.
	nameW := 0
	for _, n := range names {
		nameW = max(nameW, runes(n))
	}
	nameW = min(nameW, max(c.w-22, 6))
	for i, v := range vals {
		y := 4 + i
		c.set(0, y, '■', inks[i])
		c.put(2, y, cut(names[i], nameW), Text)
		pct := fmt.Sprintf("%.0f%%", v/total*100)
		if v/total < 0.005 {
			pct = "<1%"
		}
		c.putRight(2+nameW+6, y, pct, Strong)
		if !percents {
			c.put(2+nameW+8, y, sc.figure(v), Dim)
		}
	}
}
