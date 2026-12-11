// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Strike
//
// A missile and the explosion where it lands. Make-believe, like the rest
// of this package.
//
// A strike plays in two acts, both worked out from the time asked about:
//
//   THE FLIGHT     From launch to detonation the missile follows the
//                  shortest way round the Earth, lofted above the surface
//                  so it reads as an arc, dragging a trail that cools
//                  behind it. A puff marks the launch site and a reticle
//                  blinks on the target.
//
//   THE EXPLOSION  A flash that lights the whole screen for an instant;
//                  a fireball that swells white-hot, flickers, and cools
//                  through amber and ember to ash; two shockwaves running
//                  out past it; and the screen knocked sideways. The scar
//                  (ruin.go) spreads underneath and is what remains.
//
// The fireball and shockwaves have a least size in screen cells, so a
// strike seen from across the planet is still something to watch.

package ruin

import (
	"math"
	"strings"
	"time"

	"github.com/CruzCortes/OLLIN/internal/geo"
)

// yields lists the sizes of strike, smallest first: each one's name, how
// far its ruin reaches in km, and the other names it answers to.
var yields = []struct {
	name  string
	km    float64
	alias []string
}{
	{"small", 30, []string{"tiny", "little"}},
	{"medium", 80, []string{"normal", "mid"}},
	{"big", 200, []string{"large", "bigboy"}},
	{"huge", 500, []string{"tsar", "massive"}},
}

// DefaultYield is the size of a strike when none is asked for.
const DefaultYield = "medium"

/**
 * Yield - Looks up a size of strike
 * @param name - "small", "medium", "big", "huge" or an alias, any case
 * @returns proper - The size's proper name
 * @returns km - How far its ruin reaches
 * @returns ok - False for a size that does not exist
 */
func Yield(name string) (proper string, km float64, ok bool) {
	for _, y := range yields {
		if strings.EqualFold(name, y.name) {
			return y.name, y.km, true
		}
		for _, a := range y.alias {
			if strings.EqualFold(name, a) {
				return y.name, y.km, true
			}
		}
	}
	return "", 0, false
}

// YieldNames lists the sizes, smallest first.
func YieldNames() []string {
	names := make([]string, len(yields))
	for i, y := range yields {
		names[i] = y.name
	}
	return names
}

// Strike is a missile in flight and then its explosion.
type Strike struct {
	FromLat, FromLon float64
	Lat, Lon         float64       // target
	Launch           time.Time     // when the missile leaves
	Flight           time.Duration // how long it flies; 0 = it is already there
	Fireball         float64       // angular radius of the fireball, radians
	Shock            float64       // how far the shockwaves run, radians
	Knock            float64       // the hardest the screen is shaken, cells

	spot            // the target
	from [3]float64 // the launch site
	site spot       // the same, for its puff
	arc  float64    // angle flown, radians
	loft float64    // how high the path rises, in Earth radii
}

// How the explosion is timed, in seconds after detonation.
const (
	glareWhite = 0.10 // the whole screen white
	glareHot   = 0.26 // then amber, until this
	swell      = 0.85 // the fireball reaches full size
	cooling    = 3.4  // and has cooled to nothing by this
	shockRun   = 2.6  // the first shockwave is spent
	shockGap   = 0.45 // the second sets off this long after the first
	jolt       = 1.1  // how long the screen is knocked about
	blastOver  = 3.6  // nothing left to draw

	// Least radius on screen, in columns, whatever the zoom.
	leastFireball = 9.0
	leastShock    = 30.0
)

/**
 * FlightTime - How long a missile takes over a distance
 * @param fromLat, fromLon, lat, lon - Degrees
 * @returns time.Duration - 2.4 s next door, about 6 s to the far side of
 *                          the planet; 0 for no distance at all
 */
func FlightTime(fromLat, fromLon, lat, lon float64) time.Duration {
	arc := angle(geo.UnitVector(fromLat, fromLon), geo.UnitVector(lat, lon))
	if arc < 1e-6 {
		return 0
	}
	return time.Duration((2.4 + 3.6*arc/math.Pi) * float64(time.Second))
}

/**
 * AddStrike - Launches a missile
 *
 * @param fromLat, fromLon - Launch site, degrees
 * @param lat, lon - Target, degrees
 * @param km - How far the ruin reaches (see Yield)
 * @param launch - When it leaves; may be in the future
 * @param flight - How long it flies (FlightTime); 0 detonates at launch
 * @returns Strike - The strike that was started
 */
