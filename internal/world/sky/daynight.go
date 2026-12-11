// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Day/Night Cycle Layer
//
// The "daynight" world layer (aliases "dnc", "day-night" and "night"):
// shows, in real time, which part of the Earth is in daylight and which is
// in the dark.
//
//   day side     untouched — the globe exactly as it looks with the layer off
//   night side   the globe's lines sink to dark navy, and the places people
//                live light up in warm yellow, sparkling
//   between      a soft band: the lines darken and the lights come up as the
//                sun goes from the horizon to 6° below it (civil twilight,
//                the real period in which street lights switch on)
//
// The layer does not own a screen. It works in two steps, split by how
// often each has to run:
//
//   Lay      once per VIEW. Handed the globe's rune grid and a function
//            that says which place each screen cell shows, it works out the
//            whole layer AT REST: which cells are dark, which hold a light
//            and how bright. It writes the light glyphs into the grid and
//            returns a Field holding a TONE per cell — an index into
//            Palette that the compositor turns into colour (tone 0 means
//            "leave it alone"). This is the expensive step: trigonometry
//            and a lights lookup for every cell on screen.
//
//   Twinkle  once per FRAME. Changes the tone of the lights that are
//            animating at that instant. This is the cheap step: a few
//            hundred lights, nothing else.
//
// While the view holds still the caller keeps the Field and only calls
// Twinkle, so an animation frame costs microseconds and changes only the
// cells that actually twinkle.
//
// THE TWINKLE BUDGET. Zoomed out, a few hundred lights are on screen and
// all of them animate. Zoomed in over Europe there are ten thousand. If all
// of those flickered, a fifth of the screen would change colour every
// frame: unreadable noise to look at, and a megabyte a second for the
// terminal to parse. So at most twinkleBudget lights animate at once; the
// rest hold a steady tone. The picture is as lively at every zoom, and its
// cost does not grow with how much is on screen.
//
// Every animating light gets its own slow flicker and its own rare flash
// to white, timed by a hash of the light's cell on the EARTH, so a city
// keeps its rhythm while the globe turns under it. A frame is still a
// pure function of what Lay was given (the view, the sun, the strength,
// the outage) and the seconds: the Field is a cache of the former, never
// state.

package sky

import (
	"fmt"
	"math"
	"sort"
	"time"

	world "github.com/CruzCortes/OLLIN/internal/world/core"
)

// DayNightID is the layer's canonical name.
const DayNightID = "daynight"

const (
	// Tones 1..navySteps darken the globe's own lines toward navy.
	navySteps = 6
	// Tones after that are the light ramp, dim ember up to sparkle white.
	lightSteps = 14
	lightBase  = 1 + navySteps

	// The sun's altitude at which the fade into night is complete. Between
	// the horizon (0°) and here is civil twilight.
	twilightDeg = 6.0

	// A light dimmer than this (before the lift) is not drawn.
	lightFloor = 0.045
	// A light at least this bright (after the lift) replaces a border glyph.
	borderYield = 0.45

	// twinkleBudget is the most lights that animate at once (see the file
	// header). About a fifth of animating lights change tone on any given
	// frame, so this bounds an animation frame to roughly a hundred cells.
	twinkleBudget = 600

	// The screen is refreshed in twinkleBands horizontal bands, one band
	// per twinkleTick, taking turns down the screen and back up (see
	// Twinkle).
	twinkleTick  = 0.1 // seconds; the animation's frame interval
	twinkleBands = 3

	tau = 2 * math.Pi
)

// Night-side colours. navy is where the globe's lines end up in full dark;
// the light ramp runs from a faint ember through warm yellow to near white.
var (
	navy      = rgb{0x26, 0x33, 0x52}
	lightRamp = []stop{
		{0.00, rgb{0x6B, 0x4E, 0x1A}}, // ember: a village at dusk
		{0.35, rgb{0xC2, 0x8A, 0x2C}}, // amber
		{0.65, rgb{0xF5, 0xC2, 0x4B}}, // warm yellow
		{0.88, rgb{0xFF, 0xE3, 0x94}},
		{1.00, rgb{0xFF, 0xF8, 0xE8}}, // the white of a sparkle
	}
)

