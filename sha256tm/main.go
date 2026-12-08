// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command sha256tm is a Turing machine with no transition table.
// Each step appends the symbol under the head to the scan history and
// takes SHA-256 of that history. The first digest byte is written on
// the cell. The low bit of the second byte chooses left or right.
package main

import (
	"crypto/sha256"
	"fmt"
	"math"
)

// Action is one step: the symbol written under the head, then a move.
// Dir is 0 for left and 1 for right, matching the rest of the module.
// Write is a full digest byte, so a cell holds one of 256 symbols.
type Action struct {
	Write int
	Dir   int
}

func (a Action) String() string {
	arrow := "L"
	if a.Dir == 1 {
		arrow = "R"
	}
	return fmt.Sprintf("%02x%s", a.Write, arrow)
}

// ActionOf is the transition for a scan history. seen[0] is the first
// symbol that was under the head, and seen[len-1] is the symbol under
// the head now.
func ActionOf(seen []byte) Action {
	sum := sha256.Sum256(seen)
	return Action{Write: int(sum[0]), Dir: int(sum[1] & 1)}
}

// Step reads the symbol under the head, appends it to seen, and applies
// SHA-256 of that history. A missing cell is blank, symbol 0. Writing 0
// leaves the cell blank.
func Step(tape map[int]int, head int, seen []byte) (int, []byte, Action) {
	seen = append(seen, byte(tape[head]))
	act := ActionOf(seen)
	if act.Write == 0 {
		delete(tape, head)
	} else {
		tape[head] = act.Write
	}
	if act.Dir == 1 {
		head++
	} else {
		head--
	}
	return head, seen, act
}

// RunStats summarizes a blank-tape run.
type RunStats struct {
	Head  int
	Min   int
	Max   int
	Left  int
	Right int
	// Writes are the bytes stored on the tape, in visit order.
	Writes []int
}

// Run applies the transition limit times from a blank tape.
func Run(limit int) RunStats {
	tape := map[int]int{}
	var seen []byte
	var stats RunStats
	for i := 0; i < limit; i++ {
		var act Action
		stats.Head, seen, act = Step(tape, stats.Head, seen)
		stats.Writes = append(stats.Writes, act.Write)
		if act.Dir == 1 {
			stats.Right++
		} else {
			stats.Left++
		}
		if stats.Head < stats.Min {
			stats.Min = stats.Head
		}
		if stats.Head > stats.Max {
			stats.Max = stats.Head
		}
	}
	return stats
}

// Entropy is the Shannon entropy, in bits, of the empirical distribution
// of values.
func Entropy(values []int) float64 {
	if len(values) == 0 {
		return 0
	}
	counts := make(map[int]int, len(values))
	for _, v := range values {
		counts[v]++
	}
	n := float64(len(values))
	h := 0.0
	for _, c := range counts {
		p := float64(c) / n
		h -= p * math.Log2(p)
	}
	return h
}

func main() {
	const steps = 4096
	stats := Run(steps)
	fmt.Printf("blank tape, %d steps\n", steps)
	fmt.Printf("moves  left %d  right %d\n", stats.Left, stats.Right)
	fmt.Printf("head %d  range [%d, %d]\n", stats.Head, stats.Min, stats.Max)
	fmt.Printf("distinct bytes written %d\n", distinct(stats.Writes))
	fmt.Printf("entropy of writes %.2f bits  (one digest byte holds at most 8)\n", Entropy(stats.Writes))
	fmt.Printf("first writes:")
	tape := map[int]int{}
	var seen []byte
	head := 0
	for i := 0; i < 8; i++ {
		var act Action
		head, seen, act = Step(tape, head, seen)
		fmt.Printf(" %s", act)
	}
	fmt.Println()

	sk, err := GenerateKey(32)
	if err != nil {
		panic(err)
	}
	plain := []byte("sha256tm")
	ct := sk.Encrypt(plain)
	opened, err := sk.Decrypt(ct)
	if err != nil {
		panic(err)
	}
	fmt.Printf("mask from the published tape: private open %q, public open %q\n", opened, sk.Open(ct))
	priv, err := GenerateSig()
	if err != nil {
		panic(err)
	}
	msg := []byte("one-time")
	fmt.Printf("one-time signature verifies: %v\n", priv.Pub.Verify(msg, priv.Sign(msg)))
}

func distinct(values []int) int {
	seen := make(map[int]struct{}, len(values))
	for _, v := range values {
		seen[v] = struct{}{}
	}
	return len(seen)
}
