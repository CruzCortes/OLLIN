// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Splash Readouts
//
// The four small tables in the corners of the title screen:
//
//   VIEW    the place facing the viewer, how far the view is tipped,
//           how fast the globe turns and the zoom
//   SUN     the time, the time by the sun at the place facing the
//           viewer and whether it is day there, where the sun is
//           overhead and which way that lies
//   SCAN    how far out the scan's ring is, which pass it is on, and
//           how many locks are held
//   LOCKS   the countries being followed (locks.go)
//
// A table is left out when its corner is not clear of the globe and
// its dial. None is shown when the screen is too small for the tables
// to stand apart.
// Labels are the theme's blue-gray; what they give is white.

package splash

import (
	"fmt"
	"math"
	"strings"

	"github.com/CruzCortes/OLLIN/internal/ui/screen"
)

const (
	tableWidth  = 30 // columns
	tableLabel  = 8  // of which the label takes this many,
	tableShort  = 4  // or this many where the labels are numbers
	tableMargin = 3  // columns from the side of the screen
	sweepCells  = 12 // how long the scan's bar is
)

// table is one of the readouts: a title over rows of label and value.
type table struct {
	x, y  int
	title string
	label int // columns the labels take
	rows  [][2]string
}

// holds reports whether a cell is inside the table or right beside it.
func (t table) holds(cx, cy int) bool {
	return cx >= t.x-2 && cx < t.x+tableWidth+2 && cy >= t.y-1 && cy <= t.y+len(t.rows)+1
}

// draw writes the table.
func (t table) draw(f *screen.Frame, opacity float64) {
	label, value, rule := ink(f, inkLabel, opacity), ink(f, white, opacity), ink(f, inkDim, opacity)
	put := func(x, y int, text string, st screen.Style) {
		for i, r := range []rune(text) {
			if x+i < t.x+tableWidth {
				f.Set(x+i, y, r, st)
			}
		}
	}
	put(t.x, t.y, t.title, value)
	n := len([]rune(t.title)) + 1
	put(t.x+n, t.y, strings.Repeat("─", tableWidth-n), rule)
	for i, r := range t.rows {
		put(t.x, t.y+1+i, r[0], label)
		put(t.x+t.label, t.y+1+i, r[1], value)
	}
}

// tables are the readouts that fit on this screen, where they go.
func (e hud) tables() []table {
	fx := e.facts
	bottom := e.height - e.reserve
	left, right := tableMargin, e.width-tableMargin-tableWidth
	if right < left+tableWidth+4 {
		return nil
	}

	hours := math.Mod(12+(fx.Lon-fx.SunLon)/15+48, 24)
	light := "NIGHT"
	if fx.Daylight {
		light = "DAY"
	}
	bears := "FAR SIDE"
	if fx.SunInView {
		bears = fmt.Sprintf("%03.0f°", math.Mod(fx.SunBearing*180/math.Pi+360, 360))
	}
	done := e.scan.share()
	sweep := "HOLD"
	if done < 1 {
		fill := int(done * sweepCells)
		sweep = strings.Repeat("━", fill) + strings.Repeat("─", sweepCells-fill) + fmt.Sprintf(" %2.0f%%", done*100)
	}
	held := make([][2]string, lockMost)
	for i := range held {
		held[i] = [2]string{"--", ""}
		if i < len(e.locks) {
			k := e.locks[i]
			held[i] = [2]string{fmt.Sprintf("%02d", k.id), strings.ToUpper(k.blob.Name)}
		}
	}

	all := []table{
		{x: left, y: 1, title: "VIEW", rows: [][2]string{
			{"LAT", degrees(fx.Lat, "N", "S")},
			{"LON", degrees(fx.Lon, "E", "W")},
			{"OVER", strings.ToUpper(fx.Over)},
			{"TILT", fmt.Sprintf("%.1f°", fx.Tilt)},
			{"SPIN", fmt.Sprintf("%.1f°/s", fx.Spin)},
			{"ZOOM", fmt.Sprintf("%.2fx", fx.Zoom)},
		}},
		{x: right, y: 1, title: "SUN", rows: [][2]string{
			{"UTC", fx.Now.UTC().Format("15:04:05")},
			{"SOLAR", fmt.Sprintf("%02d:%02d %s", int(hours), int(hours*60)%60, light)},
			{"ZENITH", place(fx.SunLat, fx.SunLon)},
			{"BEARS", bears},
		}},
		{x: left, title: "SCAN", rows: [][2]string{
			{"SWEEP", sweep},
			{"PASS", fmt.Sprintf("%03d", e.scan.pass+1)},
			{"LOCKS", fmt.Sprintf("%d/%d", len(e.locks), lockMost)},
		}},
		{x: right, title: "LOCKS", label: tableShort, rows: held},
	}
	for i := range all {
		if all[i].label == 0 {
			all[i].label = tableLabel
		}
	}
	for i := 2; i < len(all); i++ {
		all[i].y = bottom - 1 - len(all[i].rows) - 1
	}
	if all[2].y < all[0].y+len(all[0].rows)+3 || all[3].y < all[1].y+len(all[1].rows)+3 {
		return nil
	}

	// Each must be clear of the globe and its dial.
	gx, gy := float64(fx.GlobeX), float64(fx.GlobeY)
	var out []table
	for _, t := range all {
		nx := min(max(gx, float64(t.x-2)), float64(t.x+tableWidth+2))
		ny := min(max(gy, float64(t.y-1)), float64(t.y+len(t.rows)+1))
		if math.Hypot(nx-gx, (ny-gy)*rowAspect) > fx.GlobeR+dialReach+1 {
			out = append(out, t)
		}
	}
	return out
}

// degrees writes an angle with the letter for its side: 17.2°N.
func degrees(v float64, pos, neg string) string {
	if v < 0 {
		return fmt.Sprintf("%.1f°%s", -v, neg)
	}
	return fmt.Sprintf("%.1f°%s", v, pos)
}

// place writes a latitude and longitude: 10.0°S 52.0°W.
func place(lat, lon float64) string {
	return degrees(lat, "N", "S") + " " + degrees(lon, "E", "W")
}