// Locate maps a screen cell to the place on Earth it shows. ok is false for
// cells that are off the globe; edge is true for cells on the globe's rim
// rather than its face (they are shaded, but never given a light).
type Locate func(x, y int) (lat, lon float64, edge, ok bool)

// DayNight is the day/night cycle layer.
type DayNight struct {
	lights *Lights

	// Outage, when set, says how much of the lights are out at a place:
	// 0 = untouched, 1 = nothing left. Lay dims lights by it and drops
	// those that are at least half out. Whoever darkens the world (see
	// internal/world/ruin) sets it before Lay and may change it between
	// calls; nil means every light is on.
	Outage func(lat, lon float64) float64
}

/**
 * NewDayNight - Creates the layer over a night-lights grid
 *
 * @param lights - Brightness pyramid (LoadLights). May be nil: the night
 *                 side then darkens without city lights.
 * @returns *DayNight - The layer, with every light on (Outage is nil)
 */
func NewDayNight(lights *Lights) *DayNight {
	return &DayNight{lights: lights}
}

/**
 * Settled - Reports whether anyone lives at a place, going by its lights
 *
 * True by day as well as by night: it reads the lights grid, not what is
 * currently drawn.
 *
 * @param lat, lon - Degrees
 * @param degPerCell - Degrees of ground one screen cell spans
 * @returns settled - True where a light would show at night
 * @returns cell - Stable identity of the place (see Lights.Sample)
 */
func (d *DayNight) Settled(lat, lon, degPerCell float64) (settled bool, cell uint32) {
	if d == nil || d.lights == nil {
		return false, 0
	}
	bright, cell := d.lights.Sample(lat, lon, degPerCell)
	return bright >= lightFloor, cell
}

/**
 * Night - How dark a place is, and how bright its lights
 *
 * For views that draw the ground themselves (the focus view): the same
 * dusk and the same lights as Lay gives the globe, a place at a time.
 *
 * @param lat, lon - Degrees
 * @param degPerCell - Degrees of ground one screen cell spans
 * @param sun - Where the sun is
 * @returns dark - 0 in daylight, rising to 1 at the end of twilight
 * @returns bright - 0 (no light) to 1 (a city's core), less what is out
 */
func (d *DayNight) Night(lat, lon, degPerCell float64, sun Sun) (dark, bright float64) {
	dark = smooth(-sun.SinAltitude(lat, lon) / math.Sin(twilightDeg*deg))
	if d == nil || d.lights == nil || dark <= 0 {
		return dark, 0
	}
	bright, _ = d.lights.Sample(lat, lon, degPerCell)
	if bright < lightFloor {
		return dark, 0
	}
	if d.Outage != nil {
		out := d.Outage(lat, lon)
		if out >= 0.5 {
			return dark, 0
		}
		bright *= 1 - out
	}
	return dark, math.Sqrt(bright)
}

// Layer is the layer's descriptor for the world layer set.
func (d *DayNight) Layer() world.Layer {
	return world.Layer{
		ID:          DayNightID,
		Aliases:     []string{"dnc", "day-night", "night"},
		Title:       "Day/night cycle",
		Description: "Real-time daylight and darkness, with city lights on the night side.",
		Status: func() string {
			s := SunAt(time.Now())
			return "sun overhead " + coord(s.Lat, s.Lon)
		},
	}
}

/**
 * Palette - The colours behind the tones Lay and Twinkle give
 *
 * Tone 0 is base, tones 1..navySteps step from base to navy, and the
 * lightSteps tones after them are the light ramp, dimmest first.
 *
 * @param base - The globe's own colour ("#536378"); tone 0
 * @returns []string - Hex colours indexed by tone
 */
func Palette(base string) []string {
	b := parseHex(base)
	out := make([]string, 0, lightBase+lightSteps)
	out = append(out, base)
	for i := 1; i <= navySteps; i++ {
		out = append(out, mix(b, navy, float64(i)/navySteps).hex())
	}
	for i := 0; i < lightSteps; i++ {
		out = append(out, ramp(float64(i)/(lightSteps-1)).hex())
	}
	return out
}

// recede is how far the globe's own lines step back toward black while
// something else is being pointed out.
const recede = 0.45

