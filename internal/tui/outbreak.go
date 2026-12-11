// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// TUI: The Outbreak
//
// The app's side of /destruction=virus: it joins the outbreak
// (internal/world/outbreak), which knows only people and time, to the
// things it needs from the rest of OLLIN.
//
//   PEOPLE  The census: counted into the outbreak's grid the first time
//           an outbreak is started, not before.
//   TIME    The flight clock (aviation.Traffic): the outbreak and the
//           flights it rides on must agree what time it is. While an
//           outbreak runs that clock goes at the outbreak's speed, far
//           faster than a flight is watched at.
//   TRAVEL  The movement ledger: every landing asks the outbreak how
//           many aboard carried it, and sets them down where the flight
//           came down.
//
// It runs whether or not anything of it is on screen: a heartbeat keeps
// it going while it is running, with /world=virus and /world=flights
// both off.

package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/CruzCortes/OLLIN/internal/globe"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
	"github.com/CruzCortes/OLLIN/internal/world/aviation"
	"github.com/CruzCortes/OLLIN/internal/world/outbreak"
)

// outbreakBeat is how often a running outbreak is moved on.
const outbreakBeat = 200 * time.Millisecond

/**
 * carriersOf - Joins the outbreak to the movement ledger
 *
 * The ledger asks the function made here about every flight that lands.
 * The carriers boarded where the flight came from and step off where it
 * came down, which is how the outbreak crosses the sea.
 *
 * @param plague - The outbreak
 * @param airports - Where a flight's two ends are
 * @returns func - For a landing flight, how many aboard carried the
 *                 disease; 0 while no outbreak runs or an end is unknown
 */
func carriersOf(plague *outbreak.State, airports *aviation.Set) func(f aviation.Flight) int {
	return func(f aviation.Flight) int {
		if !plague.Running() {
			return 0
		}
		from, ok := airports.Find(f.From)
		if !ok {
			return 0
		}
		to, ok := airports.Find(f.To)
		if !ok {
			return 0
		}
		n := plague.Board(from.Lat, from.Lon, f.Aboard)
		plague.Land(to.Lat, to.Lon, n)
		return n
	}
}

/**
 * applyOutbreak - Does what an OutbreakEffect asks
 *
 * A change of speed for the outbreak running, or a start. What cannot be
 * done (no airports, no outbreak to speed up) is added to the command's
 * reply.
 *
 * @param ef - What /destruction=virus asked for
 */
func (m *Model) applyOutbreak(ef effects.OutbreakEffect) {
	if m.skies == nil {
		m.aside = "   (no outbreak: it needs the airports, which did not load)"
		return
	}
	now := time.Now()
	switch ef.Op {
	case effects.OutbreakSpeed:
		if !m.plague.Running() {
			m.aside = "   (no outbreak is running: /destruction=virus,<where> starts one)"
			return
		}
		m.paceOutbreak(now, ef.Speed)
		m.aside += "   time now runs " + m.skies.Pace().Says
	case effects.OutbreakStart:
		m.startOutbreak(now, ef)
	}
}

/**
 * startOutbreak - Starts an outbreak, or adds a place to the one running
 *
 * A new outbreak takes the flight clock and runs it at its own speed. A
 * named country or state is seeded where most of its people live; a
 * position, or here, at that point. What came of it is added to the
 * command's reply.
 *
 * @param now - Wall-clock time
 * @param ef - Where, the disease and the speed
 */
