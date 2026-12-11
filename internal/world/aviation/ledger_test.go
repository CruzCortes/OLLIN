// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Movement Ledger: tests
//
// What the ledger records of a landing, what the simulated source says
// has landed, and how Traffic keeps the ledger: its own flights, the
// source's, flights taken over, long gaps and a source that goes quiet.

package aviation

import (
	"fmt"
	"testing"
	"time"
)

// landedFlight is a flight of 300 seats as it is when it has landed.
func landedFlight(id, from, to string, aboard int) Flight {
	return Flight{ID: id, From: from, To: to, Aboard: aboard, Seats: 300, Status: Landed}
}

// TestLedgerRecords: totals, each airport's in and out, the busiest
// airports, routes each way, flows between countries (and none inside
// one), where an airport's arrivals came from, and the latest landings
// newest first; a negative count gives no rows and Reset empties it all.
func TestLedgerRecords(t *testing.T) {
	l := NewLedger(FromAirports(sample()), t0)
	l.Record(landedFlight("A1", "JFK", "LHR", 250), t0.Add(time.Hour))
	l.Record(landedFlight("A2", "JFK", "LHR", 200), t0.Add(2*time.Hour))
	l.Record(landedFlight("A3", "LHR", "JFK", 100), t0.Add(3*time.Hour))
	l.Record(landedFlight("A4", "ALB", "JFK", 50), t0.Add(4*time.Hour)) // inside one country

	if got := l.Totals(); got.Flights != 4 || got.People != 600 || got.Carriers != 0 || got.Diverted != 0 || !got.Since.Equal(t0) {
		t.Errorf("totals %+v", got)
	}
	if jfk := l.Airport("JFK"); jfk.Out != 450 || jfk.In != 150 || jfk.Flights != 2 {
		t.Errorf("JFK %+v", jfk)
	}
	if none := l.Airport("FRG"); none != (Tally{}) {
		t.Errorf("an airport nothing flew to has %+v", none)
	}
	if b := l.Busiest(2); len(b) != 2 || b[0].Code != "JFK" || b[1].Code != "LHR" {
		t.Errorf("busiest %+v", b)
	}
	routes := l.Routes(10)
	if len(routes) != 3 || routes[0].From != "JFK" || routes[0].To != "LHR" || routes[0].People != 450 || routes[0].Flights != 2 {
		t.Errorf("routes %+v", routes)
	}
	flows := l.Countries(10)
	if len(flows) != 2 || flows[0].From != "US" || flows[0].To != "GB" || flows[0].People != 450 {
		t.Errorf("between countries %+v", flows)
	}
	if into := l.Into("JFK", 10); len(into) != 2 || into[0].From != "LHR" || into[1].From != "ALB" {
		t.Errorf("into JFK %+v", into)
	}
	if recent := l.Recent(2); len(recent) != 2 || recent[0].ID != "A4" || recent[1].ID != "A3" {
		t.Errorf("recent %+v", recent)
	}
	if got := l.Busiest(-1); len(got) != 0 {
		t.Error("a negative count gave rows")
	}

	l.Reset(t0.Add(time.Hour))
	if got := l.Totals(); got.Flights != 0 || !got.Since.Equal(t0.Add(time.Hour)) || len(l.Recent(5)) != 0 {
		t.Errorf("after reset %+v", got)
	}
}

