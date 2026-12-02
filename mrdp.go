// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"math/big"
)

// A Program is a 2-register Minsky machine, the model Jones and
// Matiyasevich used to show that every recursively enumerable set is
// exponential Diophantine. Register 0 is A and register 1 is B.
// Execution starts at instruction 0 with the requested initial registers.
type Program []Instr

// An Instr is one register-machine instruction.
// OpHalt ignores the other fields.
// OpInc increments Reg and jumps to Next.
// OpDec jumps to Zero when Reg is 0, and otherwise decrements Reg and
// jumps to Pos.
type Instr struct {
	Op   Op
	Reg  int
	Next int
	Pos  int
	Zero int
}

// Op is the opcode of an Instr.
type Op int

const (
	OpHalt Op = iota
	OpInc
	OpDec
)

func (op Op) String() string {
	switch op {
	case OpHalt:
		return "halt"
	case OpInc:
		return "inc"
	case OpDec:
		return "dec"
	default:
		return fmt.Sprintf("op(%d)", int(op))
	}
}

// A Frame is one configuration of a register machine.
type Frame struct {
	PC int
	A  int
	B  int
}

func (p Program) validate() error {
	if len(p) == 0 {
		return fmt.Errorf("empty program")
	}
	for i, ins := range p {
		switch ins.Op {
		case OpHalt:
		case OpInc:
			if ins.Reg != 0 && ins.Reg != 1 {
				return fmt.Errorf("instruction %d register %d", i, ins.Reg)
			}
			if ins.Next < 0 || ins.Next >= len(p) {
				return fmt.Errorf("instruction %d next %d", i, ins.Next)
			}
		case OpDec:
			if ins.Reg != 0 && ins.Reg != 1 {
				return fmt.Errorf("instruction %d register %d", i, ins.Reg)
			}
			if ins.Pos < 0 || ins.Pos >= len(p) || ins.Zero < 0 || ins.Zero >= len(p) {
				return fmt.Errorf("instruction %d branches %d,%d", i, ins.Pos, ins.Zero)
			}
		default:
			return fmt.Errorf("instruction %d opcode %s", i, ins.Op)
		}
	}
	return nil
}

// Run executes p from pc 0 with registers (a, b). It returns the frames
// it reached, including the halting frame. halted is false when no halt
// instruction is reached within limit steps.
func (p Program) Run(a, b, limit int) ([]Frame, bool) {
	pc, ra, rb := 0, a, b
	frames := make([]Frame, 0, limit+1)
	for step := 0; step <= limit; step++ {
		if pc < 0 || pc >= len(p) {
			return frames, false
		}
		frames = append(frames, Frame{PC: pc, A: ra, B: rb})
		ins := p[pc]
		if ins.Op == OpHalt {
			return frames, true
		}
		if step == limit {
			break
		}
		switch ins.Op {
		case OpInc:
			if ins.Reg == 0 {
				ra++
			} else {
				rb++
			}
			pc = ins.Next
		case OpDec:
			if ins.Reg == 0 {
				if ra == 0 {
					pc = ins.Zero
				} else {
					ra--
					pc = ins.Pos
				}
			} else if rb == 0 {
				pc = ins.Zero
			} else {
				rb--
				pc = ins.Pos
			}
		default:
			return frames, false
		}
	}
	return frames, false
}

// Window is the halting run padded by freezing the halted frame, when
// that run fits in times frames and both registers stay below 2^width.
func (p Program) Window(times, width int) ([]Frame, bool) {
	if times < 1 || width < 1 || width > 30 {
		return nil, false
	}
	frames, halted := p.Run(0, 0, times-1)
	if !halted || len(frames) > times {
		return nil, false
	}
	last := frames[len(frames)-1]
	if last.PC < 0 || last.PC >= len(p) || p[last.PC].Op != OpHalt {
		return nil, false
	}
	limit := 1 << width
	for _, f := range frames {
		if f.A < 0 || f.B < 0 || f.A >= limit || f.B >= limit {
			return nil, false
		}
	}
	for len(frames) < times {
		frames = append(frames, last)
	}
	return frames, true
}

