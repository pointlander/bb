// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"strings"
)

// A Trans is one quintuple transition of a 2-symbol Turing machine.
// Dir is 0 for left and 1 for right. Next is a running state 0, 1, …
// or the halt state. Defined is false for a transition the blank-tape
// run never uses (written "---" in the standard text format).
type Trans struct {
	Write   int
	Dir     int
	Next    int
	Defined bool
}

// A Machine is an N-state, 2-symbol Turing machine. Running states are
// 0 .. N-1, written A, B, C, … in the standard text. The halt state is
// N, written Z. It is not one of the running states.
type Machine struct {
	N int
	T [][2]Trans
}

// String renders m in the bbchallenge text format.
func (m Machine) String() string {
	var b strings.Builder
	for st := 0; st < m.N; st++ {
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
			b.WriteByte(stateLetter(tr.Next, m.N))
		}
	}
	return b.String()
}

func stateLetter(next, states int) byte {
	if next == states {
		return 'Z'
	}
	return byte('A' + next)
}

// Parse reads a bbchallenge transition string. "1RB1LB_1LA1RZ" is the
// 2-state shift champion. "1RB1RZ_1LB0RC_1LC1LA" is the 3-state one.
func Parse(s string) (Machine, error) {
	parts := strings.Split(s, "_")
	if len(parts) == 0 || parts[0] == "" {
		return Machine{}, fmt.Errorf("parse %q: want at least one state", s)
	}
	m := Machine{N: len(parts), T: make([][2]Trans, len(parts))}
	for st, p := range parts {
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
			next, err := parseState(ch[2], m.N)
			if err != nil {
				return Machine{}, fmt.Errorf("parse %q: %w", s, err)
			}
			m.T[st][sym] = Trans{Write: int(ch[0] - '0'), Dir: dir, Next: next, Defined: true}
		}
	}
	return m, nil
}

func parseState(ch byte, states int) (int, error) {
	if ch == 'Z' || ch == 'H' {
		return states, nil
	}
	if ch >= 'A' && ch < 'A'+byte(states) {
		return int(ch - 'A'), nil
	}
	return 0, fmt.Errorf("bad state %q", string(ch))
}

// MustParse parses s or panics. It is for known-good machine strings.
func MustParse(s string) Machine {
	m, err := Parse(s)
	if err != nil {
		panic(err)
	}
	return m
}

// machineCount is the number of total N-state 2-symbol machines.
// Each of the 2N transitions has 2 writes, 2 directions, and N+1 next
// states (the running states, or halt), so there are (4(N+1))^(2N)
// machines. A halting transition still writes and moves, and that step
// counts. N=2 is 12^4 = 20736. N=3 is 16^6 = 16777216.
func machineCount(states int) (int, error) {
	if states < 1 || states > 6 {
		return 0, fmt.Errorf("%d states", states)
	}
	slots := states * 2
	radix := 4 * (states + 1)
	n := 1
	for i := 0; i < slots; i++ {
		if n > (int(^uint(0)>>1))/radix {
			return 0, fmt.Errorf("%d states do not fit in an int", states)
		}
		n *= radix
	}
	return n, nil
}

// EachMachine visits every total `states`-state 2-symbol machine.
// The machine passed to visit is not retained: its transition slice is
// reused after visit returns. A non-nil error from visit stops the walk.
// The returned count includes the machine that failed.
func EachMachine(states int, visit func(Machine) error) (int, error) {
	total, err := machineCount(states)
	if err != nil {
		return 0, err
	}
	n, err := eachMachineRange(states, 0, total, visit)
	if err != nil {
		return n, err
	}
	if n != total {
		panic("enumeration size")
	}
	return n, nil
}

// eachMachineRange visits machines whose mixed-radix index lies in [lo, hi).
func eachMachineRange(states, lo, hi int, visit func(Machine) error) (int, error) {
	if lo < 0 || hi < lo {
		return 0, fmt.Errorf("machine range %d:%d", lo, hi)
	}
	slots := states * 2
	radix := 4 * (states + 1)
	cur := make([]Trans, slots)
	m := Machine{N: states, T: make([][2]Trans, states)}
	var n int
	for index := lo; index < hi; index++ {
		x := index
		for i := 0; i < slots; i++ {
			c := x % radix
			x /= radix
			next := c / 4
			rest := c % 4
			cur[i] = Trans{Write: rest % 2, Dir: rest / 2, Next: next, Defined: true}
		}
		for s := 0; s < states; s++ {
			m.T[s][0] = cur[s*2]
			m.T[s][1] = cur[s*2+1]
		}
		n++
		if err := visit(m); err != nil {
			return n, err
		}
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
// returned snap then has Q == N and must not be stepped again.
func (m Machine) Step(s Snap) (Snap, error) {
	if s.Q < 0 || s.Q >= m.N {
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