/**
 * Receded - The same palette with the globe's own lines dulled
 *
 * For when one place is being pointed out and everything else should step
 * back. Tone 0 and the navy tones (the globe's lines by day and by night)
 * are darkened; the light ramp is left alone, so city lights look the same.
 *
 * @param base - The globe's own colour, as for Palette
 * @returns []string - Hex colours indexed by tone, same length as Palette
 */
func Receded(base string) []string {
	out := Palette(base)
	for i := 0; i < lightBase; i++ {
		out[i] = mix(parseHex(out[i]), rgb{}, recede).hex()
	}
	return out
}

// Field is the day/night layer laid over one view of the globe, at rest.
// Keep it for as long as the view, the sun, the strength and the outage
// stay the same.
type Field struct {
	Tones [][]uint8 // tone per cell, same shape as the grid; 0 = untouched
	Lit   int       // how many cells hold a light

	twinkling []light // the lights that animate (at most twinkleBudget)
}

// light is one animating light: where it is, and its private rhythm.
type light struct {
	x, y    int32
	bright  float32 // brightness of the place, 0..1 (after the lift)
	dark    float32 // how far into the night the place is, 0..1
	a, b, c float32 // timing seeds, each in [0, 1)
	pick    float32 // its ticket for the budget: the lowest tickets win
}

/**
 * Lay - Works out the layer at rest for one view of the globe
 *
 * @param grid - The globe's rune grid; light glyphs are written into it
 * @param at - Maps a screen cell to the place it shows (see Locate)
 * @param degPerCell - Degrees of ground one screen cell spans (picks the
 *                     lights resolution)
 * @param sun - The sun's position (SunAt)
 * @param strength - 0 = layer invisible, 1 = full effect; the TUI ramps it
 *                   so switching the layer fades instead of snapping
 * @returns *Field - Tones for every cell, plus the lights that will twinkle
 */
func (d *DayNight) Lay(grid [][]rune, at Locate, degPerCell float64, sun Sun, strength float64) *Field {
	f := &Field{Tones: make([][]uint8, len(grid))}
	// The sine of the twilight depth; altitudes this small are linear in it.
	twilight := math.Sin(twilightDeg * deg)

	// Lights still in the running for the twinkle budget, and the ticket a
	// light must beat to join them. Tickets come from each light's hash, so
	// the same lights win for as long as the view holds still.
	running := make([]light, 0, 2*twinkleBudget)
	cut := float32(1)

	for y, row := range grid {
		f.Tones[y] = make([]uint8, len(row))
		for x, glyph := range row {
			lat, lon, edge, ok := at(x, y)
			if !ok {
				continue
			}

			// dark: 0 in daylight, rising smoothly to 1 at the end of twilight.
			dark := smooth(-sun.SinAltitude(lat, lon)/twilight) * strength
			if dark <= 0 {
				continue
			}

			if glyph != ' ' {
				f.Tones[y][x] = uint8(1 + int(dark*(navySteps-1)+0.5))
			}
			if d.lights == nil || edge || glyph == '•' { // the rim stays a rim
				continue
			}

			bright, cell := d.lights.Sample(lat, lon, degPerCell)
			if bright < lightFloor {
				continue
			}
			if d.Outage != nil {
				out := d.Outage(lat, lon)
				if out >= 0.5 {
					continue // the power is gone
				}
				bright *= 1 - out
			}

			// Lift the low end: most of the lit world is small towns.
			bright = math.Sqrt(bright)

			// A border keeps its line unless the place is properly lit:
			// faint lights must not dissolve the coastlines that give the
			// night side its shape.
			if glyph == '▪' && bright < borderYield {
				continue
			}

			// At rest a light takes the steady tone of its glyph, scaled
			// by dark. In full night that is three glyphs, three tones:
			// neighbouring lights often share one, which keeps a full
			// repaint (every pan and zoom) short.
			grid[y][x] = lightGlyph(bright)
			f.Tones[y][x] = lightTone(restLevel(bright) * dark)

			f.Lit++

			a, b, c, pick := seed(cell)
			if float32(pick) >= cut {
				continue // cannot make the budget: it stays at rest
			}
			running = append(running, light{
				x: int32(x), y: int32(y),
				bright: float32(bright), dark: float32(dark),
				a: float32(a), b: float32(b), c: float32(c), pick: float32(pick),
			})
			if len(running) == cap(running) {
				running, cut = lowest(running, twinkleBudget)
			}
		}
	}
	f.twinkling, _ = lowest(running, twinkleBudget)
	return f
}

