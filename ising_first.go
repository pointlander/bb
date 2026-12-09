// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import "sync"

// decideByIsing asks SolveIsing before the trace search in Solve.
//
// Two blank-tape cases fit in the exact-search box. A machine with no halt
// instruction is the register program that decrements A and stays at
// instruction 0; SolveIsing reports loop, and the witness is KindNoHalt.
// A machine whose first blank-tape transition enters halt is the
// one-instruction halt program; SolveIsing reports halt, and the witness
// is that single Turing step. Any other machine does not fit the box, so
// the trace search decides it. The two programs do not depend on the
// particular machine, so each Ising search runs once.
func decideByIsing(m Machine) (Witness, bool) {
	if noHaltTransition(m) {
		v, err := selfLoopVerdict()
		if err != nil || v != VerdictLoop {
			return Witness{}, false
		}
		return Witness{M: m, Kind: KindNoHalt}, true
	}
	if m.N < 1 || len(m.T) == 0 {
		return Witness{}, false
	}
	tr := m.T[0][0]
	if !tr.Defined || tr.Next != m.N {
		return Witness{}, false
	}
	v, err := immediateHaltVerdict()
	if err != nil || v != VerdictHalt {
		return Witness{}, false
	}
	start := Snap{}
	next, err := m.Step(start)
	if err != nil || next.Q != m.N {
		return Witness{}, false
	}
	return Witness{M: m, Kind: KindHalt, Snaps: []Snap{start, next}, Ones: next.Ones()}, true
}

var (
	selfLoopOnce sync.Once
	selfLoopV    Verdict
	selfLoopErr  error

	haltOnce sync.Once
	haltV    Verdict
	haltErr  error
)

func selfLoopVerdict() (Verdict, error) {
	selfLoopOnce.Do(func() {
		p := Program{{Op: OpDec, Reg: 0, Pos: 0, Zero: 0}}
		selfLoopV, _, selfLoopErr = p.SolveIsing(2, 1)
	})
	return selfLoopV, selfLoopErr
}

func immediateHaltVerdict() (Verdict, error) {
	haltOnce.Do(func() {
		p := Program{{Op: OpHalt}}
		haltV, _, haltErr = p.SolveIsing(1, 1)
	})
	return haltV, haltErr
}
