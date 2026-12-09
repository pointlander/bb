// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import "testing"

func TestQuadratizeCubic(t *testing.T) {
	p := bitVar(3, 0).Mul(bitVar(3, 1)).Mul(bitVar(3, 2))
	q, pairs, err := quadratize(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(pairs) != 1 || pairs[0] != [2]int{0, 1} || q.n != 4 {
		t.Fatalf("pairs %v n %d", pairs, q.n)
	}
	g, err := p.Glass()
	if err != nil {
		t.Fatal(err)
	}
	for mask := 0; mask < 8; mask++ {
		bits := []int{mask & 1, (mask >> 1) & 1, (mask >> 2) & 1}
		got, err := g.EnergyBits(bits)
		if err != nil {
			t.Fatal(err)
		}
		want := p.EvalBits(bits)
		if got != want {
			t.Fatalf("bits %v: ising %d want %d", bits, got, want)
		}
	}
}

func TestPellExponent(t *testing.T) {
	cases := []struct{ b, n, c int }{
		{2, 0, 1},
		{2, 1, 2},
		{2, 2, 4},
		{3, 1, 3},
	}
	for _, tc := range cases {
		sys, sol, err := PellExponent(tc.b, tc.n, tc.c)
		if err != nil {
			t.Fatalf("b=%d n=%d c=%d: %v", tc.b, tc.n, tc.c, err)
		}
		if ok, msg := sys.Satisfied(sol); !ok {
			t.Fatalf("b=%d n=%d c=%d: %s", tc.b, tc.n, tc.c, msg)
		}
	}
	if _, _, err := PellExponent(2, 1, 3); err == nil {
		t.Fatal("2^1 = 3 was accepted")
	}
}

func TestIsingSolvesIncHalt(t *testing.T) {
	p := Program{
		{Op: OpInc, Reg: 0, Next: 1},
		{Op: OpHalt},
	}
	want, ok := p.Window(3, 1)
	if !ok {
		t.Fatal("window")
	}
	sys, sol, err := p.BoundedSystem(3, 1)
	if err != nil {
		t.Fatal(err)
	}
	if ok, msg := sys.Satisfied(sol); !ok {
		t.Fatal(msg)
	}
	verdict, got, err := p.SolveIsing(3, 1)
	if err != nil {
		t.Fatal(err)
	}
	if verdict != VerdictHalt {
		t.Fatalf("verdict %s", verdict)
	}
	if !sameFrames(got, want) {
		t.Fatalf("glass returned %v, window is %v", got, want)
	}
	tr, err := p.compileTrace(3, 1)
	if err != nil {
		t.Fatal(err)
	}
	cyc, err := p.loopCert(tr)
	if err != nil {
		t.Fatal(err)
	}
	if cyc.pen.EvalBits(cyc.witness(want, 1, 2)) == 0 {
		t.Fatal("frozen halt frames are a zero of the loop polynomial")
	}
}

func TestIsingEnergyMatchesPenalty(t *testing.T) {
	p := Program{
		{Op: OpInc, Reg: 0, Next: 1},
		{Op: OpHalt},
	}
	h, err := p.compileHalting(3, 1)
	if err != nil {
		t.Fatal(err)
	}
	g, err := h.pen.Glass()
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]int, h.pen.n)
	var zeros int
	for mask := 0; mask < 1<<uint(h.pen.n); mask++ {
		for i := range buf {
			if mask&(1<<uint(i)) != 0 {
				buf[i] = 1
			} else {
				buf[i] = 0
			}
		}
		want := h.pen.EvalBits(buf)
		got, err := g.EnergyBits(buf)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("mask %b: ising %d, penalty %d", mask, got, want)
		}
		if got == 0 {
			zeros++
		}
	}
	if zeros != 1 {
		t.Fatalf("penalty has %d zeros, want 1", zeros)
	}
}

func TestIsingSolvesDecToHalt(t *testing.T) {
	p := Program{
		{Op: OpDec, Reg: 0, Pos: 1, Zero: 2},
		{Op: OpHalt},
		{Op: OpHalt},
	}
	want, ok := p.Window(3, 1)
	if !ok {
		t.Fatal("window")
	}
	verdict, got, err := p.SolveIsing(3, 1)
	if err != nil {
		t.Fatal(err)
	}
	if verdict != VerdictHalt {
		t.Fatalf("verdict %s", verdict)
	}
	if !sameFrames(got, want) {
		t.Fatalf("glass returned %v, window is %v", got, want)
	}
}

func TestIsingSolvesIncThenDec(t *testing.T) {
	p := Program{
		{Op: OpInc, Reg: 0, Next: 1},
		{Op: OpDec, Reg: 0, Pos: 2, Zero: 2},
		{Op: OpHalt},
	}
	want, ok := p.Window(4, 1)
	if !ok {
		t.Fatal("window")
	}
	if want[1].A != 1 || want[2].A != 0 || want[2].PC != 2 {
		t.Fatalf("window %v", want)
	}
	verdict, got, err := p.SolveIsing(4, 1)
	if err != nil {
		t.Fatal(err)
	}
	if verdict != VerdictHalt {
		t.Fatalf("verdict %s", verdict)
	}
	if !sameFrames(got, want) {
		t.Fatalf("glass returned %v, window is %v", got, want)
	}
}

