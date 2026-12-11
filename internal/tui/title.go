// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// TUI: The Title Screen
//
// What the app does for the title screen beyond turning the globe:
//
//   titleFacts   reads the globe as it is drawn and says what the title
//                screen's instruments show (internal/ui/splash): the
//                place facing the viewer, the tilt and spin, where the
//                sun is, and which countries are in view and where on
//                the screen each lies
//   leaving      ENTER leaves the title screen over a fixed number of
//                short steps. The globe slows to rest over them and
//                the logo plays its leaving, both from the one count,
//                so they end together

package tui

import (
	"math"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/CruzCortes/OLLIN/internal/geo"
	"github.com/CruzCortes/OLLIN/internal/globe"
	"github.com/CruzCortes/OLLIN/internal/ui/splash"
	"github.com/CruzCortes/OLLIN/internal/world/sky"
)

const (
	// leaveBeat is the time between two steps of leaving the title
	// screen: shorter than the title screen's own frames, since a
	// heartbeat and running rings need to be smooth.
	leaveBeat = 50 * time.Millisecond

	// titleReserve is how many rows at the bottom of the title screen
	// are kept for the hint.
	titleReserve = 3

	// blobFacing is how squarely a country must face the viewer to be
	// offered to the instruments: the cosine of the angle between its
	// middle and the middle of the view.
	blobFacing = 0.35
)

// leaveSteps is how many steps leaving the title screen takes.
var leaveSteps = int(splash.LeaveTime / leaveBeat)

// leaveTick schedules the next step of leaving.
func leaveTick() tea.Cmd {
	return tea.Tick(leaveBeat, func(t time.Time) tea.Msg { return frameMsg(t) })
}

// stepLeaving takes one step of leaving the title screen: the globe
// turns a little less than the step before. It reports whether that
// was the last.
func (m *Model) stepLeaving() (done bool) {
	m.leaveStep++
	left := 1 - m.stopProgress()
	m.velocity = autoVelocity * left * left
	m.globe.RotationY += m.zoomScaled(m.velocity) * float64(leaveBeat) / float64(frameInterval)
	return m.leaveStep >= leaveSteps
}

// stopProgress is how far the app is through leaving the title screen
// after ENTER: 0 when it has just begun, 1 on the step the globe comes
// to rest.
func (m Model) stopProgress() float64 {
	return min(max(float64(m.leaveStep)/float64(leaveSteps), 0), 1)
}

/**
 * titleFacts - What the title screen's instruments show this frame
 *
 * The place at the centre of the view, the tilt and the spin (degrees a
 * second), where the sun is and its bearing on screen, and the countries
 * facing the viewer. A country is offered by the box round its outline
 * with the most points, and only when the whole of that outline is on
 * the near side of the globe.
 *
 * @param now - Wall-clock time, for where the sun is
 * @returns splash.Facts - The readings
 */
func (m Model) titleFacts(now time.Time) splash.Facts {
	lat, lon := globe.CenterCoord(m.globe)
	sun := sky.SunAt(now)
	fx := splash.Facts{
		Now:  now,
		Lat:  lat,
		Lon:  lon,
		Over: m.locator.Locate(lat, lon, m.zoom),
		Tilt: m.globe.RotationX * 180 / math.Pi,
		Spin: m.zoomScaled(m.velocity) * 180 / math.Pi * float64(time.Second) / float64(frameInterval),
		Zoom: m.zoom,

		SunLat:   sun.Lat,
		SunLon:   sun.Lon,
		Daylight: sun.SinAltitude(lat, lon) > 0,

		GlobeX: m.globe.CenterX,
		GlobeY: m.globe.CenterY,
		GlobeR: m.globe.Radius,
	}

	p := globe.NewProjector(m.globe)
	sx, sy, front := p.Point(geo.UnitVector(sun.Lat, sun.Lon))
	fx.SunInView = front
	fx.SunBearing = math.Atan2(float64(sx-fx.GlobeX), -float64(sy-fx.GlobeY)*2)

	// The countries facing the viewer, each by its longest outline.
	view := geo.UnitVector(lat, lon)
	for i := range m.world {
		c := &m.world[i]
		mid := geo.UnitVector(c.Centroid[1], c.Centroid[0])
		if mid[0]*view[0]+mid[1]*view[1]+mid[2]*view[2] < blobFacing {
			continue
		}
		var ring [][3]float64
		for _, r := range c.Unit {
			if len(r) > len(ring) {
				ring = r
			}
		}
		b := splash.Blob{Name: c.Name, Lat: c.Centroid[1], Lon: c.Centroid[0]}
		seen := 0
		for _, v := range ring {
			x, y, ok := p.Point(v)
			if !ok {
				continue
			}
			if seen == 0 {
				b.X0, b.Y0, b.X1, b.Y1 = x, y, x, y
			}
			b.X0, b.Y0, b.X1, b.Y1 = min(b.X0, x), min(b.Y0, y), max(b.X1, x), max(b.Y1, y)
			seen++
		}
		if seen == len(ring) && seen > 0 {
			fx.Found = append(fx.Found, b)
		}
	}
	return fx
}
