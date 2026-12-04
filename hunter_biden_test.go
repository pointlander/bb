// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import "testing"

func TestHunterBidenOracle(t *testing.T) {
	m, err := loadStoryModel("testdata/hunter_biden.m")
	if err != nil {
		t.Fatal(err)
	}
	if m.question != "closed" || len(m.milestones) != 5 {
		t.Fatalf("question %s milestones %v", m.question, m.milestones)
	}
	verdict, frames, err := bruteOracle(m.program, 100)
	if err != nil {
		t.Fatal(err)
	}
	if verdict != VerdictLoop {
		t.Fatalf("verdict %s", verdict)
	}
	if len(frames) < 2 || frames[len(frames)-1] != frames[len(frames)-2] {
		t.Fatalf("frames %v", frames)
	}
	last := frames[len(frames)-1]
	if last.PC != 6 || last.A != 0 || last.B != 1 {
		t.Fatalf("loop frame %+v", last)
	}
	for _, f := range frames {
		if m.program[f.PC].Op == OpHalt {
			t.Fatal("halt instruction was reached")
		}
	}
	_, _, err = m.program.SolveIsing(len(frames), 3)
	if err == nil {
		t.Fatal("Ising box accepted a machine past the spin bound")
	}
}

func TestHunterBidenConsistency(t *testing.T) {
	m, err := loadStoryModel("testdata/hunter_biden_consistency.m")
	if err != nil {
		t.Fatal(err)
	}
	if m.question != "consistent" || len(m.milestones) != 3 {
		t.Fatalf("question %s milestones %v", m.question, m.milestones)
	}
	verdict, frames, err := bruteOracle(m.program, 20)
	if err != nil {
		t.Fatal(err)
	}
	if verdict != VerdictHalt {
		t.Fatalf("verdict %s", verdict)
	}
	last := frames[len(frames)-1]
	if last.PC != 3 || last.A != 1 || last.B != 0 || m.program[last.PC].Op != OpHalt {
		t.Fatalf("halt frame %+v", last)
	}
	if m.program[2].Op != OpDec || m.program[2].Pos != 2 || m.program[2].Zero != 2 {
		t.Fatal("contradiction branch is not a loop")
	}
	glass, got, err := m.program.SolveIsing(len(frames), 1)
	if err != nil {
		t.Fatal(err)
	}
	if glass != VerdictHalt || !sameFrames(got, frames) {
		t.Fatalf("glass %s frames %v, brute %v", glass, got, frames)
	}
}
