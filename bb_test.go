// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import "testing"

func TestChampionTrace(t *testing.T) {
	m := MustParse("1RB1LB_1LA1RZ")
	// Hand trace. Each line is the configuration before the step,
	// then the expected head and the cells that hold a 1.
	type row struct {
		q    int
		h    int
		ones []int
	}
	want := []row{
		{q: 0, h: 0},
		{q: 1, h: 1, ones: []int{0}},
		{q: 0, h: 0, ones: []int{0, 1}},
		{q: 1, h: -1, ones: []int{0, 1}},
		{q: 0, h: -2, ones: []int{-1, 0, 1}},
		{q: 1, h: -1, ones: []int{-2, -1, 0, 1}},
		{q: 2, h: 0, ones: []int{-2, -1, 0, 1}},
	}
	tape := map[int]int{}
	h := 0
	q := 0
	snap := Snap{}
	for step, row := range want {
		if q != row.q || h != row.h {
			t.Fatalf("step %d: map state (%d,%d), want (%d,%d)", step, q, h, row.q, row.h)
		}
		if snap.Q != row.q || snap.H != row.h || snap.L != leftInt(tape, h) || snap.R != rightInt(tape, h) {
			t.Fatalf("step %d: snap %+v, want q=%d h=%d L=%d R=%d",
				step, snap, row.q, row.h, leftInt(tape, h), rightInt(tape, h))
		}
		got := map[int]int{}
		for _, c := range row.ones {
			got[c] = 1
		}
		for c, v := range tape {
			if v != got[c] {
				t.Fatalf("step %d: cell %d = %d, want %d", step, c, v, got[c])
			}
		}
		for c := range got {
			if tape[c] != 1 {
				t.Fatalf("step %d: cell %d is blank, want 1", step, c)
			}
		}
		if q == m.N {
			break
		}
		sym := tape[h]
		tr := m.T[q][sym]
		tape[h] = tr.Write
		if tr.Dir == 1 {
			h++
		} else {
			h--
		}
		q = tr.Next
		var err error
		snap, err = m.Step(snap)
		if err != nil {
			t.Fatal(err)
		}
	}
	if q != m.N {
		t.Fatal("champion did not halt")
	}
	w := Solve(m, 16)
	if w.Kind != KindHalt || w.Steps() != 6 || w.Ones != 4 {
		t.Fatalf("champion solved as %s steps=%d ones=%d", w.Kind, w.Steps(), w.Ones)
	}
	sys, sol := w.System()
	if ok, msg := sys.Satisfied(sol); !ok {
		t.Fatal(msg)
	}
	if eqs, unknowns, err := w.Check(); err != nil || eqs != len(sys.Eqs) || unknowns != len(sys.Names) {
		t.Fatalf("check eqs=%d unknowns=%d err=%v, system eqs=%d unknowns=%d",
			eqs, unknowns, err, len(sys.Eqs), len(sys.Names))
	}
}

func leftInt(tape map[int]int, h int) int {
	n := 0
	pow := 1
	for c := h - 1; c >= h-32; c-- {
		if tape[c] != 0 {
			n += pow
		}
		// Stop once the remaining cells are blank.
		blank := true
		for k := c - 1; k >= h-32; k-- {
			if tape[k] != 0 {
				blank = false
				break
			}
		}
		pow *= 2
		if blank {
			break
		}
	}
	return n
}

func rightInt(tape map[int]int, h int) int {
	n := 0
	pow := 1
	for c := h; c <= h+32; c++ {
		if tape[c] != 0 {
			n += pow
		}
		blank := true
		for k := c + 1; k <= h+32; k++ {
			if tape[k] != 0 {
				blank = false
				break
			}
		}
		pow *= 2
		if blank {
			break
		}
	}
	return n
}