func (s *State) AddStrike(fromLat, fromLon, lat, lon, km float64, launch time.Time, flight time.Duration) Strike {
	k := Strike{
		FromLat: fromLat, FromLon: fromLon, Lat: lat, Lon: lon,
		Launch: launch, Flight: flight,
		Fireball: km / earthKm,
		Shock:    2.4 * km / earthKm,
		Knock:    math.Min(2+km/120, 5),
		spot:     spotAt(lat, lon),
		site:     spotAt(fromLat, fromLon),
	}
	k.from = k.site.centre
	k.arc = angle(k.from, k.centre)
	k.loft = math.Min(0.05+0.14*k.arc, 0.3)
	s.strikes = append(s.strikes, k)
	s.splash(lat, lon, km, k.Detonation())

	s.scars = append(s.scars, Scar{
		Lat: lat, Lon: lon,
		Radius:   km / earthKm,
		Severity: 1,
		Born:     k.Detonation(),
		Spread:   time.Duration(swell * 1.6 * float64(time.Second)),
		Lethal:   0.7,
		Fire:     true,
		centre:   k.centre,
	})
	s.version++
	return k
}

// Degrees is how far the missile flies, as an angle round the Earth.
func (k Strike) Degrees() float64 { return k.arc * 180 / math.Pi }

// Detonation is the moment the missile lands.
func (k Strike) Detonation() time.Time { return k.Launch.Add(k.Flight) }

// end is when the explosion has nothing left to draw.
func (k Strike) end() time.Time {
	return k.Detonation().Add(time.Duration(blastOver * float64(time.Second)))
}

/**
 * Glare - Whether an explosion is lighting up the whole screen
 * @param now - The instant asked about
 * @returns tone - The tone everything on screen takes
 * @returns ok - False when nothing is flashing
 */
func (s *State) Glare(now time.Time) (tone uint8, ok bool) {
	for i := range s.strikes {
		switch t := now.Sub(s.strikes[i].Detonation()).Seconds(); {
		case t < 0:
		case t < glareWhite:
			return ToneFlash, true
		case t < glareHot:
			tone, ok = ToneHot, true
		}
	}
	return tone, ok
}

// shake is how far the explosion knocks the screen, in cells: hardest at
// detonation and gone after jolt seconds.
func (k *Strike) shake(now time.Time) (x, y float64) {
	t := now.Sub(k.Detonation()).Seconds()
	if t < 0 || t >= jolt {
		return 0, 0
	}
	amp := k.Knock * (1 - t/jolt) * (1 - t/jolt)
	return amp * math.Sin(t*53+k.Lon), amp * 0.5 * math.Sin(t*67+k.Lat)
}

// at is where the missile is a share p of the way along its path, lofted
// above the surface (so not a unit vector: longer than one by its height).
func (k *Strike) at(p float64) [3]float64 {
	var v [3]float64
	if k.arc < 1e-6 {
		return k.centre
	}
	a, b := math.Sin((1-p)*k.arc)/math.Sin(k.arc), math.Sin(p*k.arc)/math.Sin(k.arc)
	lift := 1 + k.loft*math.Sin(math.Pi*p)
	for j := range v {
		v[j] = (k.from[j]*a + k.centre[j]*b) * lift
	}
	return v
}

/**
 * draw - Draws the strike at one instant
 *
 * Nothing before launch or once it is over. In flight: the puff at the
 * launch site for its first 0.7 s, the reticle blinking on the target,
 * and the missile with the last 30% of its path trailing behind it. From
 * detonation on: the explosion.
 *
 * @param now - The instant to draw
 * @param cell - Radians of ground per screen column
 * @param project - Place (unit vector, or longer for the lofted missile)
 *                  -> screen cell; ok false when it is not on screen
 * @param set - Receives each cell to draw, with its glyph and tone
 */
