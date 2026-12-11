// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Leaving the Title Screen: tests
//
// The logo's leaving, frame by frame, from rest to nothing.

package splash

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/CruzCortes/OLLIN/internal/ui/overlay"
	"github.com/CruzCortes/OLLIN/internal/ui/screen"
	"github.com/CruzCortes/OLLIN/res"
)

// leaveAt is a frame of the leaving, a share of the way through it.
func leaveAt(l *Logo, w, h int, progress float64) *screen.Frame {
	f := screen.NewFrame(styles, w, h)
	l.Leave(w, h, time.Hour, progress, 3).Draw(f)
	return f
}

// inked counts the cells of a frame with something drawn in them.
func inked(f *screen.Frame) (n int) {
	for _, c := range f.Cells {
		if c.R != 0 && c.R != ' ' {
			n++
		}
	}
	return n
}

// TestLeaveStartsFromRest: at the very start the leaving is the title
// screen as it stood.
func TestLeaveStartsFromRest(t *testing.T) {
	l := New(res.Title)
	rest := screen.NewFrame(styles, 120, 50)
	l.Element(120, 50, time.Hour, 1, 3).Draw(rest)
	start := leaveAt(l, 120, 50, 0)
	for i, c := range rest.Cells {
		if start.Cells[i] != c {
			t.Fatalf("cell %d differs between the title screen and the start of the leaving", i)
		}
	}
}

// TestLeaveDropsAndKeepsItsSize: the wordmark and the equator go as the
// mark reaches the middle of the screen, and all the while its circles
// line up it is the size it was: it does not grow.
func TestLeaveDropsAndKeepsItsSize(t *testing.T) {
	l := New(res.Title)
	const w, h = 120, 50

	whole, restW := marked(draw(l, w, h, time.Hour, 1))
	dropped := leaveAt(l, w, h, dropUntil)
	if strings.Contains(strings.Join(dropped.Text(), "\n"), "███") {
		t.Error("the wordmark is still there once the mark has dropped")
	}
	if got := inked(dropped); got >= whole || got < whole/2 {
		t.Errorf("%d cells after the drop, want the mark's %d less its equator", got, whole)
	}
	// Its middle is the screen's, and the equator that crossed it is gone.
	if c := dropped.Cells[(h/2)*w+w/2]; c.R != 0 && c.R != ' ' {
		t.Errorf("the middle of the screen shows %q, want the equator gone", c.R)
	}
	if c := dropped.Cells[(h/2-MarkRows/2-1)*w+w/2]; c.R != 0 && c.R != ' ' {
		t.Errorf("above the dropped mark there is %q", c.R)
	}
	for _, p := range []float64{dropUntil, 0.25, 0.4, alignUntil} {
		f := leaveAt(l, w, h, p)
		if _, got := marked(f); got != restW {
			t.Errorf("the mark is %d columns wide at %.2f, want the %d it has at rest", got, p, restW)
		}
		if c := f.Cells[(h/2)*w+w/2-markCols/2]; !isBraille(c.R) {
			t.Errorf("the ring's left edge is %q at %.2f, want it on the middle row", c.R, p)
		}
	}
}

// TestCirclesLineUp: once every circle has settled, all three share the
// ring's centre and have a dash at the top, whatever the spin was when
// the leaving began; and none jumps on the way there.
func TestCirclesLineUp(t *testing.T) {
	l := New(res.Title)
	for _, at := range []time.Duration{0, 700 * time.Millisecond, 1900 * time.Millisecond, 3300 * time.Millisecond} {
		at := l.Leave(120, 50, at, 0, 3).(leave)
		at.progress = alignUntil
		s := at.shape(restUnit)
		if s.line != 0 {
			t.Errorf("the equator is still %.2f there", s.line)
		}
		for i, c := range circles {
			if math.Abs(s.centres[i]) > 1e-9 {
				t.Errorf("circle %d is centred at %.3f, want 0", i, s.centres[i])
			}
			c.cx = 0
			if d := s.dash(0, -c.r, c, s.phases[i]); d > -dashHalfWidth/2 {
				t.Errorf("circle %d has no dash at the top (distance %.3f)", i, d)
			}
		}
		prev := at
		prev.progress = 0
		was := prev.shape(restUnit)
		for p := 0.002; p <= beatUntil; p += 0.002 {
			prev.progress = p
			now := prev.shape(restUnit)
			for i, c := range circles {
				if step := math.Abs(now.phases[i] - was.phases[i]); step > 0.2*2*math.Pi/c.count() {
					t.Fatalf("circle %d jumps %.3f at %.3f", i, step, p)
				}
				if step := math.Abs(now.centres[i] - was.centres[i]); step > 0.05 {
					t.Fatalf("circle %d slides %.3f at %.3f", i, step, p)
				}
			}
			was = now
		}
	}
}