func TestIsingSolvesLoop(t *testing.T) {
	p := Program{{Op: OpDec, Reg: 0, Pos: 0, Zero: 0}}
	verdict, frames, err := p.SolveIsing(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if verdict != VerdictUnknown || frames != nil {
		t.Fatalf("one frame has verdict %s frames %v", verdict, frames)
	}
	verdict, frames, err = p.SolveIsing(2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if verdict != VerdictLoop {
		t.Fatalf("verdict %s", verdict)
	}
	want, halted := p.Run(0, 0, 1)
	if halted || !sameFrames(frames, want) {
		t.Fatalf("trace returned %v, run is %v halted=%v", frames, want, halted)
	}
	sys, sol, err := p.LoopSystem(2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if ok, msg := sys.Satisfied(sol); !ok {
		t.Fatal(msg)
	}
	sys, sol, err = p.BoundedSystem(2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := sys.Satisfied(sol); ok {
		t.Fatal("zero assignment satisfies a machine with no halt")
	}
}

func TestLoopPolynomialHasOneZero(t *testing.T) {
	p := Program{{Op: OpDec, Reg: 0, Pos: 0, Zero: 0}}
	tr, err := p.compileTrace(2, 1)
	if err != nil {
		t.Fatal(err)
	}
	cyc, err := p.loopCert(tr)
	if err != nil {
		t.Fatal(err)
	}
	frames, t0, t1, ok := p.cyclingRun(2, 1)
	if !ok {
		t.Fatal("cycle")
	}
	wantBits := cyc.witness(frames, t0, t1)
	g, err := cyc.pen.Glass()
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]int, cyc.pen.n)
	var zeros int
	for mask := 0; mask < 1<<uint(cyc.pen.n); mask++ {
		for i := range buf {
			if mask&(1<<uint(i)) != 0 {
				buf[i] = 1
			} else {
				buf[i] = 0
			}
		}
		want := cyc.pen.EvalBits(buf)
		got, err := g.EnergyBits(buf)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("mask %b: ising %d, penalty %d", mask, got, want)
		}
		if got == 0 {
			zeros++
			if !sameBits(buf, wantBits) {
				t.Fatalf("zero at %v, witness is %v", buf, wantBits)
			}
		}
	}
	if zeros != 1 {
		t.Fatalf("loop penalty has %d zeros, want 1", zeros)
	}
}

func TestIsingSolvesPeriodTwo(t *testing.T) {
	p := Program{
		{Op: OpInc, Reg: 1, Next: 1},
		{Op: OpDec, Reg: 1, Pos: 0, Zero: 0},
	}
	verdict, frames, err := p.SolveIsing(2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if verdict != VerdictUnknown || frames != nil {
		t.Fatalf("short box verdict %s frames %v", verdict, frames)
	}
	verdict, frames, err = p.SolveIsing(3, 1)
	if err != nil {
		t.Fatal(err)
	}
	if verdict != VerdictLoop {
		t.Fatalf("verdict %s", verdict)
	}
	if frames[0] != frames[2] || frames[0] == frames[1] || frames[2].B != 0 || frames[1].B != 1 {
		t.Fatalf("frames %v", frames)
	}
	sys, sol, err := p.BoundedSystem(3, 1)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := sys.Satisfied(sol); ok {
		t.Fatal("period-two loop satisfied the halting system")
	}
}

func TestIsingUnknownOnDivergence(t *testing.T) {
	p := Program{{Op: OpInc, Reg: 0, Next: 0}}
	verdict, frames, err := p.SolveIsing(2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if verdict != VerdictUnknown || frames != nil {
		t.Fatalf("running verdict %s frames %v", verdict, frames)
	}
	verdict, frames, err = p.SolveIsing(3, 1)
	if err != nil {
		t.Fatal(err)
	}
	if verdict != VerdictUnknown || frames != nil {
		t.Fatalf("diverging verdict %s frames %v", verdict, frames)
	}
	sys, sol, err := p.BoundedSystem(3, 1)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := sys.Satisfied(sol); ok {
		t.Fatal("diverging run satisfied the halting system")
	}
}

func TestTraceHaltOutsideWidthStaysUnknown(t *testing.T) {
	p := Program{
		{Op: OpInc, Reg: 0, Next: 1},
		{Op: OpInc, Reg: 0, Next: 2},
		{Op: OpHalt},
	}
	verdict, frames, err := p.SolveIsing(3, 1)
	if err != nil {
		t.Fatal(err)
	}
	if verdict != VerdictUnknown || frames != nil {
		t.Fatalf("verdict %s frames %v", verdict, frames)
	}
}

func TestIsingSolvesPastTwentySpins(t *testing.T) {
	if maxExactSpins < 24 {
		t.Fatalf("exact box is %d spins", maxExactSpins)
	}
	p := make(Program, 9)
	for i := range p {
		p[i] = Instr{Op: OpHalt}
	}
	tr, err := p.compileTrace(2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if tr.pen.n != 22 {
		t.Fatalf("spins %d", tr.pen.n)
	}
	want, ok := p.Window(2, 1)
	if !ok {
		t.Fatal("window")
	}
	verdict, got, err := p.SolveIsing(2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if verdict != VerdictHalt || !sameFrames(got, want) {
		t.Fatalf("verdict %s frames %v", verdict, got)
	}
}

func TestWidthTwoRunSatisfiesSystem(t *testing.T) {
	p := Program{
		{Op: OpInc, Reg: 0, Next: 1},
		{Op: OpInc, Reg: 0, Next: 2},
		{Op: OpHalt},
	}
	sys, sol, err := p.BoundedSystem(4, 2)
	if err != nil {
		t.Fatal(err)
	}
	if ok, msg := sys.Satisfied(sol); !ok {
		t.Fatal(msg)
	}
	if _, _, err := p.SolveIsing(4, 2); err == nil {
		t.Fatal("28-spin glass was enumerated")
	}
}

func sameBits(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func sameFrames(a, b []Frame) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
