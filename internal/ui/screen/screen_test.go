// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Screen: tests
//
// The screen over a reference terminal that can be made slow: taking the
// terminal and giving it back, dropping frames it has no time for, and
// repainting.

package screen

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CruzCortes/OLLIN/internal/ui/screen/screentest"
)

// gate is a terminal that can be made slow. With tokens set, each frame
// written to it announces itself on busy and then waits for a token.
type gate struct {
	mu     sync.Mutex
	term   *screentest.Terminal
	writes int
	tokens chan struct{}
	busy   chan struct{}
}

// Write passes output to the terminal and counts the frames in writes. When
// the gate is slow, each frame is held until a token lets it through.
func (g *gate) Write(p []byte) (int, error) {
	if g.tokens != nil && bytes.Contains(p, []byte(syncBegin)) {
		g.busy <- struct{}{}
		<-g.tokens
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if bytes.Contains(p, []byte(syncBegin)) {
		g.writes++
	}
	return g.term.Write(p)
}

// label is a frame with one line of text at its top left.
func label(styles *Styles, w, h int, text string) *Frame {
	f := NewFrame(styles, w, h)
	f.DrawANSI(0, 0, text)
	return f
}

// eventually waits up to two seconds for something to become true, and
// fails the test if it does not.
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// TestScreenLifecycle: Open writes nothing; the first frame takes the
// terminal over and appears; Close puts every mode back, may be called
// twice, and a frame presented after it is dropped. A screen that never
// showed a frame writes nothing at all.
func TestScreenLifecycle(t *testing.T) {
	g := &gate{term: screentest.New(20, 3)}
	styles := NewStyles()

	s := Open(g)
	g.mu.Lock()
	if g.term.Modes[1049] {
		t.Error("the terminal was taken over before any frame was presented")
	}
	g.mu.Unlock()

	s.Present(label(styles, 20, 3, "hello"))
	eventually(t, "the frame to appear", func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		return strings.HasPrefix(g.term.Text()[0], "hello")
	})
	g.mu.Lock()
	if !g.term.Modes[1049] || g.term.Modes[25] || !g.term.Modes[2004] {
		t.Errorf("with a frame up: alt screen %v, cursor shown %v, bracketed paste %v",
			g.term.Modes[1049], g.term.Modes[25], g.term.Modes[2004])
	}
	g.mu.Unlock()

	s.Close()
	s.Close() // harmless
	s.Present(label(styles, 20, 3, "late"))
	if g.term.Modes[1049] || !g.term.Modes[25] || g.term.Modes[2004] || g.term.Modes[2026] {
		t.Errorf("after Close: alt screen %v, cursor shown %v, bracketed paste %v, sync open %v",
			g.term.Modes[1049], g.term.Modes[25], g.term.Modes[2004], g.term.Modes[2026])
	}
	if strings.Contains(g.term.Text()[0], "late") {
		t.Error("a frame was written after Close")
	}

	// A screen that never showed a frame leaves the terminal untouched.
	var quiet bytes.Buffer
	Open(&quiet).Close()
	if quiet.Len() != 0 {
		t.Errorf("a screen with no frames wrote %q", quiet.String())
	}
}

// TestLatestFrameWins is the responsiveness guarantee. While the terminal
// is busy with one frame, ten more are presented. Present must not block,
// and when the terminal frees up it must show the NEWEST frame having
// skipped the ones in between — not work through a backlog.
func TestLatestFrameWins(t *testing.T) {
	g := &gate{term: screentest.New(20, 3), tokens: make(chan struct{}), busy: make(chan struct{}, 16)}
	styles := NewStyles()
	s := Open(g)
	defer func() {
		close(g.tokens) // let anything still waiting through
		s.Close()
	}()

	s.Present(label(styles, 20, 3, "frame 0"))
	<-g.busy // the terminal is now busy with frame 0

	presented := make(chan struct{})
	go func() {
		for i := 1; i <= 10; i++ {
			s.Present(label(styles, 20, 3, "frame "+string(rune('0'+i%10))+"!"))
		}
		close(presented)
	}()
	select {
	case <-presented:
	case <-time.After(2 * time.Second):
		t.Fatal("Present blocked while the terminal was busy")
	}

	g.tokens <- struct{}{} // the terminal finishes frame 0...
	<-g.busy               // ...is handed the next frame...
	g.tokens <- struct{}{} // ...and finishes that one too
	eventually(t, "the newest frame", func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		return strings.HasPrefix(g.term.Text()[0], "frame 0!")
	})

	g.mu.Lock()
	writes := g.writes
	g.mu.Unlock()
	if writes != 2 {
		t.Errorf("terminal received %d frames for 11 presented, want 2 (first and newest)", writes)
	}
}

// TestInvalidateRepaints: a frame equal to the one before is not sent
// again, but after Invalidate it is sent in full.
func TestInvalidateRepaints(t *testing.T) {
	g := &gate{term: screentest.New(20, 3)}
	styles := NewStyles()
	s := Open(g)
	defer s.Close()

	s.Present(label(styles, 20, 3, "steady"))
	eventually(t, "the first frame", func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		return g.writes == 1
	})

	// The terminal loses its contents behind our back (a resize, a clear).
	g.mu.Lock()
	g.term.Write([]byte(clearScreen))
	g.mu.Unlock()

	s.Present(label(styles, 20, 3, "steady")) // identical: nothing is sent
	time.Sleep(20 * time.Millisecond)
	g.mu.Lock()
	if strings.HasPrefix(g.term.Text()[0], "steady") {
		t.Error("an identical frame was re-sent without Invalidate")
	}
	g.mu.Unlock()

	s.Invalidate()
	s.Present(label(styles, 20, 3, "steady"))
	eventually(t, "the repaint", func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		return strings.HasPrefix(g.term.Text()[0], "steady")
	})
}
