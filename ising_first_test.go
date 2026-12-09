// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import "testing"

func TestIsingBeforeSolve(t *testing.T) {
	noHalt := MustParse("1RB1LB_1LA1LA")
	w, ok := decideByIsing(noHalt)
	if !ok || w.Kind != KindNoHalt {
		t.Fatalf("no-halt Ising decision: ok=%v kind=%s", ok, w.Kind)
	}
	v, err := selfLoopVerdict()
	if err != nil || v != VerdictLoop {
		t.Fatalf("self-loop SolveIsing: %s %v", v, err)
	}
	if got := Solve(noHalt, 64); got.Kind != KindNoHalt {
		t.Fatalf("Solve %s", got.Kind)
	}

	halt := MustParse("1RZ---")
	w, ok = decideByIsing(halt)
	if !ok || w.Kind != KindHalt || w.Steps() != 1 || w.Ones != 1 {
		t.Fatalf("immediate halt: ok=%v %s steps=%d ones=%d", ok, w.Kind, w.Steps(), w.Ones)
	}
	v, err = immediateHaltVerdict()
	if err != nil || v != VerdictHalt {
		t.Fatalf("halt program SolveIsing: %s %v", v, err)
	}
	got := Solve(halt, 8)
	if got.Kind != KindHalt || got.Steps() != 1 || got.Ones != 1 {
		t.Fatalf("Solve immediate halt: %s steps=%d ones=%d", got.Kind, got.Steps(), got.Ones)
	}

	later := MustParse("1RB---_1RZ---")
	if _, ok := decideByIsing(later); ok {
		t.Fatal("a two-step halt fit in the Ising box")
	}
	got = Solve(later, 8)
	if got.Kind != KindHalt || got.Steps() != 2 {
		t.Fatalf("two-step halt: %s steps=%d", got.Kind, got.Steps())
	}
}
