// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"math/bits"
	"sync"
	"testing"
)

func TestBounce(t *testing.T) {
	champ := MustParse("1RB1RZ_1LB0RC_1LC1LA")
	if _, _, ok := solveBounce(champ); ok {
		t.Fatal("halting champion certified as a bouncer")
	}
	samples := []string{
		"1RB0LB_1LC1RB_0LZ1LA",
		"1RB1LC_1LC1RB_0LZ1LA",
		"1LC1RA_0LZ1LC_1RA1LB",
		"1LB1RA_1RA1LC_0LZ1LB",
		"1LC1RB_0LZ1RA_1RB1LC",
		"1LC0RC_0LZ1RA_1RB1LC",
		"1RC1LA_0LZ1RC_1LA1RB",
		"1RB1LA_1LA1RC_0LZ1RB",
		"1RC1LB_0LZ1LA_1LB1RC",
		"1LB0RB_1RC1LB_0LZ1RA",
	}
	for _, s := range samples {
		m := MustParse(s)
		w := Solve(m, 64)
		if w.Kind != KindBounce {
			_, _, err := discoverBounce(m)
			t.Fatalf("%s: %s (%v)", s, w.Kind, err)
		}
		if _, _, err := w.Check(); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
		if haltsWithin(m, 50000) {
			t.Fatalf("%s halted", s)
		}
		t.Logf("%s L0=%d growth=%d mod=%d reps=%d·m+%d delta=%d side=%d state=%c",
			s, w.Bounce.L0, w.Bounce.Growth, w.Bounce.Modulus, w.Bounce.RepsA, w.Bounce.RepsB, w.Bounce.Delta, w.Bounce.Side, 'A'+w.Bounce.Q)
	}
}

func TestSkeletProbe(t *testing.T) {
	champ := MustParse("1RB1RZ_1LB0RC_1LC1LA")
	if ok, _, _, _, _ := solveSkelet(champ); ok {
		t.Fatal("halting champion was certified closed")
	}
	block := MustParse("1LC0LZ_0LA0RB_1RB1LA")
	ok, N, T, P, hist := solveSkelet(block)
	t.Logf("block ok=%v N=%d T=%d P=%d hist=%v", ok, N, T, P, hist)
	if !ok || N != 2 || T != 3 || P != 1 || hist {
		t.Fatalf("block machine: got N=%d T=%d P=%d hist=%v ok=%v", N, T, P, hist, ok)
	}
}