// pellPair returns the n-th solution (x_n(A), y_n(A)) of
// x^2 − (A^2 − 1) y^2 = 1, with (x_0, y_0) = (1, 0) and (x_1, y_1) = (A, 1).
func pellPair(A int64, n int) (x, y int64, err error) {
	if A < 2 || n < 0 {
		return 0, 0, fmt.Errorf("pell parameters A=%d n=%d", A, n)
	}
	if n == 0 {
		return 1, 0, nil
	}
	xCur, yCur := A, int64(1)
	d, err := mulCheck(A, A)
	if err != nil {
		return 0, 0, err
	}
	d--
	for i := 1; i < n; i++ {
		// x' = A x + (A^2−1) y, y' = x + A y.
		ax, err := mulCheck(A, xCur)
		if err != nil {
			return 0, 0, err
		}
		dy, err := mulCheck(d, yCur)
		if err != nil {
			return 0, 0, err
		}
		nx, err := addCheck(ax, dy)
		if err != nil {
			return 0, 0, err
		}
		ay, err := mulCheck(A, yCur)
		if err != nil {
			return 0, 0, err
		}
		ny, err := addCheck(xCur, ay)
		if err != nil {
			return 0, 0, err
		}
		xCur, yCur = nx, ny
	}
	disc, err := mulCheck(d, yCur)
	if err != nil {
		return 0, 0, err
	}
	disc, err = mulCheck(disc, yCur)
	if err != nil {
		return 0, 0, err
	}
	xx, err := mulCheck(xCur, xCur)
	if err != nil {
		return 0, 0, err
	}
	got, err := addCheck(disc, 1)
	if err != nil || got != xx {
		return 0, 0, fmt.Errorf("pell identity failed at n=%d", n)
	}
	return xCur, yCur, nil
}

func addCheck(a, b int64) (int64, error) {
	c := a + b
	if (b > 0 && c < a) || (b < 0 && c > a) {
		return 0, fmt.Errorf("int64 overflow")
	}
	return c, nil
}

func mulCheck(a, b int64) (int64, error) {
	if a == 0 || b == 0 {
		return 0, nil
	}
	c := a * b
	if c/a != b {
		return 0, fmt.Errorf("int64 overflow")
	}
	return c, nil
}

// PellExponent builds the polynomial system for c = b^n from the paired
// Pell quotient. With u = 3(c+1)(n+1) and v above both second coordinates,
//
//	b^n = c  ⟺  c = y_{n+1}(b u+1) div y_{n+1}(u),
//
// and the seven unknowns (X, Y, F, H, q, q', r) plus three slacks are the
// cutoff form of that identity:
//
//	X^2 − ((bu+1)^2 − 1) F^2 = 1
//	Y^2 − (u^2 − 1) H^2 = 1
//	F = n+1 + b u q,   H = n+1 + (u−1) q'
//	F = c H + r,       r < H,   F < v,   H < v.
//
// The witness is the Pell solution itself. Values that do not fit in a
// machine int are rejected rather than truncated.
func PellExponent(b, n, c int) (System, Solution, error) {
	if b < 1 || n < 0 || c < 0 {
		return System{}, Solution{}, fmt.Errorf("exponent parameters b=%d n=%d c=%d", b, n, c)
	}
	u := 3 * (c + 1) * (n + 1)
	if u < 2 {
		u = 2
	}
	bu1 := int64(b)*int64(u) + 1
	if bu1 < 2 {
		return System{}, Solution{}, fmt.Errorf("pell base %d", bu1)
	}
	xNum, f, err := pellPair(bu1, n+1)
	if err != nil {
		return System{}, Solution{}, err
	}
	xDen, h, err := pellPair(int64(u), n+1)
	if err != nil {
		return System{}, Solution{}, err
	}
	if h <= 0 || f/h != int64(c) || f < 0 {
		return System{}, Solution{}, fmt.Errorf("quotient y(%d)/y(%d) = %d/%d, not %d", bu1, u, f, h, c)
	}
	r := f - int64(c)*h
	if r < 0 || r >= h {
		return System{}, Solution{}, fmt.Errorf("remainder %d is outside [0, %d)", r, h)
	}
	modNum := int64(b) * int64(u)
	if modNum == 0 || (f-int64(n+1))%modNum != 0 {
		return System{}, Solution{}, fmt.Errorf("numerator index congruence")
	}
	q := (f - int64(n+1)) / modNum
	modDen := int64(u - 1)
	if modDen == 0 || (h-int64(n+1))%modDen != 0 {
		return System{}, Solution{}, fmt.Errorf("denominator index congruence")
	}
	qp := (h - int64(n+1)) / modDen
	v := f
	if h > v {
		v = h
	}
	v++
	if !cutoffHolds(u, v) {
		return System{}, Solution{}, fmt.Errorf("cutoff v=%d is not below (2u-1)^(u-1)", v)
	}
	dNum := bu1*bu1 - 1
	dDen := int64(u)*int64(u) - 1
	for _, val := range []int64{xNum, xDen, f, h, q, qp, r, v, dNum, dDen} {
		if val < 0 || int64(int(val)) != val {
			return System{}, Solution{}, fmt.Errorf("witness value %d does not fit in int", val)
		}
	}
	// Eval multiplies D*F*F and X*X. Refuse a witness that would overflow.
	if _, err := mulCheck(xNum, xNum); err != nil {
		return System{}, Solution{}, err
	}
	df, err := mulCheck(dNum, f)
	if err != nil {
		return System{}, Solution{}, err
	}
	if _, err := mulCheck(df, f); err != nil {
		return System{}, Solution{}, err
	}
	if _, err := mulCheck(xDen, xDen); err != nil {
		return System{}, Solution{}, err
	}
	dh, err := mulCheck(dDen, h)
	if err != nil {
		return System{}, Solution{}, err
	}
	if _, err := mulCheck(dh, h); err != nil {
		return System{}, Solution{}, err
	}

	bd := &builder{}
	X := variable(bd.fresh("X", int(xNum)))
	Y := variable(bd.fresh("Y", int(xDen)))
	F := variable(bd.fresh("F", int(f)))
	H := variable(bd.fresh("H", int(h)))
	qv := variable(bd.fresh("q", int(q)))
	qpv := variable(bd.fresh("q'", int(qp)))
	rv := variable(bd.fresh("r", int(r)))
	sF := variable(bd.fresh("sF", int(v-1-f)))
	sH := variable(bd.fresh("sH", int(v-1-h)))
	sR := variable(bd.fresh("sR", int(h-1-r)))
	bd.eq("pell numerator", sub(sub(mul(X, X), mul(con(int(dNum)), mul(F, F))), con(1)))
	bd.eq("pell denominator", sub(sub(mul(Y, Y), mul(con(int(dDen)), mul(H, H))), con(1)))
	bd.eq("numerator index", sub(F, add(con(n+1), mul(con(int(modNum)), qv))))
	bd.eq("denominator index", sub(H, add(con(n+1), mul(con(int(modDen)), qpv))))
	bd.eq("quotient", sub(F, add(mul(con(c), H), rv)))
	bd.eq("F below cutoff", sub(con(int(v-1)), add(F, sF)))
	bd.eq("H below cutoff", sub(con(int(v-1)), add(H, sH)))
	bd.eq("remainder below H", sub(H, add(add(rv, sR), con(1))))
	sys, sol := bd.system()
	return sys, sol, nil
}

