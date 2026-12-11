// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Ruin
//
// What /destruction has done to the world. Make-believe, for the fun of
// watching it: nothing here is a model of a real disaster.
//
// Five kinds of thing are kept:
//
//   SCARS   What a disaster leaves behind: a round patch of the Earth
//           where the lights are out and the map is scorched. A scar
//           spreads outward from its centre for a few seconds and then
//           stays until Reset.
//
//   QUAKES  An earthquake while it is happening: the shaking, the fault
//           breaking and the waves crossing the map (see quake.go). Over
//           in seconds; its epicentre and its break stay marked.
//
//   STRIKES A missile on its way and the explosion where it lands (see
//           strike.go). Also over in seconds.
//
//   WAVES   A tsunami raised by an earthquake, or by a bomb that lands in
//           the sea (see wave.go). It crosses in tens of seconds and the
//           coasts it flooded stay flooded until Reset.
//
//   MARKS   The epicentre of every earthquake and the fault it broke (see
//           quake.go), kept until Reset.
//
// The State only knows WHERE and WHEN. Drawing asks it questions: how far
// out are the lights (Outage, used while the picture at rest is built)
// and what burnt (Burn), how far has the screen been knocked (Shake),
// what is the ground doing at each place (Tremor), what is the sea doing
// (Wash), is the whole screen lit up by a flash (Glare), and what goes
// over the map this instant (Draw). Colours are tones, numbered from
// zero; the caller places them in its palette (Palette gives their
// colours).
//
// Everything is a function of the time it is asked about, so a State can
// be replayed and tested without a clock.
//
// Not safe for concurrent use: the TUI is the only writer (through the
// effects of the /destruction tool) and the only reader.

package ruin

import (
	"math"
	"time"

	"github.com/CruzCortes/OLLIN/internal/geo"
	"github.com/CruzCortes/OLLIN/internal/world/faults"
	"github.com/CruzCortes/OLLIN/internal/world/ocean"
)

// Tones, numbered from the caller's base (see Palette).
const (
	ToneAsh   uint8 = iota // scorched lines and dead settlements
	ToneEmber              // what is still smouldering
	ToneHot                // a ring as it fades
	ToneFlash              // the front of a ring, the missile's head, the flash
	tones
)

/**
 * Palette - The colours behind the tones
 * @returns []string - Hex colours indexed by tone
 */
func Palette() []string {
	return []string{
		ToneAsh:    "#5A4636",
		ToneEmber:  "#A8571C",
		ToneHot:    "#F5C24B",
		ToneFlash:  "#FFF8E8",
		ToneCrest:  "#D6F6FF",
		ToneWave:   "#7FE0FF", // the theme's blue
		ToneSwell:  "#3F8FB8",
		ToneWake:   "#28536E",
		ToneBreak:  "#FF5A4F",
		ToneBroken: "#A8352E",
	}
}

// earthKm is the Earth's mean radius, for turning km into radians.
const earthKm = 6371.0

// Scar is a patch of the Earth left ruined.
type Scar struct {
	Lat, Lon float64
	Radius   float64       // angular radius once fully spread, radians
	Severity float64       // 0..1 at the centre once fully spread
	Born     time.Time     // when it starts to spread
	Spread   time.Duration // how long spreading takes
	Lethal   float64       // share of the people who die where the ruin is total
	Fire     bool          // burnt (a bomb), not only broken: embers are left

	centre [3]float64
}

// Quake is an earthquake while it is happening.
type Quake struct {
	Lat, Lon  float64
	Magnitude float64
	Start     time.Time
	Duration  time.Duration // how long the ground shakes
	Felt      float64       // how far the waves run, radians
	Knock     float64       // the hardest the screen is shaken, cells

	Wave   *Wave  // the tsunami it raised; nil for none
	NoWave string // why it raised none (NoWaveTooSmall, ...)

	spot
}

// spot is a place with the two directions needed to draw circles round it.
type spot struct {
	centre, east, north [3]float64
}

// spotAt makes the spot at a place given in degrees.
func spotAt(lat, lon float64) spot {
	s := spot{centre: geo.UnitVector(lat, lon)}
	s.east, s.north = tangents(s.centre)
	return s
}