// TestHeartbeat: lined up, the mark swells a little and settles, twice,
// and each beat sends a ring a short way out. Before and after it is
// the size it is at rest.
func TestHeartbeat(t *testing.T) {
	l := New(res.Title)
	const w, h = 160, 60
	at := func(share float64) leave {
		return l.Leave(w, h, time.Hour, alignUntil+share*(beatUntil-alignUntil), 3).(leave)
	}
	for _, share := range []float64{-0.2, 0, 0.8, 1} {
		if got := at(share).swell(); got != 1 {
			t.Errorf("the mark is %.3f its size %.2f of the way through the heartbeat, want 1", got, share)
		}
	}
	_, restW := marked(draw(l, w, h, time.Hour, 1))
	for i, beat := range beats {
		d := at(beat[0])
		if got := d.swell(); got < 1.03 || got > 1.12 {
			t.Errorf("beat %d swells the mark to %.3f, want a little over 1", i, got)
		}
		echo := at(beat[0] + echoFor/2)
		if n := len(echo.field().waves(echo.progress)); n == 0 {
			t.Errorf("beat %d sends no ring out", i)
		}
		f := screen.NewFrame(styles, w, h)
		echo.Draw(f)
		if _, got := marked(f); got <= restW || got > 2*restW {
			t.Errorf("beat %d: %d columns across with its ring, want more than the mark's %d and not twice it", i, got, restW)
		}
	}
}

// TestWavesRunOut: the mark lets go a part at a time, the first wave
// only ever gets further out, and by the end it is past the corners and
// nothing is left on the screen.
func TestWavesRunOut(t *testing.T) {
	l := New(res.Title)
	const w, h = 160, 60
	d := l.Leave(w, h, time.Hour, beatUntil, 3).(leave)
	if d.left() != 0 || d.field().uncovered(d.progress) != 0 {
		t.Error("the mark has let go before the heartbeat is over")
	}
	corner := math.Hypot(w, h*2)
	last, parts := 0.0, 0
	for p := beatUntil + 0.002; p < 1; p += 0.002 {
		d.progress = p
		r := d.field().uncovered(p)
		if r < last {
			t.Fatalf("the first wave fell back at %.3f: %.1f after %.1f", p, r, last)
		}
		if d.left() < parts {
			t.Fatalf("a part of the mark came back at %.3f", p)
		}
		last, parts = r, d.left()
	}
	if parts != waveCount-1 {
		t.Errorf("%d parts of the mark let go, want %d", parts, waveCount-1)
	}
	if last < corner {
		t.Errorf("the first wave reached %.0f dots, want past the corner at %.0f", last, corner)
	}
	if n := inked(leaveAt(l, w, h, 0.85)); n == 0 {
		t.Error("no rings on the screen while the mark lets go")
	}
	for _, p := range []float64{1, 7} {
		if got := inked(leaveAt(l, w, h, p)); got != 0 {
			t.Errorf("%d cells left at %.0f, want none", got, p)
		}
	}
}

// TestUncover: what waits underneath shows only where the first wave
// has passed, and Letting turns true as the heartbeat ends.
func TestUncover(t *testing.T) {
	l := New(res.Title)
	const w, h = 160, 60
	under := []overlay.Element{
		overlay.NewText(w/2+40, h/2, "#FFFFFF", []string{"NEAR"}),
		overlay.NewText(2, 1, "#FFFFFF", []string{"FAR"}),
	}
	show := func(p float64) string {
		f := screen.NewFrame(styles, w, h)
		l.Uncover(w, h, p, 3, under).Draw(f)
		return strings.Join(f.Text(), "\n")
	}
	if s := show(beatUntil); strings.Contains(s, "NEAR") || strings.Contains(s, "FAR") {
		t.Error("something is uncovered before the mark lets go")
	}
	if Letting(beatUntil) || !Letting(beatUntil+0.01) {
		t.Error("Letting does not turn at the end of the heartbeat")
	}
	if s := show(beatUntil + 0.08); !strings.Contains(s, "NEAR") || strings.Contains(s, "FAR") {
		t.Error("a little after: want what is near the middle uncovered and the corner not")
	}
	if s := show(0.99); !strings.Contains(s, "NEAR") || !strings.Contains(s, "FAR") {
		t.Error("at the end not everything is uncovered")
	}
}

// TestLeaveOnSmallScreen: with no room for the mark the wordmark fades,
// and the rings run out from the middle of the screen.
func TestLeaveOnSmallScreen(t *testing.T) {
	l := New(res.Title)
	if !strings.Contains(strings.Join(leaveAt(l, 120, 24, 0).Text(), "\n"), "███") {
		t.Error("no wordmark at the start on a short screen")
	}
	if got := inked(leaveAt(l, 120, 24, 0.5)); got != 0 {
		t.Errorf("%d cells half way through on a short screen, want none", got)
	}
	if got := inked(leaveAt(l, 120, 24, 0.8)); got == 0 {
		t.Error("no rings on a short screen")
	}
	leaveAt(New(""), 10, 5, 0.5) // nothing to draw: must not panic
	leaveAt(l, 3, 2, 0.8)
}

// BenchmarkLeave: the heartbeat asks the mark afresh at a new size, and
// the rings cross a large screen.
func BenchmarkLeave(b *testing.B) {
	l := New(res.Title)
	f := screen.NewFrame(styles, 240, 70)
	for i := 0; i < b.N; i++ {
		l.Leave(240, 70, time.Second, 0.58+0.2*float64(i%2), 3).Draw(f)
	}
}