// lowest keeps the n lights holding the lowest tickets and returns the
// ticket a newcomer now has to beat. With n or fewer lights, all stay.
func lowest(lights []light, n int) ([]light, float32) {
	if len(lights) <= n {
		return lights, 1
	}
	sort.Slice(lights, func(i, j int) bool { return lights[i].pick < lights[j].pick })
	return lights[:n], lights[n-1].pick
}

/**
 * Twinkle - The animating lights at one instant
 *
 * Calls set once for every animating light with its tone at that moment.
 * Lights that are not animating keep the tone Lay gave them.
 *
 * REFRESHED IN BANDS. A terminal that draws without a GPU does not redraw
 * single cells: it redraws every row from the topmost change to the
 * bottommost. Lights changing all over the screen on every tick therefore
 * cost it a full-screen redraw ten times a second. So the screen is split
 * into twinkleBands horizontal bands and each tick brings ONE band up to
 * date; the others keep the tones they were last given. A light's tone
 * only steps about twice a second anyway, so every light still follows
 * the same flicker — it is just read less often — and the terminal
 * redraws a third of the screen per tick. A sparkle is never lost to the
 * longer wait: a band shows the brightest flash any of its lights reaches
 * before its next turn.
 *
 * The bands take turns down the screen and back up (0 1 2 1 0 1 2 ...),
 * never jumping from the bottom to the top: the same terminals start
 * their redraw range at the row the cursor was left on, so consecutive
 * turns must be neighbours (see NextRow).
 *
 * @param seconds - Running time; drives flicker and sparkle
 * @param set - Receives each animating light's cell and its tone now
 */
func (f *Field) Twinkle(seconds float64, set func(x, y int, tone uint8)) {
	rows := int64(len(f.Tones))
	tick := int64(math.Floor(seconds / twinkleTick))

	// For each band: the most recent tick that was its turn, and how many
	// ticks it then waits for the next one.
	var last, wait [twinkleBands]int64
	for b := int64(0); b < twinkleBands; b++ {
		last[b], wait[b] = tick, 1
		for bandAt(last[b]) != b {
			last[b]--
		}
		for bandAt(last[b]+wait[b]) != b {
			wait[b]++
		}
	}

	for _, l := range f.twinkling {
		a, b, c := float64(l.a), float64(l.b), float64(l.c)

		band := int64(l.y) * twinkleBands / max(rows, 1)
		at := float64(last[band]) * twinkleTick

		// Flicker: each light breathes on its own period, 3 to 9 seconds.
		flicker := 0.5 + 0.5*math.Sin(tau*(at/(3+6*a)+b))
		// Sparkle: a sine raised to a high power is zero almost always
		// and peaks briefly, once per period of 2.5 to 8 seconds. Take the
		// brightest it gets before the band's next turn.
		sparkle := 0.0
		for i := int64(0); i < wait[band]; i++ {
			t := at + float64(i)*twinkleTick
			wave := math.Max(0, math.Sin(tau*(t/(2.5+5.5*c)+a)))
			sparkle = math.Max(sparkle, math.Pow(wave, 28))
		}

		glow := float64(l.bright) * (0.70 + 0.30*flicker)
		glow += (1 - glow) * sparkle
		glow *= float64(l.dark) // lights come up through twilight

		set(int(l.x), int(l.y), lightTone(glow))
	}
}

// bandAt is the band whose turn it is on a tick: down the screen and back
// up, so that consecutive turns are always neighbours.
func bandAt(tick int64) int64 {
	const period = 2 * (twinkleBands - 1)
	if period == 0 {
		return 0
	}
	i := (tick%period + period) % period
	if i >= twinkleBands {
		i = period - i
	}
	return i
}

/**
 * NextRow - The row where the next tick's changes will begin
 *
 * The edge of the next band nearest to the band being refreshed now. A
 * screen that leaves its cursor there lets a row-range terminal redraw the
 * next band alone.
 *
 * @param seconds - Running time, as given to Twinkle
 * @returns int - Screen row, or -1 when there is nothing to prepare for
 */