// State is everything /destruction has done and is doing.
type State struct {
	scars   []Scar
	quakes  []Quake
	strikes []Strike
	waves   []*Wave
	marks   []Epicentre // every earthquake since the last reset
	sea     *ocean.Sea  // nil = earthquakes raise no waves
	faults  *faults.Set // nil = earthquakes break along nothing
	version uint64
}

// New creates an untouched world.
func New() *State { return &State{} }

// Magnitude limits. Below the least nothing would be seen; the most is a
// little past the largest earthquake ever recorded.
const (
	MinMagnitude     = 1.0
	MaxMagnitude     = 10.0
	DefaultMagnitude = 7.0
)

/**
 * FeltKm - How far an earthquake's waves run
 * @param magnitude - Moment magnitude
 * @returns float64 - Kilometres: 45 at M5, 355 at M7, 2800 at M9
 */
func FeltKm(magnitude float64) float64 { return math.Pow(10, 0.45*magnitude-0.6) }

// ruinKm is how far the lights go out: 8 km at M5, 80 at M7, 800 at M9.
func ruinKm(magnitude float64) float64 { return math.Pow(10, 0.5*magnitude-1.6) }

/**
 * AddQuake - Starts an earthquake
 *
 * The shaking and waves begin at start; the scar spreads with them and is
 * left behind when they are over.
 *
 * @param lat, lon - Epicentre, degrees
 * @param magnitude - Clamped to [MinMagnitude, MaxMagnitude]
 * @param start - When it begins; may be in the future (after a flight)
 * @returns Quake - The earthquake that was started
 */
func (s *State) AddQuake(lat, lon, magnitude float64, start time.Time) Quake {
	magnitude = math.Min(math.Max(magnitude, MinMagnitude), MaxMagnitude)

	q := Quake{
		Lat: lat, Lon: lon, Magnitude: magnitude, Start: start,
		Duration: time.Duration((1.6 + 0.55*math.Max(magnitude-4, 0)) * float64(time.Second)),
		Felt:     FeltKm(magnitude) / earthKm,
		Knock:    math.Min(math.Max((magnitude-4.5)*0.9, 0), 4),
	}
	q.spot = spotAt(lat, lon)
	// The wave leaves as the ground starts to move.
	if q.Wave, q.NoWave = s.raise(lat, lon, magnitude, start); q.Wave != nil {
		s.waves = append(s.waves, q.Wave)
	}
	s.quakes = append(s.quakes, q)
	s.mark(q)

	s.scars = append(s.scars, Scar{
		Lat: lat, Lon: lon,
		Radius:   ruinKm(magnitude) / earthKm,
		Severity: math.Min(math.Max((magnitude-4.5)/3, 0.15), 1),
		Born:     start,
		Spread:   q.Duration * 6 / 10,
		// Where the ruin is total: three in a thousand at M5, three in a
		// hundred at M7, three in ten at M9. Severity scales it down.
		Lethal: math.Min(0.003*math.Pow(10, 0.5*(magnitude-5)), 0.5),
		centre: q.centre,
	})
	s.version++
	return q
}

// Reset puts the world back: no scars, nothing happening.
func (s *State) Reset() {
	s.scars, s.quakes, s.strikes, s.waves, s.marks = nil, nil, nil, nil, nil
	s.version++
}

// Scars reports how many scars the world carries.
func (s *State) Scars() int { return len(s.scars) }

// Touched reports whether /destruction has left anything at all: a scar,
// or a wave that has been or is still crossing the sea.
func (s *State) Touched() bool { return len(s.scars) > 0 || len(s.waves) > 0 }

// Marked reports whether there is anything to draw over the map even
// while nothing is moving: an epicentre, a broken fault.
func (s *State) Marked() bool { return len(s.marks) > 0 }

// Forget drops the earthquakes and strikes that are over by an instant
// (their marks and scars stay). Whoever adds them calls it with the
// present: something added to start later must not take for finished
// what is still playing now.
func (s *State) Forget(now time.Time) {
	quakes := s.quakes[:0]
	for _, q := range s.quakes {
		if now.Before(q.end()) {
			quakes = append(quakes, q)
		}
	}
	s.quakes = quakes

	strikes := s.strikes[:0]
	for _, k := range s.strikes {
		if now.Before(k.end()) {
			strikes = append(strikes, k)
		}
	}
	s.strikes = strikes
}