// TestLedgerDivertedAndCarriers: a diverted flight counts where it
// landed; carriers are whatever the hook says, never more than aboard;
// only the latest landings are kept one by one.
func TestLedgerDivertedAndCarriers(t *testing.T) {
	l := NewLedger(FromAirports(sample()), t0)
	f := landedFlight("A1", "JFK", "ALB", 250)
	f.Planned = "LHR"
	in := l.Record(f, t0)
	if in.Status != Diverted || in.To != "ALB" || in.Planned != "LHR" {
		t.Errorf("the landing %+v", in)
	}
	if l.Airport("ALB").DivertedHere != 1 || l.Airport("LHR").In != 0 || l.Totals().Diverted != 1 {
		t.Errorf("ALB %+v, LHR %+v", l.Airport("ALB"), l.Airport("LHR"))
	}

	l.Carriers = func(f Flight) int { return 1000 } // more than are aboard
	if in := l.Record(landedFlight("A2", "JFK", "LHR", 200), t0); in.Carriers != 200 {
		t.Errorf("%d carriers of 200 aboard", in.Carriers)
	}
	l.Carriers = func(f Flight) int { return 3 }
	l.Record(landedFlight("A3", "JFK", "LHR", 200), t0)
	if got := l.Totals().Carriers; got != 203 {
		t.Errorf("%d carriers in all, want 203", got)
	}
	if lhr := l.Airport("LHR"); lhr.CarriersIn != 203 {
		t.Errorf("LHR carriers in %d", lhr.CarriersIn)
	}

	for i := 0; i < 3*recentKept; i++ {
		l.Record(landedFlight(fmt.Sprintf("B%d", i), "JFK", "LHR", 1), t0)
	}
	recent := l.Recent(1000)
	if len(recent) != recentKept || recent[0].ID != fmt.Sprintf("B%d", 3*recentKept-1) {
		t.Errorf("%d kept, newest %s", len(recent), recent[0].ID)
	}
}

// TestSimulatedLanded: every landing the source reports for a stretch
// falls inside it, and every flight in the air at its start and not at
// its end is among them. Two halves of the stretch hold as many as the
// whole, and a stretch that runs backwards holds none.
func TestSimulatedLanded(t *testing.T) {
	src := NewSimulated(BuildNetwork(embedded(t), nil, simulatedAirborne))
	arr := src.(Arrivals)
	from, to := t0, t0.Add(3*time.Hour)

	landed := map[string]Flight{}
	for _, f := range arr.Landed(from, to) {
		if f.Status != Landed || f.Arrives.After(to) || !f.Arrives.After(from) || f.Aboard <= 0 {
			t.Fatalf("a bad landing: %+v", f)
		}
		landed[f.ID+f.Departed.String()] = f
	}
	after := map[string]bool{}
	for _, f := range src.Airborne(to) {
		after[f.ID+f.Departed.String()] = true
	}
	gone := 0
	for _, f := range src.Airborne(from) {
		key := f.ID + f.Departed.String()
		if after[key] {
			continue
		}
		gone++
		if _, ok := landed[key]; !ok {
			t.Fatalf("%s was flying, is not, and is not among the landed", f.ID)
		}
	}
	if gone < 300 || len(landed) < gone {
		t.Errorf("%d flights came down in three hours, %d reported landed", gone, len(landed))
	}

	// Two halves make the whole: nothing twice, nothing missed.
	mid := t0.Add(77 * time.Minute)
	if a, b := len(arr.Landed(from, mid)), len(arr.Landed(mid, to)); a+b != len(landed) {
		t.Errorf("%d + %d landed in two halves, %d in the whole", a, b, len(landed))
	}
	if got := arr.Landed(to, from); got != nil {
		t.Error("landings in a stretch that runs backwards")
	}
}

