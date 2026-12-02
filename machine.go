// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"strings"
)

// A Trans is one quintuple transition of a 2-symbol Turing machine.
// Dir is 0 for left and 1 for right. Next is 0 for A, 1 for B, and 2
// for halt. Defined is false for a transition the blank-tape run never
// uses (written "---" in the standard text format).
type Trans struct {
	Write   int
	Dir     int
	Next    int
	Defined bool
}

// A Machine is a 2-state, 2-symbol Turing machine. State 0 is A and
// state 1 is B. The halt state is not one of the two states.
type Machine struct {
	T [2][2]Trans
}

// String renders m in the bbchallenge text format.
func (m Machine) String() string {
	var b strings.Builder
	for st := 0; st < 2; st++ {
		if st > 0 {
			b.WriteByte('_')
		}
		for sym := 0; sym < 2; sym++ {
			tr := m.T[st][sym]
			if !tr.Defined {
				b.WriteString("---")
				continue
			}
			b.WriteByte(byte('0' + tr.Write))
			if tr.Dir == 0 {
				b.WriteByte('L')
			} else {
				b.WriteByte('R')
			}
			switch tr.Next {
			case 0:
				b.WriteByte('A')
			case 1:
				b.WriteByte('B')
			default:
				b.WriteByte('Z')
			}
		}
	}
	return b.String()
}

// Parse reads a bbchallenge transition string such as "1RB1LB_1LA1RZ".
func Parse(s string) (Machine, error) {
	parts := strings.Split(s, "_")
	if len(parts) != 2 {
		return Machine{}, fmt.Errorf("parse %q: want two states", s)
	}
	var m Machine
	for st := 0; st < 2; st++ {
		p := parts[st]
		if len(p) != 6 {
			return Machine{}, fmt.Errorf("parse %q: state %d has length %d", s, st, len(p))
		}
		for sym := 0; sym < 2; sym++ {
			ch := p[sym*3 : sym*3+3]
			if ch == "---" {
				continue
			}
			if ch[0] != '0' && ch[0] != '1' {
				return Machine{}, fmt.Errorf("parse %q: bad write %q", s, ch)
			}
			var dir int
			switch ch[1] {
			case 'L':
				dir = 0
			case 'R':
				dir = 1
			default:
				return Machine{}, fmt.Errorf("parse %q: bad direction %q", s, ch)
			}
			var next int
			switch ch[2] {
			case 'A':
				next = 0
			case 'B':
				next = 1
			case 'Z', 'H':
				next = 2
			default:
				return Machine{}, fmt.Errorf("parse %q: bad state %q", s, ch)
			}
			m.T[st][sym] = Trans{Write: int(ch[0] - '0'), Dir: dir, Next: next, Defined: true}
		}
	}
	return m, nil
}

// MustParse parses s or panics. It is for known-good machine strings.
func MustParse(s string) Machine {
	m, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return m
}

// EachMachine visits every total 2-state 2-symbol machine.
// Each of the four transitions has 2 writes, 2 directions, and 3 next
// states (A, B, or halt), so there are 12^4 = 20736 machines. This is
// Radó's set: a halting transition still writes and moves, and that
// step counts.
//
// The machine passed to visit is not retained. A non-nil error from
// visit stops the walk. The returned count includes the machine that
// failed.
func EachMachine(visit func(Machine) error) (int, error) {
	const choices = 12
	var n int
	var err error
	var cur [4]Trans
	var rec func(int)
	rec = func(i int) {
		if err != nil {
			return
		}
		if i == 4 {
			var m Machine
			m.T[0][0] = cur[0]
			m.T[0][1] = cur[1]
			m.T[1][0] = cur[2]
			m.T[1][1] = cur[3]
			n++
			err = visit(m)
			return
		}
		for next := 0; next <= 2; next++ {
			for d := 0; d <= 1; d++ {
				for w := 0; w <= 1; w++ {
					cur[i] = Trans{Write: w, Dir: d, Next: next, Defined: true}
					rec(i + 1)
				}
			}
		}
	}
	rec(0)
	if err != nil {
		return n, err
	}
	if n != choices*choices*choices*choices {
		panic("enumeration size")
	}
	return n, nil
}

// A Snap is one configuration, as three natural numbers and a head
// position in Z.
//
// L is the tape strictly left of the head, least-significant bit
// closest to the head. R is the tape at the head and to its right,
// least-significant bit under the head. The scanned symbol is R mod 2.
// H is the absolute head position. The start configuration is
// (Q, H, L, R) = (0, 0, 0, 0).
type Snap struct {
	Q int
	H int
	L int
	R int
}

// ErrUndefined is returned when a partial machine reads a "---" transition.
var ErrUndefined = fmt.Errorf("undefined transition")

// ErrOverflow is returned when a half-tape no longer fits in an int.
var ErrOverflow = fmt.Errorf("tape overflow")

// Step applies one transition. The halting transition is applied; the
// returned snap then has Q == 2 and must not be stepped again.
func (m Machine) Step(s Snap) (Snap, error) {
	if s.Q != 0 && s.Q != 1 {
		return Snap{}, fmt.Errorf("step from state %d", s.Q)
	}
	if s.L < 0 || s.R < 0 {
		return Snap{}, ErrOverflow
	}
	sym := s.R & 1
	rest := s.R >> 1
	tr := m.T[s.Q][sym]
	if !tr.Defined {
		return Snap{}, ErrUndefined
	}
	bit := s.L & 1
	lrest := s.L >> 1
	const maxInt = int(^uint(0) >> 1)
	var nL, nR, nH int
	if tr.Dir == 1 {
		if s.L > maxInt/2 {
			return Snap{}, ErrOverflow
		}
		nL = s.L*2 + tr.Write
		nR = rest
		nH = s.H + 1
	} else {
		if rest > maxInt/2 {
			return Snap{}, ErrOverflow
		}
		nL = lrest
		nR = rest*4 + tr.Write*2 + bit
		nH = s.H - 1
	}
	return Snap{Q: tr.Next, H: nH, L: nL, R: nR}, nil
}

// Popcount is the number of 1-bits in a natural number.
func Popcount(x int) int {
	n := 0
	for x > 0 {
		n += x & 1
		x >>= 1
	}
	return n
}

// Ones is the number of 1 symbols on the tape of s.
func (s Snap) Ones() int {
	return Popcount(s.L) + Popcount(s.R)
}