// aftermath is how long the last waves take to pass once the shaking stops.
const aftermath = 900 * time.Millisecond

// end is when the earthquake's last waves have passed.
func (q Quake) end() time.Time { return q.Start.Add(q.Duration + aftermath) }

// Acting reports whether an earthquake or a strike is still playing or
// yet to start. Unlike Busy it does not count a wave crossing the sea:
// that takes most of a minute and is scenery, not something to wait for.
func (s *State) Acting(now time.Time) bool {
	for _, q := range s.quakes {
		if now.Before(q.end()) {
			return true
		}
	}
	for _, k := range s.strikes {
		if now.Before(k.end()) {
			return true
		}
	}
	return false
}

/**
 * Busy - Reports whether anything is moving, or about to
 * @param now - The instant asked about
 * @returns bool - True while frames must keep coming
 */
func (s *State) Busy(now time.Time) bool {
	if s.Acting(now) {
		return true
	}
	for _, w := range s.waves {
		if !w.Over(now) {
			return true
		}
	}
	return s.spreading(now)
}

// spreading reports whether any scar is part-way through spreading.
func (s *State) spreading(now time.Time) bool {
	for _, sc := range s.scars {
		if now.After(sc.Born) && now.Before(sc.Born.Add(sc.Spread)) {
			return true
		}
	}
	return false
}

// stampStep is how often a spreading scar is redrawn; waveStep how often
// the coasts are brought up to date while a wave is crossing (hours pass
// in seconds, but a coast a quarter of a second late is not noticed).
const (
	stampStep = 40 * time.Millisecond
	waveStep  = 250 * time.Millisecond
)

/**
 * Stamp - A number that changes whenever the scars would be drawn differently
 *
 * The picture at rest depends on the scars; this is what it remembers them
 * by. It changes when a scar is added or the world is reset, keeps
 * changing every stampStep for as long as a scar is spreading and every
 * waveStep while a wave is crossing the sea, and differs while a scar or
 * a wave has yet to start.
 *
 * @param now - The instant asked about
 * @returns uint64 - The stamp; equal stamps mean the same picture
 */
func (s *State) Stamp(now time.Time) uint64 {
	stamp := s.version << 24
	switch {
	case s.spreading(now):
		stamp |= uint64(now.UnixNano()/int64(stampStep))&0x3FFFFF | 1<<23
	case s.Washing(now):
		stamp |= uint64(now.UnixNano()/int64(waveStep))&0x3FFFFF | 1<<22
	case s.pending(now):
		stamp |= 1
	}
	return stamp
}

// pending reports whether a scar has yet to start spreading or a wave to
// leave: the picture before it starts is not the picture afterwards.
func (s *State) pending(now time.Time) bool {
	for _, sc := range s.scars {
		if !now.After(sc.Born) {
			return true
		}
	}
	for _, w := range s.waves {
		if w.Hours(now) < 0 {
			return true
		}
	}
	return false
}

/**
 * Outage - How much of the lights are out, place by place
 *
 * @param now - The instant asked about
 * @returns func - Maps a place (degrees) to 0 (untouched) .. 1 (nothing
 *                 left); nil when no scar has begun and no wave has
 *                 left, so the caller can skip the work altogether
 */
func (s *State) Outage(now time.Time) func(lat, lon float64) float64 {
	harm := s.Harm(now)
	if harm == nil {
		return nil
	}
	return func(lat, lon float64) float64 {
		out, _ := harm(lat, lon)
		return out
	}
}

// Reach is the round patch of the Earth a scar can touch once it has
// fully spread.
type Reach struct {
	Lat, Lon float64
	Degrees  float64 // angular radius
}

// Reaches lists where the scars are, for anyone who has to walk them,
// and the whole Earth as well once there is a wave: it may reach any coast.
func (s *State) Reaches() []Reach {
	out := make([]Reach, len(s.scars))
	for i, sc := range s.scars {
		out[i] = Reach{sc.Lat, sc.Lon, sc.Radius * 180 / math.Pi}
	}
	if len(s.waves) > 0 {
		out = append(out, Reach{0, 0, 180}) // a wave may reach any coast
	}
	return out
}