func (f *Field) NextRow(seconds float64) int {
	rows := int64(len(f.Tones))
	if len(f.twinkling) == 0 || rows == 0 {
		return -1
	}
	tick := int64(math.Floor(seconds / twinkleTick))
	cur, next := bandAt(tick), bandAt(tick+1)
	top := func(b int64) int64 { return (b*rows + twinkleBands - 1) / twinkleBands }
	switch {
	case next > cur:
		return int(top(next))
	case next < cur:
		return int(top(next+1) - 1)
	}
	return -1
}

// Twinkling reports how many lights are animating.
func (f *Field) Twinkling() int { return len(f.twinkling) }

// lightTone maps a glow level in [0, 1] onto the light ramp's tones.
func lightTone(glow float64) uint8 {
	return uint8(lightBase + int(clamp01(glow)*(lightSteps-1)+0.5))
}

// restLevel is the steady glow of a light that is not animating: the
// middle of what its glyph's brightness band would flicker around.
func restLevel(bright float64) float64 {
	switch lightGlyph(bright) {
	case '*':
		return 0.73
	case ':':
		return 0.50
	default:
		return 0.28
	}
}

// lightGlyph picks the mark for a light by how bright the place is. It
// depends only on the place, never on time, so glyphs hold still while
// their colour moves.
func lightGlyph(bright float64) rune {
	switch {
	case bright >= 0.72:
		return '*'
	case bright >= 0.45:
		return ':'
	default:
		return '.'
	}
}

// seed gives four independent values in [0, 1) for one light.
func seed(cell uint32) (a, b, c, d float64) {
	h := cell * 0x9E3779B1
	h ^= h >> 15
	h *= 0x2C1B3C6D
	h ^= h >> 12
	h2 := h*0x297A2D39 ^ (h >> 15)
	h3 := h2*0xC2B2AE3D ^ (h2 >> 13)
	h4 := h3*0x165667B1 ^ (h3 >> 16)
	unit := func(v uint32) float64 { return float64(v&0xFFFFFF) / 16777216 }
	return unit(h), unit(h2), unit(h3), unit(h4)
}

// ---------------------------------------------------------------------------
// Colour helpers
// ---------------------------------------------------------------------------

// rgb is a colour, eight bits a channel.
type rgb struct{ r, g, b uint8 }

// stop is one fixed colour of lightRamp and the level it sits at.
type stop struct {
	at     float64
	colour rgb
}

// hex writes the colour as "#RRGGBB".
func (c rgb) hex() string { return fmt.Sprintf("#%02X%02X%02X", c.r, c.g, c.b) }

// parseHex reads "#RRGGBB". Channels it cannot read are left at zero,
// so a string that is not a colour comes back black.
func parseHex(s string) rgb {
	var c rgb
	fmt.Sscanf(s, "#%02x%02x%02x", &c.r, &c.g, &c.b)
	return c
}

// mix blends two colours: t = 0 gives a, t = 1 gives b.
func mix(a, b rgb, t float64) rgb {
	l := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5) }
	return rgb{l(a.r, b.r), l(a.g, b.g), l(a.b, b.b)}
}

// ramp maps a light level in [0, 1] onto lightRamp.
func ramp(level float64) rgb {
	level = clamp01(level)
	for i := 1; i < len(lightRamp); i++ {
		if level <= lightRamp[i].at {
			t := (level - lightRamp[i-1].at) / (lightRamp[i].at - lightRamp[i-1].at)
			return mix(lightRamp[i-1].colour, lightRamp[i].colour, t)
		}
	}
	return lightRamp[len(lightRamp)-1].colour
}

// smooth is smoothstep on [0, 1]: flat at both ends, no visible edge.
func smooth(t float64) float64 {
	t = clamp01(t)
	return t * t * (3 - 2*t)
}

// clamp01 limits v to [0, 1].
func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// coord formats a position for the layer's status ("22.1°S 47.3°W").
func coord(lat, lon float64) string {
	ns, ew := "N", "E"
	if lat < 0 {
		ns, lat = "S", -lat
	}
	if lon < 0 {
		ew, lon = "W", -lon
	}
	return fmt.Sprintf("%.1f°%s %.1f°%s", lat, ns, lon, ew)
}