// TestTrafficKeepsTheLedger: a launched flight is written down once when
// it lands; the source's landings are written up as time passes, none
// twice; a source flight that was taken over counts as one diverted
// landing where it was sent, with as many landings in all as when
// nothing is touched; and ResetLedger empties the record.
func TestTrafficKeepsTheLedger(t *testing.T) {
	s := embedded(t)
	tr := NewTraffic(s, nil, t0)
	tr.Launch(t0, "JFK", "LHR")
	if l, _ := tr.Ledger(t0.Add(10 * time.Second)); l.Totals().Flights != 0 {
		t.Error("a flight still in the air is in the ledger")
	}
	for i := 0; i < 3; i++ { // looked at again and again: still once
		tr.Flights(t0.Add(time.Minute))
	}
	l, uncounted := tr.Ledger(t0.Add(time.Minute))
	if got := l.Totals(); got.Flights != 1 || got.People <= 0 || uncounted != 0 {
		t.Errorf("after it landed: %+v, uncounted %v", got, uncounted)
	}
	if l.Airport("LHR").Flights != 1 || l.Airport("JFK").Out != l.Totals().People {
		t.Errorf("LHR %+v JFK %+v", l.Airport("LHR"), l.Airport("JFK"))
	}

	// Over the simulated world: an hour of flight time (6 real seconds at
	// the default pace) lands a hundred flights or more.
	src := NewSimulated(BuildNetwork(s, nil, simulatedAirborne))
	world := NewTraffic(s, src, t0)
	l, _ = world.Ledger(t0.Add(6 * time.Second))
	want := len(src.(Arrivals).Landed(t0, t0.Add(time.Hour)))
	if got := l.Totals().Flights; got != int64(want) || want < 100 {
		t.Errorf("%d landings in the ledger after an hour, the source says %d", got, want)
	}
	// Asked again at the same moment: nothing is counted twice.
	if l, _ = world.Ledger(t0.Add(6 * time.Second)); l.Totals().Flights != int64(want) {
		t.Errorf("asking twice made it %d", l.Totals().Flights)
	}

	// Take a flight over and send it elsewhere: it is in the ledger as
	// the one diverted landing, at the airport it was sent to.
	var pick Flight
	for _, f := range world.Flights(t0.Add(6 * time.Second)) {
		if f.Arrives.Sub(world.Time(t0.Add(6*time.Second))) > 2*time.Hour && f.To != "KEF" {
			pick = f
			break
		}
	}
	if _, err := world.Divert(t0.Add(6*time.Second), pick.ID, "KEF"); err != nil {
		t.Fatal(err)
	}
	l, _ = world.Ledger(t0.Add(5 * time.Minute)) // two days on: both would have landed
	seenAt := map[string]int{}
	for _, r := range l.Into("KEF", 1000) {
		if r.From == pick.From {
			seenAt["KEF"] += int(r.Flights)
		}
	}
	if seenAt["KEF"] < 1 || l.Totals().Diverted != 1 {
		t.Errorf("the diverted flight: %d into KEF from %s, %d diverted in all", seenAt["KEF"], pick.From, l.Totals().Diverted)
	}
	plain := NewTraffic(s, src, t0)
	base, _ := plain.Ledger(t0.Add(5 * time.Minute))
	if got, want := l.Totals().Flights, base.Totals().Flights; got != want {
		t.Errorf("%d landings with one flight diverted, %d without: it should be the same number", got, want)
	}

	world.ResetLedger(t0.Add(5 * time.Minute))
	if l, _ = world.Ledger(t0.Add(5 * time.Minute)); l.Totals().Flights != 0 {
		t.Errorf("%d landings after a reset", l.Totals().Flights)
	}
}

// TestLedgerWithoutArrivals: over a source that cannot say what landed,
// a flight is written down when the source stops listing it.
func TestLedgerWithoutArrivals(t *testing.T) {
	s := embedded(t)
	src := &fading{flights: []Flight{
		{ID: "AA1", From: "JFK", To: "LHR", Aboard: 200},
		{ID: "BB2", From: "LHR", To: "JFK", Aboard: 100},
	}}
	tr := NewTraffic(s, src, t0)
	tr.Flights(t0.Add(time.Second)) // both seen flying
	src.flights = src.flights[1:]   // AA1 is gone
	l, _ := tr.Ledger(t0.Add(2 * time.Second))
	if got := l.Totals(); got.Flights != 1 || got.People != 200 || l.Airport("LHR").In != 200 {
		t.Errorf("after AA1 went: %+v", got)
	}
}

// fading is a source whose list can be changed between calls, and which
// cannot say what has landed.
type fading struct{ flights []Flight }

func (f *fading) Name() string                { return "fading" }
func (f *fading) Airborne(time.Time) []Flight { return f.flights }

// TestLedgerCatchUpIsBounded: left alone for a very long time, the
// ledger is written up for the latest stretch only and says how much it
// left out.
func TestLedgerCatchUpIsBounded(t *testing.T) {
	s := embedded(t)
	tr := NewTraffic(s, NewSimulated(BuildNetwork(s, nil, simulatedAirborne)), t0)
	tr.SetPace(t0, PaceSF90)
	// 40 days of flight time: 960 real seconds at an hour a second.
	l, uncounted := tr.Ledger(t0.Add(960 * time.Second))
	if uncounted != 10*24*time.Hour {
		t.Errorf("%v left uncounted, want 10 days", uncounted)
	}
	if got := l.Totals().Flights; got < 100000 {
		t.Errorf("%d landings in 30 days", got)
	}
}