/**
 * Burn - How badly a place is burnt or broken, leaving out the sea's work
 *
 * Like Outage but for scars alone: a flooded coast loses its lights, it
 * is not scorched.
 *
 * @param now - The instant asked about
 * @returns func - Maps a place (degrees) to how badly it is ruined (0..1)
 *                 and whether a bomb's fire is what did the worst of it;
 *                 nil when no scar has begun
 */
func (s *State) Burn(now time.Time) func(lat, lon float64) (out float64, fire bool) {
	// Twice over: everything, and what a bomb did. Where the second is
	// the worse of the two, the place burnt.
	all := s.scarHarmOf(now, false)
	if all == nil {
		return nil
	}
	burnt := s.scarHarmOf(now, true)
	return func(lat, lon float64) (float64, bool) {
		out, _ := all(lat, lon)
		if out <= 0 || burnt == nil {
			return out, false
		}
		fire, _ := burnt(lat, lon)
		return out, fire >= out*0.999
	}
}

/**
 * Harm - What the scars have done, place by place
 *
 * @param now - The instant asked about
 * @returns func - Maps a place (degrees) to how much of its lights are
 *                 out (0..1) and what share of its people are dead
 *                 (0..1; people under two scars die once); nil when no
 *                 scar has begun and no wave has left
 */
func (s *State) Harm(now time.Time) func(lat, lon float64) (out, dead float64) {
	scars := s.scarHarm(now)

	type flood struct {
		w     *Wave
		hours float64
	}
	var floods []flood
	for _, w := range s.waves {
		if h := w.Hours(now); h >= 0 {
			floods = append(floods, flood{w, h})
		}
	}
	if len(floods) == 0 {
		return scars
	}
	return func(lat, lon float64) (float64, float64) {
		worst, alive := 0.0, 1.0
		if scars != nil {
			out, dead := scars(lat, lon)
			worst, alive = out, 1-dead
		}
		for _, f := range floods {
			out, dead := f.w.harm(f.hours, lat, lon)
			worst = math.Max(worst, out)
			alive *= 1 - dead
		}
		return worst, 1 - alive
	}
}

// scarHarm is Harm for the scars alone.
func (s *State) scarHarm(now time.Time) func(lat, lon float64) (out, dead float64) {
	return s.scarHarmOf(now, false)
}

/**
 * scarHarmOf - Harm for every scar, or only for those left by fire
 *
 * A scar's reach and strength grow as it spreads. Inside it the harm
 * falls from the centre to nothing at the edge as 1 - d^3, d being the
 * share of the radius.
 *
 * @param now - The instant asked about
 * @param fireOnly - True to count only the scars a bomb left
 * @returns func - Maps a place (degrees) to the worst ruin there (0..1)
 *                 and the share of its people dead; nil when no scar
 *                 counted has begun
 */
func (s *State) scarHarmOf(now time.Time, fireOnly bool) func(lat, lon float64) (out, dead float64) {
	type reach struct {
		centre                 [3]float64
		cos, radius, k, lethal float64
	}
	var live []reach
	for _, sc := range s.scars {
		if fireOnly && !sc.Fire {
			continue
		}
		grown := 1.0
		if sc.Spread > 0 {
			grown = math.Min(math.Max(float64(now.Sub(sc.Born))/float64(sc.Spread), 0), 1)
		}
		if grown <= 0 || sc.Radius <= 0 {
			continue
		}
		r := sc.Radius * grown
		live = append(live, reach{sc.centre, math.Cos(r), r, sc.Severity * (0.4 + 0.6*grown), sc.Lethal})
	}
	if len(live) == 0 {
		return nil
	}
	return func(lat, lon float64) (float64, float64) {
		v := geo.UnitVector(lat, lon)
		worst, alive := 0.0, 1.0
		for i := range live {
			l := &live[i]
			dot := v[0]*l.centre[0] + v[1]*l.centre[1] + v[2]*l.centre[2]
			if dot <= l.cos {
				continue
			}
			d := math.Acos(math.Min(dot, 1)) / l.radius
			o := l.k * (1 - d*d*d)
			if o > worst {
				worst = o
			}
			alive *= 1 - l.lethal*o
		}
		return worst, 1 - alive
	}
}

/**
 * Shake - How far the screen is knocked off centre
 * @param now - The instant asked about
 * @returns dx, dy - Cells to move the whole globe by (0, 0 when still)
 */