func TestTNF(t *testing.T) {
	halt := []struct {
		tm    string
		steps int
		ones  int
	}{
		{"1RB1LB_1LA1RZ", 6, 4},
		{"1RB1RZ_1LB1LA", 6, 3},
		{"1RB0LB_1LA1RZ", 6, 3},
		{"1RB1RZ_0LB1LA", 6, 2},
		{"1RB1LA_1LA1RZ", 5, 3},
		{"1RB1LA_0LA1RZ", 5, 2},
		{"1RB1RZ_1LB1RA", 4, 2},
		{"1RB1RB_1LA1RZ", 4, 2},
		{"1RB1RZ_1LB0RA", 4, 1},
		{"1RB0RB_1LA1RZ", 4, 1},
		{"1RB1RZ_1LA---", 3, 2},
		{"1RB---_1LB1RZ", 3, 2},
		{"1RB1RZ_0LA---", 3, 1},
		{"1RB---_0LB1RZ", 3, 1},
		{"1RB---_1RZ---", 2, 2},
	}
	nonhalt := []string{
		"1RB0RB_0LA---",
		"1RB1RB_0LA---",
		"1RB---_0LB1RB",
		"1RB1RA_1LA---",
		"1RB1LB_0LA---",
		"1RB0RA_1LA---",
		"1RB0LB_0LA---",
		"1RB1RA_0LA---",
		"1RB---_1LB1RB",
		"1RB---_0LB1RA",
		"1RB---_0LB0LA",
		"1RB0RA_0LA---",
		"1RB0LA_1LA---",
		"1RB0LA_0LA---",
		"1RB---_1LB0LA",
		"1RB---_0LB0RA",
		"1RB---_1RA---",
		"1RB---_0RA---",
		"1RB---_1LB0RB",
		"1RB---_1LB0LB",
		"1RB---_0LB1LB",
		"1RB---_1LB1LB",
		"1RB---_0LB0RB",
		"1RB---_0LB0LB",
		"1RB---_0RB---",
		"1RB---_1RB---",
	}
	fills := []Trans{
		{Write: 1, Dir: 1, Next: 2, Defined: true},
		{Write: 0, Dir: 0, Next: 0, Defined: true},
	}
	for _, row := range halt {
		base := MustParse(row.tm)
		for _, fill := range fills {
			m := complete(base, fill)
			w := Solve(m, 32)
			if w.Kind != KindHalt || w.Steps() != row.steps || w.Ones != row.ones {
				t.Fatalf("%s filled %v: got %s steps=%d ones=%d, want halt %d %d",
					row.tm, fill, w.Kind, w.Steps(), w.Ones, row.steps, row.ones)
			}
			sys, sol := w.System()
			if ok, msg := sys.Satisfied(sol); !ok {
				t.Fatalf("%s: %s", row.tm, msg)
			}
			if eqs, unknowns, err := w.Check(); err != nil || eqs != len(sys.Eqs) || unknowns != len(sys.Names) {
				t.Fatalf("%s: check eqs=%d unknowns=%d err=%v, system eqs=%d unknowns=%d",
					row.tm, eqs, unknowns, err, len(sys.Eqs), len(sys.Names))
			}
		}
	}
	for _, tm := range nonhalt {
		base := MustParse(tm)
		for _, fill := range fills {
			m := complete(base, fill)
			w := Solve(m, 32)
			if w.Kind != KindCycler && w.Kind != KindRight && w.Kind != KindLeft && w.Kind != KindNoHalt {
				t.Fatalf("%s filled %+v: got %s, want a non-halting certificate", tm, fill, w.Kind)
			}
			sys, sol := w.System()
			if ok, msg := sys.Satisfied(sol); !ok {
				t.Fatalf("%s: %s", tm, msg)
			}
			if eqs, unknowns, err := w.Check(); err != nil || eqs != len(sys.Eqs) || unknowns != len(sys.Names) {
				t.Fatalf("%s: check eqs=%d unknowns=%d err=%v, system eqs=%d unknowns=%d",
					tm, eqs, unknowns, err, len(sys.Eqs), len(sys.Names))
			}
			if steps, ones, halted := tapeRun(m, 40); halted {
				t.Fatalf("%s certificate %s but the tape run halted at %d with %d ones", tm, w.Kind, steps, ones)
			}
		}
	}
}

func complete(m Machine, fill Trans) Machine {
	for st := 0; st < 2; st++ {
		for sym := 0; sym < 2; sym++ {
			if !m.T[st][sym].Defined {
				m.T[st][sym] = fill
			}
		}
	}
	return m
}