func (m *Model) startOutbreak(now time.Time, ef effects.OutbreakEffect) {
	if !m.plague.HasGrid() {
		m.plague.SetGrid(outbreak.NewGrid(m.census.Each))
	}
	was := m.plague.Running()
	if !was {
		// Whatever landed before now is none of the outbreak's
		// business, and its clock starts at the outbreak's speed.
		m.skies.Ledger(now)
		speed := ef.Speed
		if speed == "" {
			speed = outbreak.SpeedFast.Name
		}
		m.paceOutbreak(now, speed)
	} else if ef.Speed != "" {
		m.paceOutbreak(now, ef.Speed)
	}

	disease := outbreak.Default()
	if ef.R0 > 0 {
		disease.R0 = ef.R0
	}
	if ef.LethalSet {
		disease.Lethal = ef.Lethal
	}
	at := m.skies.Time(now)

	var seed outbreak.Seed
	var err error
	lat, lon := ef.Lat, ef.Lon
	if ef.Here {
		lat, lon = globe.CenterCoord(m.globe)
	}
	if f, ok := m.locator.Find(ef.Place); ok && len(ef.Place) > 0 {
		seed, err = m.plague.StartIn(f.BBox[1], f.BBox[3], f.BBox[0], f.BBox[2],
			func(lat, lon float64) bool { return f.Contains(lon, lat) }, disease, at)
		if err != nil {
			seed, err = m.plague.Start(lat, lon, disease, at) // too small for a cell's middle to fall in
		}
	} else {
		seed, err = m.plague.Start(lat, lon, disease, at)
	}
	if err != nil {
		m.aside = "   (no outbreak: " + err.Error() + ")" // and nothing said of a speed that was put back
		if !was {
			m.restOutbreak(now)
		}
		return
	}

	m.aside += fmt.Sprintf("   %s   time runs %s   first cases among %s people at %.1f, %.1f",
		m.plague.Disease().Says(), m.skies.Pace().Says, grouped(seed.People), seed.Lat, seed.Lon)
	if seed.Added {
		m.aside += "   (added to the outbreak running"
		if ef.Strain {
			m.aside += "; -r0 and -lethal are left as they were"
		}
		m.aside += ")"
	}
	if !m.layers.IsOn(outbreak.ID) {
		m.setLayer(outbreak.ID, true, "")
	}
}

// paceOutbreak runs the shared clock at one of the outbreak's speeds.
func (m *Model) paceOutbreak(now time.Time, name string) {
	speed, ok := outbreak.SpeedNamed(name)
	if !ok {
		return
	}
	if !m.skies.CanPace() {
		m.aside += "   (the " + m.skies.SourceName() + " flight source runs in real time: the outbreak does too)"
		return
	}
	if !m.paceKept.held {
		m.paceKept.before, m.paceKept.held = m.skies.Pace(), true
	}
	m.skies.SetPace(now, aviation.Pace{Name: speed.Name, Rate: speed.Rate, Says: speed.Says})
}

// paceKeeper remembers how fast the clock ran before an outbreak took
// it over. Shared by every copy of the model.
type paceKeeper struct {
	before aviation.Pace
	held   bool
}

// restOutbreak gives the clock back to the flights, at the speed they
// had, once no outbreak is running: at an outbreak's speed a flight is
// a blur.
func (m *Model) restOutbreak(now time.Time) {
	if m.skies == nil || !m.paceKept.held {
		return
	}
	// Only if it is still the outbreak's: somebody may have set the
	// flights' own speed since (/flight -speed), and that stands.
	if m.skies.CanPace() && m.skies.Pace().Rate > aviation.PaceSF90.Rate {
		m.skies.SetPace(now, m.paceKept.before)
	}
	m.paceKept.held = false
}

// endOutbreak forgets the outbreak (/destruction=reset).
func (m *Model) endOutbreak(now time.Time) {
	if m.plague.Begun() {
		m.plague.Reset()
	}
	m.restOutbreak(now)
}

/**
 * stepOutbreak - Moves a running outbreak on to now
 *
 * The landings first (their carriers are counted as the outbreak stood),
 * then the outbreak itself. Called on every heartbeat; what reads the
 * outbreak in between sees it as the last heartbeat left it.
 *
 * @param now - Wall-clock time
 * @returns ended - The outbreak ran its course on this call
 */
func (m *Model) stepOutbreak(now time.Time) (ended bool) {
	if m.skies == nil || !m.plague.Running() {
		return false
	}
	m.skies.Ledger(now)
	m.plague.Advance(m.skies.Time(now))
	if m.plague.Running() {
		return false
	}
	m.restOutbreak(now)
	return true
}