func (k *Strike) draw(now time.Time, cell float64, project func(v [3]float64) (x, y int, ok bool), set func(x, y int, r rune, tone uint8)) {
	if now.Before(k.Launch) || !now.Before(k.end()) {
		return
	}
	if t := now.Sub(k.Detonation()).Seconds(); t >= 0 {
		k.explode(t, cell, project, set)
		return
	}
	since := now.Sub(k.Launch).Seconds()
	p := since / k.Flight.Seconds()

	// A puff where it left.
	if since < 0.7 {
		k.site.ring(math.Max(4*cell, 0.004)*math.Sqrt(since/0.7), cell, '·', ToneHot, project, set)
	}

	// The reticle on the target.
	if x, y, ok := project(k.centre); ok && int(since*6)%2 == 0 {
		set(x-1, y, '-', ToneHot)
		set(x+1, y, '-', ToneHot)
		set(x, y, '+', ToneFlash)
	}

	// The trail, oldest first so the head is drawn over it.
	const tail = 0.3
	n := 40
	if cell > 0 {
		n = int(k.arc * tail / cell * 2)
	}
	n = min(max(n, 40), maxRingPoints)
	for i := 0; i <= n; i++ {
		age := 1 - float64(i)/float64(n) // 1 = oldest
		q := p - tail*age
		if q < 0 {
			continue
		}
		x, y, ok := project(k.at(q))
		if !ok {
			continue
		}
		switch {
		case i == n:
			set(x, y, '*', ToneFlash)
		case age < 0.12:
			set(x, y, '•', ToneFlash)
		case age < 0.4:
			set(x, y, '•', ToneHot)
		case age < 0.75:
			set(x, y, '·', ToneEmber)
		default:
			set(x, y, '·', ToneAsh)
		}
	}
}

/**
 * explode - Draws the explosion
 *
 * Two shockwave rings, then the fireball over them. The fireball is left
 * out when the target is off screen or cell is not positive.
 *
 * @param t - Seconds since detonation
 * @param cell - Radians of ground per screen column
 * @param project - Place (unit vector) -> screen cell; ok false when the
 *                  place is not on screen
 * @param set - Receives each cell to draw, with its glyph and tone
 */
func (k *Strike) explode(t, cell float64, project func(v [3]float64) (x, y int, ok bool), set func(x, y int, r rune, tone uint8)) {
	// Shockwaves first: the fireball is drawn over them.
	shock := k.Shock
	if cell > 0 {
		shock = math.Max(shock, leastShock*cell)
	}
	for wave := 0; wave < 2; wave++ {
		at := (t - float64(wave)*shockGap) / shockRun
		if at <= 0 || at >= 1 {
			continue
		}
		glyph, tone := '•', ToneFlash
		switch {
		case at > 0.7:
			glyph, tone = '·', ToneEmber
		case at > 0.3 || wave > 0:
			tone = ToneHot
		}
		k.ring(shock*math.Sqrt(at), cell, glyph, tone, project, set)
	}

	cx, cy, ok := project(k.centre)
	if !ok || cell <= 0 || t >= cooling {
		return
	}

	// The fireball: a disc on screen, hottest in the middle. It swells
	// fast, then cools from the edge inward and breaks up as it goes.
	full := math.Max(k.Fireball/cell, leastFireball)
	grown := math.Min(t/swell, 1)
	radius := full * (1 - (1-grown)*(1-grown)*(1-grown))
	cooled := math.Max(t-swell*0.6, 0) / (cooling - swell*0.6)
	flicker := uint32(t * 14)

	reach := int(radius) + 1
	for dy := -reach / 2; dy <= reach/2; dy++ {
		for dx := -reach; dx <= reach; dx++ {
			// Rows are twice as tall as columns are wide.
			d := math.Hypot(float64(dx), float64(dy)*2) / radius
			if d > 1 {
				continue
			}
			noise := Chance(uint32(dx+4096)*8191+uint32(dy+4096)*131+flicker*524287) - 0.5
			heat := (1-d*d)*(1.15-cooled*1.3) + noise*(0.18+0.3*cooled)
			switch {
			case heat > 0.78:
				set(cx+dx, cy+dy, '█', ToneFlash)
			case heat > 0.52:
				set(cx+dx, cy+dy, '▓', ToneHot)
			case heat > 0.3:
				set(cx+dx, cy+dy, '▒', ToneEmber)
			case heat > 0.12:
				set(cx+dx, cy+dy, '░', ToneAsh)
			}
		}
	}
}

// angle is the angle between two unit vectors, radians.
func angle(a, b [3]float64) float64 {
	dot := a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
	return math.Acos(math.Min(math.Max(dot, -1), 1))
}