// tapeRun is an independent tape-map simulator. It does not use the
// half-tape integer encoding.
func tapeRun(m Machine, limit int) (steps, ones int, halted bool) {
	tape := map[int]int{}
	h := 0
	q := 0
	for steps = 1; steps <= limit; steps++ {
		tr := m.T[q][tape[h]]
		tape[h] = tr.Write
		if tr.Dir == 1 {
			h++
		} else {
			h--
		}
		q = tr.Next
		if q == m.N {
			for _, v := range tape {
				ones += v
			}
			return steps, ones, true
		}
	}
	return limit, 0, false
}

func TestTapeAgreesOnHalting(t *testing.T) {
	_, err := EachMachine(2, func(m Machine) error {
		w := Solve(m, 48)
		// Run well past the longest certificate (step 8) so a mistaken
		// non-halting certificate still has to survive a long blank-tape run.
		steps, ones, halted := tapeRun(m, 256)
		switch w.Kind {
		case KindHalt:
			if !halted || steps != w.Steps() || ones != w.Ones {
				t.Fatalf("%s: certificate halts in %d with %d ones, tape run halted=%v steps=%d ones=%d",
					m, w.Steps(), w.Ones, halted, steps, ones)
			}
		case KindCycler, KindRight, KindLeft, KindNoHalt:
			if halted {
				t.Fatalf("%s: %s certificate but tape run halted in %d steps", m, w.Kind, steps)
			}
		default:
			t.Fatalf("%s: %s", m, w.Kind)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestBB2(t *testing.T) {
	proof, err := Prove(2, 48)
	if err != nil {
		t.Fatal(err)
	}
	if proof.Machines != 20736 {
		t.Fatalf("machines = %d, want 20736", proof.Machines)
	}
	if proof.BB != 6 || proof.Sigma != 4 {
		t.Fatalf("BB(2)=%d Σ(2)=%d, want 6 and 4", proof.BB, proof.Sigma)
	}
	if !contains(proof.StepChamps, "1RB1LB_1LA1RZ") {
		t.Fatalf("step champions %v omit 1RB1LB_1LA1RZ", proof.StepChamps)
	}
	if !contains(proof.SigmaChamps, "1RB1LB_1LA1RZ") {
		t.Fatalf("ones champions %v omit 1RB1LB_1LA1RZ", proof.SigmaChamps)
	}
	if proof.Halt+proof.Cycler+proof.Right+proof.Left+proof.NoHalt != proof.Machines {
		t.Fatalf("census does not add up: %+v", proof)
	}
}

func TestBB3(t *testing.T) {
	proof, err := Prove(3, 64)
	if err != nil {
		t.Fatal(err)
	}
	if proof.Machines != 16777216 {
		t.Fatalf("machines = %d, want 16777216", proof.Machines)
	}
	if proof.BB != 21 || proof.Sigma != 6 {
		t.Fatalf("BB(3)=%d Σ(3)=%d, want 21 and 6", proof.BB, proof.Sigma)
	}
	if proof.Halt != 7571840 || proof.Cycler != 309424 || proof.Right != 2952952 || proof.Left != 2952952 ||
		proof.NoHalt != 2985984 || proof.Closed != 4016 || proof.Bounce != 48 || proof.MaxCert != 29 {
		t.Fatalf("census %+v", proof)
	}
	if len(proof.StepChamps) != 16 || len(proof.SigmaChamps) != 40 {
		t.Fatalf("step champions %d, ones champions %d", len(proof.StepChamps), len(proof.SigmaChamps))
	}
	const step = "1RB1RZ_1LB0RC_1LC1LA"
	if !contains(proof.StepChamps, step) {
		t.Fatalf("step champions omit %s (%d champions)", step, len(proof.StepChamps))
	}
	ones := []string{
		"1RB1RZ_0RC1RB_1LC1LA",
		"1RB1RC_1LC1RZ_1RA0LB",
		"1RB1LC_1LA1RB_1LB1RZ",
		"1RB1RA_1LC1RZ_1RA1LB",
		"1RB1LC_1RC1RZ_1LA0LB",
	}
	for _, s := range ones {
		if !contains(proof.SigmaChamps, s) {
			t.Fatalf("ones champions omit %s (%d champions)", s, len(proof.SigmaChamps))
		}
	}
	sum := proof.Halt + proof.Cycler + proof.Right + proof.Left + proof.NoHalt + proof.Closed + proof.Bounce
	if sum != proof.Machines {
		t.Fatalf("census %d + %d + %d + %d + %d + %d + %d = %d, machines %d",
			proof.Halt, proof.Cycler, proof.Right, proof.Left, proof.NoHalt, proof.Closed, proof.Bounce, sum, proof.Machines)
	}
	champ := MustParse(step)
	w := Solve(champ, 64)
	if w.Kind != KindHalt || w.Steps() != proof.BB || w.Ones != 5 {
		t.Fatalf("step champion decided as %s in %d steps with %d ones", w.Kind, w.Steps(), w.Ones)
	}
	if _, _, err := w.Check(); err != nil {
		t.Fatal(err)
	}
	t.Log(proof)
	t.Logf("closed=%d bounce=%d step champions=%d ones champions=%d",
		proof.Closed, proof.Bounce, len(proof.StepChamps), len(proof.SigmaChamps))
}

// TNF shift and ones champions. BB(4) = 107 and Σ(4) = 13. BB(5) = 47176870
// and Σ(5) = 4098. The first machine of each pair is the shift champion.
//
// simulateBlank counts the cells. CheckHaltWitness substitutes the same
// run into the halting Diophantine system. When the half-tapes fit in a
// machine int, Solve and Witness.Check evaluate that system too.
func TestBB45Champions(t *testing.T) {
	champs := []struct {
		tm    string
		steps int
		ones  int
		wide  bool
	}{
		{"1RB1LB_1LA0LC_1RZ1LD_1RD0RA", 107, 13, false},
		{"1RB0RC_1LA1RA_1RZ1RD_1LD0LB", 96, 13, false},
		{"1RB1LC_1RC1RB_1RD0LE_1LA1LD_1RZ0LA", 47176870, 4098, true},
		{"1RB1RA_1LC1LB_1RA1LD_1RA1LE_1RZ0LC", 11798826, 4098, true},
	}
	for _, row := range champs {
		t.Run(row.tm, func(t *testing.T) {
			m := MustParse(row.tm)
			steps, ones, halted := simulateBlank(m, row.steps)
			if !halted || steps != row.steps || ones != row.ones {
				t.Fatalf("halted=%v steps=%d ones=%d, want halt %d %d",
					halted, steps, ones, row.steps, row.ones)
			}
			wSteps, wOnes, eqs, unknowns, err := CheckHaltWitness(m, row.steps)
			if err != nil || wSteps != row.steps || wOnes != row.ones {
				t.Fatalf("diophantine witness steps=%d ones=%d eqs=%d unknowns=%d err=%v, want %d %d",
					wSteps, wOnes, eqs, unknowns, err, row.steps, row.ones)
			}
			w := Solve(m, row.steps)
			if row.wide {
				if w.Kind != KindOverflow {
					t.Fatalf("Solve returned %s for a tape that overflows a machine int", w.Kind)
				}
				return
			}
			if w.Kind != KindHalt || w.Steps() != row.steps || w.Ones != row.ones {
				t.Fatalf("Solve returned %s steps=%d ones=%d", w.Kind, w.Steps(), w.Ones)
			}
			gotEqs, gotUnknowns, err := w.Check()
			if err != nil {
				t.Fatal(err)
			}
			if gotEqs != eqs || gotUnknowns != unknowns {
				t.Fatalf("Check has %d equations and %d unknowns, CheckHaltWitness has %d and %d",
					gotEqs, gotUnknowns, eqs, unknowns)
			}
		})
	}
}

// simulateBlank runs m from a blank tape until it halts or takes limit steps.
// The halting transition counts. ones is the number of 1s left on the tape.
func simulateBlank(m Machine, limit int) (steps, ones int, halted bool) {
	tape := []byte{0}
	lo := 0
	head := 0
	q := 0
	for steps < limit {
		i := head - lo
		if i < 0 {
			n := make([]byte, len(tape)-i)
			copy(n[-i:], tape)
			tape = n
			lo = head
			i = 0
		} else if i >= len(tape) {
			n := make([]byte, i+1)
			copy(n, tape)
			tape = n
		}
		tr := m.T[q][tape[i]]
		if !tr.Defined {
			return steps, 0, false
		}
		tape[i] = byte(tr.Write)
		if tr.Dir == 1 {
			head++
		} else {
			head--
		}
		q = tr.Next
		steps++
		if q == m.N {
			for _, c := range tape {
				ones += int(c)
			}
			return steps, ones, true
		}
	}
	return steps, 0, false
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