// outbreakOver is the status line when an outbreak has run its course.
func (m Model) outbreakOver() string {
	r := m.plague.Report()
	return fmt.Sprintf("The outbreak has run its course in %d days: %s had it, %s died",
		r.Day, grouped(r.World.Ever()), grouped(r.World.Dead))
}

// readoutRow is one line of the readout: a label and its figure.
type readoutRow struct {
	label string
	n     int64
}

// outbreakRows is the outbreak in the readout.
func (m Model) outbreakRows() (rows []readoutRow) {
	if !m.plague.Begun() {
		return nil
	}
	r := m.plague.Report()
	add := func(label string, n int64) {
		rows = append(rows, readoutRow{label, n})
	}
	add("OUTBREAK DAY", int64(r.Day))
	add("HAVE IT NOW", r.World.Carrying)
	add("HAVE HAD IT", r.World.Ever())
	add("DEAD OF IT", r.World.Dead)
	return rows
}

// How much of the outbreak /look spells out.
const (
	worstShown   = 6
	reachedFirst = 8
	reachedLast  = 4
)

/**
 * outbreakInWords - The outbreak, for /look
 *
 * @param now - Wall-clock time
 * @returns []string - The whole of it in a line, then the disease, the
 *                     worst-hit countries, the order it reached them and
 *                     whether it is on screen; nil when there has been none
 */
func (m Model) outbreakInWords(now time.Time) []string {
	if !m.plague.Begun() {
		return nil
	}
	r := m.plague.Report()
	state := "running, time runs " + m.skies.Pace().Says
	if !r.Running {
		state = "over: it has run its course"
	}
	share := 100 * float64(r.World.Ever()) / float64(max(r.People, 1))
	lines := []string{
		fmt.Sprintf("day %d (%s)   %s have it now, %s have had it (%.1f%% of the world), %s dead   in %s countries",
			r.Day, state, grouped(r.World.Carrying), grouped(r.World.Ever()), share, grouped(r.World.Dead), grouped(int64(r.Countries))),
		fmt.Sprintf("disease: %s   make-believe   %s carriers have stepped off flights", m.plague.Disease().Says(), grouped(r.ByAir)),
	}
	if behind := m.plague.Behind(m.skies.Time(now)); behind > 24*time.Hour {
		lines = append(lines, fmt.Sprintf("catching up: %d days behind its clock", int(behind/(24*time.Hour))))
	}

	var worst []string
	for _, l := range m.plague.Worst(worstShown) {
		worst = append(worst, fmt.Sprintf("%s %s (%s dead)", m.landName(l.Country), grouped(l.Ever()), grouped(l.Dead)))
	}
	if len(worst) > 0 {
		lines = append(lines, "most cases: "+strings.Join(worst, ", "))
	}

	events := m.plague.Events()
	said := func(e outbreak.Event) string {
		how := ""
		if e.ByAir {
			how = " by air"
		}
		return fmt.Sprintf("%s day %d%s", m.landName(e.Country), e.Day, how)
	}
	var reached []string
	for i, e := range events {
		if i >= reachedFirst && i < len(events)-reachedLast {
			if i == reachedFirst {
				reached = append(reached, fmt.Sprintf("... %d more ...", len(events)-reachedFirst-reachedLast))
			}
			continue
		}
		reached = append(reached, said(e))
	}
	lines = append(lines, "reached: "+strings.Join(reached, ", "))

	if !m.layers.IsOn(outbreak.ID) {
		lines = append(lines, "not shown: /world=virus shows it (it runs either way)")
	} else {
		lines = append(lines, fmt.Sprintf("on screen: %s cells marked   · few  : 1 in 500  * 1 in 50  # 1 in 10 have it, dim where it has passed",
			grouped(int64(m.painter.OutbreakShown()))))
	}
	return lines
}

// landName is a country's name by the census's number for it.
func (m Model) landName(i int) string {
	if i >= 0 && i < len(m.lands) {
		return m.lands[i]
	}
	return "somewhere"
}