func TestClassifyBouncers(t *testing.T) {
	var bounce, undecided int
	_, err := EachMachine(3, func(m Machine) error {
		w := Solve(m, 64)
		if w.Kind == KindUndecided || w.Kind == KindOverflow {
			undecided++
			if undecided <= 8 {
				t.Errorf("undecided %s %s", m, w.Kind)
			}
			return nil
		}
		if w.Kind != KindBounce {
			return nil
		}
		bounce++
		// The transition slice is reused by the enumerator, so check
		// before the visit returns.
		if _, _, cerr := w.Check(); cerr != nil {
			t.Errorf("%s: %v", m, cerr)
		}
		cp := Machine{N: m.N, T: append([][2]Trans(nil), m.T...)}
		if haltsWithin(cp, 100000) {
			t.Errorf("%s halted inside 100000 steps", m)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("bouncers %d undecided %d", bounce, undecided)
	if undecided != 0 || bounce != 48 {
		t.Fatalf("bouncers %d undecided %d", bounce, undecided)
	}
}

func haltsWithin(m Machine, limit int) bool {
	tape := map[int]int{}
	h, q := 0, 0
	for step := 0; step < limit; step++ {
		tr := m.T[q][tape[h]]
		if !tr.Defined || tr.Next == m.N {
			return true
		}
		tape[h] = tr.Write
		if tr.Dir == 1 {
			h++
		} else {
			h--
		}
		q = tr.Next
	}
	return false
}

func TestBlockCert(t *testing.T) {
	m := MustParse("1LC0LZ_0LA0RB_1RB1LA")
	w := Solve(m, 64)
	if w.Kind != KindClosed || w.Blocks == nil {
		t.Fatalf("got %s ngram=%v blocks=%v", w.Kind, w.Closed != nil, w.Blocks != nil)
	}
	bs := w.Blocks
	t.Logf("block=%d hist=%v windows=%d left=%d right=%d", bs.Block, bs.Hist, len(bs.State), len(bs.Left), len(bs.Right))
	eqs, unknowns, err := w.Check()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("equations=%d unknowns=%d", eqs, unknowns)
	sys, sol := w.System()
	if ok, msg := sys.Satisfied(sol); !ok {
		t.Fatal(msg)
	}
	if eqs != len(sys.Eqs) || unknowns != len(sys.Names) {
		t.Fatalf("check %d %d system %d %d", eqs, unknowns, len(sys.Eqs), len(sys.Names))
	}
}

func TestBlockProbe(t *testing.T) {
	for _, tm := range []string{
		"1LC0LZ_0LA0RB_1RB1LA",
		"1RB1LC_0LA0RB_1LA0RZ",
		"1RB1RZ_0RC1LB_1LA0LA",
		"1RB1RZ_1LB0RC_1LC1LA",
	} {
		m := MustParse(tm)
		bs, ok := solveBlock(m)
		t.Logf("%s ok=%v block=%d hist=%v windows=%d left=%d right=%d", tm, ok, bs.Block, bs.Hist, len(bs.State), len(bs.Left), len(bs.Right))
		if tm == "1RB1RZ_1LB0RC_1LC1LA" && ok {
			t.Fatal("shift champion was block-closed")
		}
	}
}

func TestCPSHoldout(t *testing.T) {
	m := MustParse("1RB1RZ_0RC1LB_1LA0LA")
	w := Solve(m, 64)
	if w.Kind != KindClosed || w.Closed == nil {
		t.Fatalf("got %s", w.Kind)
	}
	cs := w.Closed
	t.Logf("radius=%d hist=%v windows=%d left=%d right=%d", cs.Radius, cs.Hist, len(cs.State), len(cs.Left), len(cs.Right))
	if eqs, unknowns, err := w.Check(); err != nil {
		t.Fatal(err)
	} else {
		t.Logf("equations=%d unknowns=%d", eqs, unknowns)
	}
	sys, sol := w.System()
	if ok, msg := sys.Satisfied(sol); !ok {
		t.Fatal(msg)
	}
	if !concreteInside(t, m, *cs, 4000) {
		t.Fatal("concrete run left the closed set")
	}
	halt := MustParse("1RB1RZ_1LB0RC_1LC1LA")
	if _, ok := solveClosed(halt); ok {
		t.Fatal("shift champion was certified non-halting")
	}
}

func concreteInside(t *testing.T, m Machine, cs Closed, limit int) bool {
	t.Helper()
	tape := map[int]int{}
	h, q := 0, 0
	ncell := 2*cs.Radius + 1
	for step := 0; step < limit; step++ {
		var k cpsKey
		k.st = uint8(q)
		for i := 0; i < ncell; i++ {
			k.cell[i] = uint8(tape[h-cs.Radius+i])
		}
		if lookupCtx(cs, k) < 0 {
			t.Logf("step %d window missing, state %d head %d", step, q, h)
			return false
		}
		bit := cellBit(tape[h], cs.Hist)
		tr := m.T[q][bit]
		if !tr.Defined || tr.Next == m.N {
			t.Logf("halted at step %d", step)
			return false
		}
		tape[h] = writeSym(tr.Write, q, bit, cs.Hist)
		if tr.Dir == 1 {
			h++
		} else {
			h--
		}
		q = tr.Next
	}
	return true
}
func TestBB3Known(t *testing.T) {
	cases := []struct {
		tm    string
		kind  Kind
		steps int
		ones  int
	}{
		{"1RB1RZ_1LB0RC_1LC1LA", KindHalt, 21, 5},
		{"1RB1RZ_0RC1RB_1LC1LA", KindHalt, 14, 6},
		{"1RB1RC_1LC1RZ_1RA0LB", KindHalt, 13, 6},
		{"1RB1LC_1LA1RB_1LB1RZ", KindHalt, 13, 6},
		{"1RB1RA_1LC1RZ_1RA1LB", KindHalt, 12, 6},
		{"1RB1LC_1RC1RZ_1LA0LB", KindHalt, 11, 6},
		{"1RB1LB_0RC0LA_1LC0LA", KindRight, 0, 0}, // preperiod 101, or left
		{"1RB0LA_0RC1LA_1LC0RB", KindRight, 0, 0}, // period 92
	}
	for _, row := range cases {
		m := MustParse(row.tm)
		w := Solve(m, 512)
		t.Logf("%s -> %s steps=%d ones=%d T0=%d T1=%d Lrad=%d snaps=%d",
			row.tm, w.Kind, w.Steps(), w.Ones, w.T0, w.T1, w.Lrad, len(w.Snaps))
		if row.kind == KindHalt {
			if w.Kind != KindHalt || w.Steps() != row.steps || w.Ones != row.ones {
				t.Fatalf("%s: got %s steps=%d ones=%d", row.tm, w.Kind, w.Steps(), w.Ones)
			}
			if _, _, err := w.Check(); err != nil {
				t.Fatal(err)
			}
		}
		var maxB int
		for _, s := range w.Snaps {
			if b := bits.Len(uint(s.L)); b > maxB {
				maxB = b
			}
			if b := bits.Len(uint(s.R)); b > maxB {
				maxB = b
			}
		}
		t.Logf("  max half-tape bits %d", maxB)
	}
}

func TestBB3ClosedAll(t *testing.T) {
	total, err := machineCount(3)
	if err != nil {
		t.Fatal(err)
	}
	workers := 8
	type part struct {
		undecided int
		closed    int
		fail      string
		maxEq     int
	}
	parts := make([]part, workers)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		lo := total * w / workers
		hi := total * (w + 1) / workers
		wg.Add(1)
		go func(w, lo, hi int) {
			defer wg.Done()
			var p part
			_, err := eachMachineRange(3, lo, hi, func(m Machine) error {
				// Classical certificates first, by a direct Solve.
				// Solve calls the closed-set search only when those miss.
				wtn := Solve(m, 64)
				if wtn.Kind == KindUndecided || wtn.Kind == KindOverflow {
					p.undecided++
					if p.fail == "" {
						p.fail = m.String() + " " + wtn.Kind.String()
					}
					return nil
				}
				if wtn.Kind == KindClosed {
					p.closed++
					eqs, _, err := wtn.Check()
					if err != nil && p.fail == "" {
						p.fail = m.String() + ": " + err.Error()
					}
					if eqs > p.maxEq {
						p.maxEq = eqs
					}
					if wtn.Closed != nil && !concreteInside(t, m, *wtn.Closed, 500) && p.fail == "" {
						p.fail = m.String() + " left the closed set"
					}
					if wtn.Blocks != nil && haltsWithin(m, 20000) && p.fail == "" {
						p.fail = m.String() + " block certificate halted"
					}
				}
				return nil
			})
			if err != nil && p.fail == "" {
				p.fail = err.Error()
			}
			parts[w] = p
		}(w, lo, hi)
	}
	wg.Wait()
	var undecided, closed, maxEq int
	for _, p := range parts {
		undecided += p.undecided
		closed += p.closed
		if p.maxEq > maxEq {
			maxEq = p.maxEq
		}
		if p.fail != "" {
			t.Error(p.fail)
		}
	}
	t.Logf("closed=%d still undecided=%d max equations=%d", closed, undecided, maxEq)
	if undecided != 0 {
		t.Fatalf("%d machines still undecided", undecided)
	}
}
