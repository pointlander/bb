// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"crypto/sha256"
	"testing"
)

func TestActionIsHashOfScannedSymbols(t *testing.T) {
	tape := map[int]int{}
	var seen []byte
	head := 0
	for step := 0; step < 64; step++ {
		symbol := byte(tape[head])
		next := append(append([]byte{}, seen...), symbol)
		sum := sha256.Sum256(next)
		var act Action
		head, seen, act = Step(tape, head, seen)
		if string(seen) != string(next) {
			t.Fatalf("step %d: history %x, scanned %x", step, seen, next)
		}
		if act.Write != int(sum[0]) || act.Dir != int(sum[1]&1) {
			t.Fatalf("step %d: action %s, digest %x", step, act, sum[:2])
		}
		if tape[head-dirSign(act.Dir)] != act.Write && !(act.Write == 0 && tape[head-dirSign(act.Dir)] == 0) {
			t.Fatalf("step %d: cell holds %d, wrote %d", step, tape[head-dirSign(act.Dir)], act.Write)
		}
	}
}

func TestMovesBothWays(t *testing.T) {
	stats := Run(256)
	if stats.Left == 0 || stats.Right == 0 {
		t.Fatalf("left %d right %d", stats.Left, stats.Right)
	}
}

func TestWritesHigherEntropy(t *testing.T) {
	stats := Run(256)
	if distinct(stats.Writes) < 16 {
		t.Fatalf("distinct bytes %d", distinct(stats.Writes))
	}
	if h := Entropy(stats.Writes); h <= 1 {
		t.Fatalf("entropy %.2f bits", h)
	}
}

func dirSign(dir int) int {
	if dir == 1 {
		return 1
	}
	return -1
}