func cutoffHolds(u int, v int64) bool {
	if u < 2 || v < 1 {
		return false
	}
	base := big.NewInt(int64(2*u - 1))
	pow := big.NewInt(1)
	limit := big.NewInt(v)
	for i := 0; i < u-1; i++ {
		pow.Mul(pow, base)
		if pow.Cmp(limit) > 0 {
			return true
		}
	}
	return false
}

// maxExactSpins is the largest logical width SolveIsing enumerates.
const maxExactSpins = 20

type halting struct {
	pen   BitPoly
	names []string
	q     [][]int
	a     [][]int
	b     [][]int
	times int
	width int
}

// compileHalting is the bounded halting polynomial of p.
//
// Time is unrolled across `times` frames and each register across `width`
// bits, because a spin glass is finite: it can search a box, and the box
// is this bound. Inside the box the equations are the register-machine
// step relation. A zero of the penalty is a halting run from blank
// registers that fits in the box, frozen after the halt instruction.
// The variable count grows with the box. The uniform polynomial, whose
// unknown count does not, replaces the powering step by PellExponent;
// those witnesses are far larger than this box.
func (p Program) compileHalting(times, width int) (halting, error) {
	if err := p.validate(); err != nil {
		return halting{}, err
	}
	if times < 1 || width < 1 {
		return halting{}, fmt.Errorf("times %d width %d", times, width)
	}
	nbits := times * (len(p) + 2*width)
	if nbits > 64 {
		return halting{}, fmt.Errorf("%d bits", nbits)
	}
	h := halting{
		pen:   bitConst(nbits, 0),
		names: make([]string, nbits),
		q:     make([][]int, times),
		a:     make([][]int, times),
		b:     make([][]int, times),
		times: times,
		width: width,
	}
	id := 0
	for t := 0; t < times; t++ {
		h.q[t] = make([]int, len(p))
		for i := range p {
			h.q[t][i] = id
			h.names[id] = fmt.Sprintf("q_%d_%d", t, i)
			id++
		}
		h.a[t] = make([]int, width)
		h.b[t] = make([]int, width)
		for k := 0; k < width; k++ {
			h.a[t][k] = id
			h.names[id] = fmt.Sprintf("a_%d_%d", t, k)
			id++
			h.b[t][k] = id
			h.names[id] = fmt.Sprintf("b_%d_%d", t, k)
			id++
		}
	}
	n := nbits
	for t := 0; t < times; t++ {
		sum := bitConst(n, -1)
		for i := range p {
			sum = sum.Add(bitVar(n, h.q[t][i]))
		}
		h.pen = h.pen.Add(sum.Mul(sum))
	}
	h.pen = h.pen.Add(bitNot(bitVar(n, h.q[0][0])))
	for k := 0; k < width; k++ {
		h.pen = h.pen.Add(bitVar(n, h.a[0][k]))
		h.pen = h.pen.Add(bitVar(n, h.b[0][k]))
	}
	haltSum := bitConst(n, 0)
	halts := 0
	for i, ins := range p {
		if ins.Op == OpHalt {
			haltSum = haltSum.Add(bitVar(n, h.q[times-1][i]))
			halts++
		}
	}
	if halts == 0 {
		h.pen = h.pen.Add(bitConst(n, 1))
	} else {
		diff := haltSum.Add(bitConst(n, -1))
		h.pen = h.pen.Add(diff.Mul(diff))
	}
	for t := 0; t < times-1; t++ {
		for i, ins := range p {
			gate := bitVar(n, h.q[t][i])
			switch ins.Op {
			case OpHalt:
				h.pen = h.pen.Add(gate.Mul(bitNot(bitVar(n, h.q[t+1][i]))))
				h.pen = h.pen.Add(sameReg(n, gate, h.a[t], h.a[t+1]))
				h.pen = h.pen.Add(sameReg(n, gate, h.b[t], h.b[t+1]))
			case OpInc:
				h.pen = h.pen.Add(gate.Mul(bitNot(bitVar(n, h.q[t+1][ins.Next]))))
				if ins.Reg == 0 {
					h.pen = h.pen.Add(incReg(n, gate, h.a[t], h.a[t+1]))
					h.pen = h.pen.Add(sameReg(n, gate, h.b[t], h.b[t+1]))
				} else {
					h.pen = h.pen.Add(incReg(n, gate, h.b[t], h.b[t+1]))
					h.pen = h.pen.Add(sameReg(n, gate, h.a[t], h.a[t+1]))
				}
			case OpDec:
				h.pen = h.pen.Add(gate.Mul(bitNot(bitVar(n, h.q[t+1][ins.Pos]))).Mul(nonzero(n, regBits(h, t, ins.Reg))))
				h.pen = h.pen.Add(gate.Mul(bitNot(bitVar(n, h.q[t+1][ins.Zero]))).Mul(allZero(n, regBits(h, t, ins.Reg))))
				if ins.Reg == 0 {
					h.pen = h.pen.Add(decReg(n, gate, h.a[t], h.a[t+1]))
					h.pen = h.pen.Add(sameReg(n, gate, h.b[t], h.b[t+1]))
				} else {
					h.pen = h.pen.Add(decReg(n, gate, h.b[t], h.b[t+1]))
					h.pen = h.pen.Add(sameReg(n, gate, h.a[t], h.a[t+1]))
				}
			}
		}
	}
	return h, nil
}