// TestTakenOverIsCountedOnce: after a flight is taken over and then
// cleared (once it has landed, or at once), or the ledger is reset, the
// ledger ends with exactly as many landings as a world where nothing was
// touched, and a flight given back its course is not down as diverted.
// After a reset, and after a month unwatched, nothing is left held that
// could swallow a later flight of the same name.
func TestTakenOverIsCountedOnce(t *testing.T) {
	s := embedded(t)
	src := NewSimulated(BuildNetwork(s, nil, simulatedAirborne))
	start := t0.Add(6 * time.Second)
	takeOver := func() (*Traffic, Flight) {
		tr := NewTraffic(s, src, t0)
		for _, f := range tr.Flights(start) {
			if f.Arrives.Sub(tr.Time(start)) > 3*time.Hour {
				if _, err := tr.Emergency(start, f.ID); err != nil {
					t.Fatal(err)
				}
				return tr, f
			}
		}
		t.Fatal("no long flight to take over")
		return nil, Flight{}
	}
	landings := func(tr *Traffic, now time.Time) int64 {
		l, _ := tr.Ledger(now)
		return l.Totals().Flights
	}
	const day = 144 * time.Second // of wall time, at the default pace
	end := start.Add(3 * day)

	// Cleared an hour after: it has landed, its source copy is still up.
	tr, _ := takeOver()
	tr.Clear(start.Add(6 * time.Second))
	plain := NewTraffic(s, src, t0)
	plain.Ledger(start.Add(6 * time.Second))
	if got, want := landings(tr, start.Add(day)), landings(plain, start.Add(day)); got != want {
		t.Errorf("cleared after landing: %d landings, %d untouched", got, want)
	}

	// Cleared at once: it goes back to its course and lands as planned.
	tr, _ = takeOver()
	tr.Clear(start)
	plain = NewTraffic(s, src, t0)
	if got, want := landings(tr, start.Add(day)), landings(plain, start.Add(day)); got != want {
		t.Errorf("cleared before landing: %d landings, %d untouched", got, want)
	}
	if tr.Ledger(start.Add(day)); tr.ledger.Totals().Diverted != 0 {
		t.Error("a flight given back its course is in the ledger as diverted")
	}

	// The ledger reset after the day it was due, nobody having looked.
	tr, _ = takeOver()
	plain = NewTraffic(s, src, t0)
	tr.ResetLedger(start.Add(day))
	plain.ResetLedger(start.Add(day))
	if got, want := landings(tr, end), landings(plain, end); got != want || len(tr.taken) != 0 {
		t.Errorf("reset: %d landings, %d untouched; %d still held as taken", got, want, len(tr.taken))
	}

	// Left unwatched past the catch-up limit.
	tr, _ = takeOver()
	plain = NewTraffic(s, src, t0)
	for _, w := range []*Traffic{tr, plain} {
		w.Ledger(start.Add(31 * day))
	}
	if len(tr.taken) != 0 {
		t.Errorf("%d still held as taken after a month unwatched", len(tr.taken))
	}
}

// TestLedgerSurvivesAHiccup: a source that cannot say what landed and
// returns nothing once has not landed every flight. Also, a flight with
// no destination is not recorded.
func TestLedgerSurvivesAHiccup(t *testing.T) {
	s := embedded(t)
	list := []Flight{{ID: "AA1", From: "JFK", To: "LHR", Aboard: 200}, {ID: "BB2", From: "LHR", To: "JFK", Aboard: 100}}
	src := &fading{flights: list}
	tr := NewTraffic(s, src, t0)
	tr.Flights(t0.Add(time.Second))
	src.flights = nil
	tr.Flights(t0.Add(2 * time.Second))
	src.flights = list
	if l, _ := tr.Ledger(t0.Add(3 * time.Second)); l.Totals().Flights != 0 {
		t.Errorf("%d landings after a hiccup", l.Totals().Flights)
	}
	if l := NewLedger(s, t0); l.Record(Flight{ID: "X", From: "JFK", Aboard: 5}, t0).ID != "" || l.Totals().Flights != 0 {
		t.Error("a landing nowhere was counted")
	}
}
