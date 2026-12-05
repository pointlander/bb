// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"math"
	"testing"
)

// These parameters reach the exact ground penalty on the glasses below.
const (
	diqaSteps = 64
	diqaTau   = 0.5
)

func TestDiQAAngles(t *testing.T) {
	beta, gamma := diqaAngles(2, 1)
	if beta[0] != -0.5 || beta[1] != 0 || gamma[0] != 0 || gamma[1] != 1 {
		t.Fatalf("p=2 beta %v gamma %v", beta, gamma)
	}
	beta, gamma = diqaAngles(3, 1)
	// s = 0, 1/2, 1 and A = 1, 1/2, 0, so
	// β = -3/4, -1/4, 0 and γ = 0, 1/2, 1.
	if beta[0] != -0.75 || beta[1] != -0.25 || beta[2] != 0 || gamma[0] != 0 || gamma[1] != 0.5 || gamma[2] != 1 {
		t.Fatalf("p=3 beta %v gamma %v", beta, gamma)
	}
}

func TestDiQARejectsBadArguments(t *testing.T) {
	g, err := bitVar(1, 0).Glass()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := g.DiQA(1, 1); err == nil {
		t.Fatal("one step was accepted")
	}
	for _, tau := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		if _, _, err := g.DiQA(2, tau); err == nil {
			t.Fatalf("tau %v was accepted", tau)
		}
	}
	n := maxDiQASpins + 1
	wide := Glass{Logical: n, H4: make([]int64, n)}
	wide.J4 = make([][]int64, n)
	for i := range wide.J4 {
		wide.J4[i] = make([]int64, n)
	}
	if _, _, err := wide.DiQA(2, 1); err == nil {
		t.Fatal("spin cap was not enforced")
	}
}

func TestDiQAConstantField(t *testing.T) {
	g := Glass{
		Logical: 2,
		H4:      []int64{0, 0},
		J4:      [][]int64{{0, 0}, {0, 0}},
		C4:      8,
	}
	spins, energy, err := g.DiQA(4, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	if energy != 2 || len(spins) != 2 || spins[0] != 1 || spins[1] != 1 {
		t.Fatalf("spins %v energy %d", spins, energy)
	}
}

func TestDiQASingleSpinDown(t *testing.T) {
	// 1-b0 is zero only at b0=1, which is spin -1.
	p := bitConst(1, 1).Add(bitVar(1, 0).Scale(-1))
	g, err := p.Glass()
	if err != nil {
		t.Fatal(err)
	}
	spins, energy, peak, err := g.diqa(diqaSteps, diqaTau)
	if err != nil {
		t.Fatal(err)
	}
	if energy != 0 || len(spins) != 1 || spins[0] != -1 || peak < 0.9 {
		t.Fatalf("spins %v energy %d peak %g", spins, energy, peak)
	}
}

func TestDiQABothSpinsDown(t *testing.T) {
	// (1-b0)(1-b1) is zero except at bits 0,0. The measured mode is both spins down.
	p := bitConst(2, 1).
		Add(bitVar(2, 0).Scale(-1)).
		Add(bitVar(2, 1).Scale(-1)).
		Add(bitVar(2, 0).Mul(bitVar(2, 1)))
	g, err := p.Glass()
	if err != nil {
		t.Fatal(err)
	}
	exactBits, exactE, err := g.Solve(maxExactSpins)
	if err != nil {
		t.Fatal(err)
	}
	spins, energy, peak, err := g.diqa(diqaSteps, diqaTau)
	if err != nil {
		t.Fatal(err)
	}
	got, err := g.Energy(spins)
	if err != nil {
		t.Fatal(err)
	}
	if energy != exactE || got != energy || energy != 0 || peak < 0.4 {
		t.Fatalf("diqa %d exact %d bits %v spins %v peak %g", energy, exactE, exactBits, spins, peak)
	}
	if len(spins) != 2 || spins[0] != -1 || spins[1] != -1 {
		t.Fatalf("spins %v peak %g", spins, peak)
	}
}

func TestDiQACubicMatchesExact(t *testing.T) {
	p := bitVar(3, 0).Mul(bitVar(3, 1)).Mul(bitVar(3, 2))
	g, err := p.Glass()
	if err != nil {
		t.Fatal(err)
	}
	_, exactE, err := g.Solve(maxExactSpins)
	if err != nil {
		t.Fatal(err)
	}
	if exactE != 0 {
		t.Fatalf("exact energy %d", exactE)
	}
	spins, energy, peak, err := g.diqa(diqaSteps, diqaTau)
	if err != nil {
		t.Fatal(err)
	}
	got, err := g.Energy(spins)
	if err != nil {
		t.Fatal(err)
	}
	// A flat state puts probability 1/16 on the all-+1 ground state.
	// Require the mode to rise above that tie.
	if got != energy || energy != exactE || peak < 0.15 {
		t.Fatalf("diqa energy %d evaluates to %d, exact %d, peak %g, spins %v", energy, got, exactE, peak, spins)
	}
	if len(spins) != g.spins() {
		t.Fatalf("spins %v", spins)
	}
	for i, s := range spins {
		if s != 1 && s != -1 {
			t.Fatalf("spin %d is %d", i, s)
		}
	}
}