func regBits(h halting, t, reg int) []int {
	if reg == 0 {
		return h.a[t]
	}
	return h.b[t]
}

func bitNot(x BitPoly) BitPoly {
	return bitConst(x.n, 1).Add(x.Scale(-1))
}

func xorBits(x, y BitPoly) BitPoly {
	return x.Add(y).Add(x.Mul(y).Scale(-2))
}

func sqDiff(x, y BitPoly) BitPoly {
	d := x.Add(y.Scale(-1))
	return d.Mul(d)
}

func sameReg(n int, gate BitPoly, cur, next []int) BitPoly {
	pen := bitConst(n, 0)
	for k := range cur {
		pen = pen.Add(gate.Mul(sqDiff(bitVar(n, next[k]), bitVar(n, cur[k]))))
	}
	return pen
}

func incReg(n int, gate BitPoly, cur, next []int) BitPoly {
	pen := bitConst(n, 0)
	carry := bitConst(n, 1)
	for k := range cur {
		ak := bitVar(n, cur[k])
		sum := xorBits(ak, carry)
		pen = pen.Add(gate.Mul(sqDiff(bitVar(n, next[k]), sum)))
		carry = ak.Mul(carry)
	}
	return pen.Add(gate.Mul(carry))
}

func allZero(n int, ids []int) BitPoly {
	z := bitConst(n, 1)
	for _, id := range ids {
		z = z.Mul(bitNot(bitVar(n, id)))
	}
	return z
}