func (s *State) Shake(now time.Time) (dx, dy int) {
	var x, y float64
	for _, q := range s.quakes {
		t := now.Sub(q.Start).Seconds()
		total := q.Duration.Seconds()
		if t < 0 || t >= total || q.Knock <= 0 {
			continue
		}
		// Hardest a fifth of the way in, then dying away.
		p := t / total
		amp := q.Knock * math.Min(p*5, 1) * (1 - p)
		x += amp * math.Sin(t*47+q.Lon)
		y += amp * 0.5 * math.Sin(t*61+q.Lat)
	}
	for i := range s.strikes {
		kx, ky := s.strikes[i].shake(now)
		x, y = x+kx, y+ky
	}
	return int(math.Round(x)), int(math.Round(y))
}

/**
 * Draw - Draws what goes over the map at one instant
 *
 * What is moving (a missile, a fireball) and what an earthquake leaves
 * marked (its epicentre, the fault it broke). An earthquake's waves are
 * not drawn here: they move the map itself (Tremor).
 *
 * @param now - The instant to draw
 * @param cell - Radians of ground per screen column (sets how finely a
 *               ring is traced)
 * @param project - Place (unit vector) -> screen cell; ok false when the
 *                  place is not on screen
 * @param set - Receives each cell to draw, with its glyph and tone
 */
func (s *State) Draw(now time.Time, cell float64, project func(v [3]float64) (x, y int, ok bool), set func(x, y int, r rune, tone uint8)) {
	for i := range s.strikes {
		s.strikes[i].draw(now, cell, project, set)
	}
	s.drawMarks(now, cell, project, set)
}

// maxRingPoints bounds the work for a ring far larger than the screen.
const maxRingPoints = 8000

/**
 * ring - Traces the circle of places an angular distance from the spot
 *
 * @param r - Angular radius of the circle, radians
 * @param cell - Radians of ground per screen column; 0 traces 24 points
 * @param glyph, tone - What each point is drawn with
 * @param project - Place (unit vector) -> screen cell; ok false when the
 *                  place is not on screen
 * @param set - Receives each cell to draw
 */
func (q *spot) ring(r, cell float64, glyph rune, tone uint8, project func(v [3]float64) (x, y int, ok bool), set func(x, y int, r rune, tone uint8)) {
	sinR, cosR := math.Sincos(r)
	n := 24
	if cell > 0 {
		// Two points per column of circumference: no gaps, rows being
		// twice as tall as columns are wide.
		n = int(2 * math.Pi * sinR / cell * 2)
	}
	n = min(max(n, 24), maxRingPoints)
	for i := 0; i < n; i++ {
		sinA, cosA := math.Sincos(2 * math.Pi * float64(i) / float64(n))
		var v [3]float64
		for j := range v {
			v[j] = q.centre[j]*cosR + (q.east[j]*cosA+q.north[j]*sinA)*sinR
		}
		if x, y, ok := project(v); ok {
			set(x, y, glyph, tone)
		}
	}
}

// tangents returns two unit vectors at right angles to c and to each other.
func tangents(c [3]float64) (east, north [3]float64) {
	up := [3]float64{0, 1, 0}
	if math.Abs(c[1]) > 0.99 { // at a pole "north" means nothing; any will do
		up = [3]float64{1, 0, 0}
	}
	east = unit(cross(up, c))
	north = cross(c, east)
	return east, north
}

// cross is the vector product a x b.
func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// unit scales a vector to length one; v must not be zero.
func unit(v [3]float64) [3]float64 {
	n := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	return [3]float64{v[0] / n, v[1] / n, v[2] / n}
}

/**
 * Chance - A fixed number in [0, 1) for a place
 *
 * Decides which ruined settlements leave something to see. It depends
 * only on the place, so the rubble does not crawl as the globe turns.
 * The fireball's flicker is made with it as well.
 *
 * @param cell - Stable identity of a place (the cell that
 *               sky.DayNight.Settled returns), or any number to scramble
 * @returns float64 - The same number for the same cell every time
 */
func Chance(cell uint32) float64 {
	h := cell*2654435761 + 0x9E3779B9
	h ^= h >> 15
	h *= 2246822519
	h ^= h >> 13
	return float64(h&0xFFFFFF) / float64(1<<24)
}