func nonzero(n int, ids []int) BitPoly {
	return bitNot(allZero(n, ids))
}

// decReg forces a decrement when the register is nonzero, and leaves it
// unchanged when it is zero. The branch targets are imposed by the caller.
func decReg(n int, gate BitPoly, cur, next []int) BitPoly {
	pen := bitConst(n, 0)
	z := allZero(n, cur)
	nz := bitNot(z)
	borrow := bitConst(n, 1)
	for k := range cur {
		ak := bitVar(n, cur[k])
		sum := xorBits(ak, borrow)
		pen = pen.Add(gate.Mul(nz).Mul(sqDiff(bitVar(n, next[k]), sum)))
		pen = pen.Add(gate.Mul(z).Mul(sqDiff(bitVar(n, next[k]), ak)))
		borrow = bitNot(ak).Mul(borrow)
	}
	return pen
}

func (h halting) assignment(frames []Frame) []int {
	bits := make([]int, h.pen.n)
	for t, f := range frames {
		bits[h.q[t][f.PC]] = 1
		for k := 0; k < h.width; k++ {
			if (f.A>>uint(k))&1 == 1 {
				bits[h.a[t][k]] = 1
			}
			if (f.B>>uint(k))&1 == 1 {
				bits[h.b[t][k]] = 1
			}
		}
	}
	return bits
}

func (h halting) framesOf(bits []int) ([]Frame, error) {
	frames := make([]Frame, h.times)
	for t := 0; t < h.times; t++ {
		pc := -1
		for i := range h.q[t] {
			if bits[h.q[t][i]] == 1 {
				if pc != -1 {
					return nil, fmt.Errorf("time %d has two instructions", t)
				}
				pc = i
			}
		}
		if pc < 0 {
			return nil, fmt.Errorf("time %d has no instruction", t)
		}
		var a, b int
		for k := 0; k < h.width; k++ {
			if bits[h.a[t][k]] == 1 {
				a |= 1 << uint(k)
			}
			if bits[h.b[t][k]] == 1 {
				b |= 1 << uint(k)
			}
		}
		frames[t] = Frame{PC: pc, A: a, B: b}
	}
	return frames, nil
}

// BoundedSystem is the Diophantine form of compileHalting. Each bit is an
// unknown constrained by v(v−1) = 0, and the step penalty is one equation.
// The returned solution is the halting window when one fits, and the zero
// assignment otherwise.
func (p Program) BoundedSystem(times, width int) (System, Solution, error) {
	h, err := p.compileHalting(times, width)
	if err != nil {
		return System{}, Solution{}, err
	}
	frames, ok := p.Window(times, width)
	var solBits []int
	if ok {
		solBits = h.assignment(frames)
	} else {
		solBits = make([]int, h.pen.n)
	}
	b := &builder{}
	vars := make([]Var, h.pen.n)
	for i, name := range h.names {
		vars[i] = b.fresh(name, solBits[i])
	}
	for i, v := range vars {
		bp := variable(v)
		b.eq(h.names[i]+" is a bit", mul(bp, sub(bp, con(1))))
	}
	b.eq("halting run", h.pen.asPoly(vars))
	sys, sol := b.system()
	return sys, sol, nil
}

// SolveIsing searches the Ising glass of the bounded halting polynomial.
// A ground energy of 0 is a halting run inside the box. A positive ground
// energy means the box contains no halting run; it does not decide the
// machine, because a longer run would be a larger glass.
func (p Program) SolveIsing(times, width int) ([]Frame, int64, error) {
	h, err := p.compileHalting(times, width)
	if err != nil {
		return nil, 0, err
	}
	if h.pen.n > maxExactSpins {
		return nil, 0, fmt.Errorf("%d logical spins exceeds the exact search bound of %d", h.pen.n, maxExactSpins)
	}
	g, err := h.pen.Glass()
	if err != nil {
		return nil, 0, err
	}
	bits, energy, err := g.Solve(maxExactSpins)
	if err != nil {
		return nil, 0, err
	}
	if energy != 0 {
		return nil, energy, fmt.Errorf("no halting run in the box: ground energy %d", energy)
	}
	if got := h.pen.EvalBits(bits); got != 0 {
		return nil, energy, fmt.Errorf("glass energy 0 but penalty evaluates to %d", got)
	}
	frames, err := h.framesOf(bits)
	if err != nil {
		return nil, energy, err
	}
	return frames, energy, nil
}
