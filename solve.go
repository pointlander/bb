// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"math/big"
)

// Kind classifies the Diophantine certificate found for a machine.
type Kind int

const (
	// KindHalt: the halting system of this exact length has a solution,
	// and the machine has not halted at any earlier step.
	KindHalt Kind = iota
	// KindCycler: a full configuration repeats, so the run is periodic.
	KindCycler
	// KindRight: two right-record configurations satisfy the translated
	// cycler equations for a rightward shift.
	KindRight
	// KindLeft: two left-record configurations satisfy the translated
	// cycler equations for a leftward shift.
	KindLeft
	// KindNoHalt: every transition is defined and none of them enters
	// the halt state, so no run can halt.
	KindNoHalt
	// KindClosed: a finite closed set of local windows contains the
	// blank tape, is closed under the transition, and never halts.
	KindClosed
	// KindBounce: the blank tape reaches a single block of ones with
	// the head on the adjacent blank, and every later phase returns
	// to that shape with a strictly longer block.
	KindBounce
	// KindUndecided: no certificate appeared inside the step bound.
	KindUndecided
	// KindUndefined: a partial machine reached a "---" transition.
	KindUndefined
	// KindOverflow: a half-tape outgrew a machine int.
	KindOverflow
)

func (k Kind) String() string {
	switch k {
	case KindHalt:
		return "halt"
	case KindCycler:
		return "cycler"
	case KindRight:
		return "translated-right"
	case KindLeft:
		return "translated-left"
	case KindNoHalt:
		return "no-halt-transition"
	case KindClosed:
		return "closed"
	case KindBounce:
		return "bounce"
	case KindUndecided:
		return "undecided"
	case KindUndefined:
		return "undefined"
	case KindOverflow:
		return "overflow"
	default:
		return "unknown"
	}
}

// A Witness is an integer solution of the Diophantine system that
// decides one machine, together with the data needed to rebuild that
// system.
//
// Snaps[0] is the blank-tape start. Snaps[t] is the configuration at
// the beginning of step t, except that the last snap of a halting
// witness is the configuration after the halting transition.
type Witness struct {
	M      Machine
	Kind   Kind
	Snaps  []Snap
	T0     int
	T1     int
	Lrad   int
	Ones   int
	Closed *Closed
	Blocks *blockSet
	Bounce *bounceSet
}

// Steps is the number of transitions in a halting witness.
func (w Witness) Steps() int {
	if w.Kind != KindHalt {
		return 0
	}
	return len(w.Snaps) - 1
}

// Solve searches for a Diophantine certificate for m.
//
// The blank-tape run is the unique natural-number solution of the step
// equations, so it is obtained by successive elimination: each block of
// equations is linear in the next configuration once the scanned symbol
// (the unique {0,1} root of s(s-1) = 0 compatible with R = 2u + s) is
// fixed. Halt, cycler, and translated-cycler conditions are polynomial
// equations on that solution. The first certificate found is returned.
func Solve(m Machine, limit int) Witness {
	if w, ok := decideByIsing(m); ok {
		return w
	}
	return solveTrace(m, limit)
}

// solveTrace searches for a Diophantine certificate by stepping m.
func solveTrace(m Machine, limit int) Witness {
	if noHaltTransition(m) {
		return Witness{M: m, Kind: KindNoHalt}
	}
	snaps := []Snap{{Q: 0, H: 0, L: 0, R: 0}}
	seen := map[[4]int]int{{0, 0, 0, 0}: 0}
	rightRec := []int{0}
	leftRec := []int{0}
	maxH, minH := 0, 0

	for t := 0; t < limit; t++ {
		next, err := m.Step(snaps[t])
		if err == ErrUndefined {
			return Witness{M: m, Kind: KindUndefined, Snaps: snaps}
		}
		if err == ErrOverflow {
			return Witness{M: m, Kind: KindOverflow, Snaps: snaps}
		}
		if err != nil {
			return Witness{M: m, Kind: KindUndecided, Snaps: snaps}
		}
		snaps = append(snaps, next)
		if next.Q == m.N {
			return Witness{M: m, Kind: KindHalt, Snaps: snaps, Ones: next.Ones()}
		}
		key := [4]int{next.Q, next.H, next.L, next.R}
		if t0, ok := seen[key]; ok {
			return Witness{M: m, Kind: KindCycler, Snaps: snaps, T0: t0, T1: t + 1}
		}
		seen[key] = t + 1

		if next.H > maxH {
			if w, ok := matchRight(m, snaps, rightRec, t+1); ok {
				return w
			}
			maxH = next.H
			rightRec = append(rightRec, t+1)
		} else if next.H < minH {
			if w, ok := matchLeft(m, snaps, leftRec, t+1); ok {
				return w
			}
			minH = next.H
			leftRec = append(leftRec, t+1)
		}
	}
	if w, ok := solveClosed(m); ok {
		return w
	}
	if bs, ok := solveBlock(m); ok {
		return Witness{M: m, Kind: KindClosed, Blocks: &bs}
	}
	if bw, snapsB, ok := solveBounce(m); ok {
		return Witness{M: m, Kind: KindBounce, Snaps: snapsB, Bounce: &bw}
	}
	return Witness{M: m, Kind: KindUndecided, Snaps: snaps}
}

// matchRight looks for a translated-cycler certificate ending at the
// new right record t1.
//
// Theorem. Let t0 < t1 be times at which the head is strictly farther
// right than at every earlier time, with the same state, and let
// Lrad be large enough that the head stays inside [h(t0)-Lrad, h(t1)]
// throughout [t0, t1]. Suppose the Lrad cells immediately left of the
// head, and the blank cell under the head, agree at t0 and at t1.
// Then the run from t1 is the run from t0 shifted right by
// h(t1)-h(t0), repeated forever, and the machine never halts.
//
// Proof sketch. At a right record every cell at or right of the head is
// still blank, because the head moves by one cell and has never been
// there. The two windows therefore agree, and the tape ahead of each
// record is blank. While replaying the interval the head stays inside
// the shifted window, reads the same symbols, and writes the same
// symbols. By induction the shifted copy repeats for every later period.
func matchRight(m Machine, snaps []Snap, recs []int, t1 int) (Witness, bool) {
	s1 := snaps[t1]
	if s1.R != 0 {
		return Witness{}, false
	}
	for _, t0 := range recs {
		s0 := snaps[t0]
		if s0.Q != s1.Q || s0.R != 0 || !(s1.H > s0.H) {
			continue
		}
		minH := s0.H
		for t := t0; t <= t1; t++ {
			if snaps[t].H < minH {
				minH = snaps[t].H
			}
		}
		lrad := s0.H - minH
		if lowBits(s0.L, lrad) != lowBits(s1.L, lrad) {
			continue
		}
		if !replayRight(m, snaps, t0, t1, lrad) {
			continue
		}
		return Witness{M: m, Kind: KindRight, Snaps: append([]Snap(nil), snaps...), T0: t0, T1: t1, Lrad: lrad}, true
	}
	return Witness{}, false
}

// matchLeft is the left-moving mirror of matchRight. At a left record
// the half-tape L is 0, and the agreeing window is the low Lrad+1 bits
// of R (the head cell and the Lrad cells to its right).
func matchLeft(m Machine, snaps []Snap, recs []int, t1 int) (Witness, bool) {
	s1 := snaps[t1]
	if s1.L != 0 {
		return Witness{}, false
	}
	for _, t0 := range recs {
		s0 := snaps[t0]
		if s0.Q != s1.Q || s0.L != 0 || !(s1.H < s0.H) {
			continue
		}
		maxH := s0.H
		for t := t0; t <= t1; t++ {
			if snaps[t].H > maxH {
				maxH = snaps[t].H
			}
		}
		lrad := maxH - s0.H
		mod := lrad + 1
		if lowBits(s0.R, mod) != lowBits(s1.R, mod) {
			continue
		}
		if !replayLeft(m, snaps, t0, t1, lrad) {
			continue
		}
		return Witness{M: m, Kind: KindLeft, Snaps: append([]Snap(nil), snaps...), T0: t0, T1: t1, Lrad: lrad}, true
	}
	return Witness{}, false
}

// replayRight checks that one further period follows the source period
// shifted by δ. A window that merely matched by accident, but did not
// determine the reads, fails here.
func replayRight(m Machine, snaps []Snap, t0, t1, lrad int) bool {
	δ := snaps[t1].H - snaps[t0].H
	Δ := t1 - t0
	if δ <= 0 || Δ <= 0 {
		return false
	}
	for t := 0; t < t0; t++ {
		if snaps[t].H >= snaps[t0].H {
			return false
		}
	}
	for t := 0; t < t1; t++ {
		if snaps[t].H >= snaps[t1].H {
			return false
		}
	}
	for t := t0; t <= t1; t++ {
		if snaps[t].Q >= m.N || snaps[t].H < snaps[t0].H-lrad || snaps[t].H > snaps[t1].H {
			return false
		}
	}
	s := snaps[t1]
	for j := 0; j < Δ; j++ {
		src := snaps[t0+j]
		if s.Q != src.Q || s.H != src.H+δ || s.R&1 != src.R&1 {
			return false
		}
		ns, err := m.Step(s)
		if err != nil || ns.Q == m.N {
			return false
		}
		s = ns
	}
	return s.Q == snaps[t0].Q && s.H == snaps[t0].H+2*δ && s.R == 0 && lowBits(s.L, lrad) == lowBits(snaps[t0].L, lrad)
}

// replayLeft is the left-moving mirror of replayRight.
func replayLeft(m Machine, snaps []Snap, t0, t1, lrad int) bool {
	δ := snaps[t1].H - snaps[t0].H
	Δ := t1 - t0
	if δ >= 0 || Δ <= 0 {
		return false
	}
	for t := 0; t < t0; t++ {
		if snaps[t].H <= snaps[t0].H {
			return false
		}
	}
	for t := 0; t < t1; t++ {
		if snaps[t].H <= snaps[t1].H {
			return false
		}
	}
	for t := t0; t <= t1; t++ {
		if snaps[t].Q >= m.N || snaps[t].H > snaps[t0].H+lrad || snaps[t].H < snaps[t1].H {
			return false
		}
	}
	s := snaps[t1]
	for j := 0; j < Δ; j++ {
		src := snaps[t0+j]
		if s.Q != src.Q || s.H != src.H+δ || s.R&1 != src.R&1 {
			return false
		}
		ns, err := m.Step(s)
		if err != nil || ns.Q == m.N {
			return false
		}
		s = ns
	}
	mod := lrad + 1
	return s.Q == snaps[t0].Q && s.H == snaps[t0].H+2*δ && s.L == 0 && lowBits(s.R, mod) == lowBits(snaps[t0].R, mod)
}

func lowBits(x, n int) int {
	if n <= 0 {
		return 0
	}
	if n >= 62 {
		return x
	}
	return x & ((1 << uint(n)) - 1)
}

// noHaltTransition reports whether every instruction is defined and
// none of them enters the halt state. Such a machine has no halting
// computation at all.
func noHaltTransition(m Machine) bool {
	for st := 0; st < m.N; st++ {
		for sym := 0; sym < 2; sym++ {
			tr := m.T[st][sym]
			if !tr.Defined || tr.Next == m.N {
				return false
			}
		}
	}
	return true
}

// System builds the Diophantine system of which w is a solution, and
// returns that solution. Every unknown is a natural number.
//
// Head positions are shifted by a margin of T = len(Snaps)-1, so the
// integer head H_abs satisfies H = H_abs + T ≥ 0. The shift cancels in
// every difference, so the record inequalities are unchanged.
func (w Witness) System() (System, Solution) {
	return w.build(false).system()
}

// Check evaluates each equation of w as it is built and discards the
// polynomial. The solution vector is kept until the check returns,
// because a later equation indexes unknowns created earlier.
func (w Witness) Check() (equations, unknowns int, err error) {
	b := w.build(true)
	if b.fail != "" {
		return 0, 0, fmt.Errorf("%s", b.fail)
	}
	return b.checked, len(b.names), nil
}

func (w Witness) build(stream bool) *builder {
	if w.Kind == KindNoHalt {
		return noHaltBuilder(w.M, stream)
	}
	if w.Kind == KindClosed {
		b := &builder{stream: stream}
		if w.Blocks != nil {
			emitBlock(b, w)
		} else {
			emitClosed(b, w)
		}
		return b
	}
	if w.Kind == KindBounce {
		b := &builder{stream: stream}
		emitBounce(b, w)
		return b
	}
	b := &builder{stream: stream}
	T := len(w.Snaps) - 1
	margin := T
	q := make([]Var, T+1)
	h := make([]Var, T+1)
	l := make([]Var, T+1)
	r := make([]Var, T+1)

	for t := 0; t <= T; t++ {
		s := w.Snaps[t]
		q[t] = b.fresh(fmt.Sprintf("q_%d", t), s.Q)
		h[t] = b.fresh(fmt.Sprintf("h_%d", t), s.H+margin)
		l[t] = b.fresh(fmt.Sprintf("L_%d", t), s.L)
		r[t] = b.fresh(fmt.Sprintf("R_%d", t), s.R)
	}

	// Start on the blank tape, in state A, head at the margin.
	b.eq("start state", sub(variable(q[0]), con(0)))
	b.eq("start left tape", sub(variable(l[0]), con(0)))
	b.eq("start right tape", sub(variable(r[0]), con(0)))
	b.eq("start head", sub(variable(h[0]), con(margin)))

	for t := 0; t < T; t++ {
		emitStep(b, w.M, t, w.Snaps[t], q[t], l[t], r[t], h[t], q[t+1], l[t+1], r[t+1], h[t+1])
	}

	switch w.Kind {
	case KindHalt:
		// Running states are {0, ..., N-1}; the last configuration is halt.
		for t := 0; t < T; t++ {
			b.eq(fmt.Sprintf("not halted before step %d", t+1), inStates(q[t], w.M.N-1))
		}
		b.eq("halt state", sub(variable(q[T]), con(w.M.N)))
		emitOnes(b, w.Snaps[T], l[T], r[T], T, w.Ones)
	case KindCycler:
		for t := 0; t <= T; t++ {
			b.eq(fmt.Sprintf("still running at %d", t), inStates(q[t], w.M.N-1))
		}
		b.eq("cycler state", sub(variable(q[w.T0]), variable(q[w.T1])))
		b.eq("cycler head", sub(variable(h[w.T0]), variable(h[w.T1])))
		b.eq("cycler left tape", sub(variable(l[w.T0]), variable(l[w.T1])))
		b.eq("cycler right tape", sub(variable(r[w.T0]), variable(r[w.T1])))
	case KindRight:
		emitRunning(b, q, w.M.N, T)
		emitRightCert(b, w, q, h, l, r)
	case KindLeft:
		emitRunning(b, q, w.M.N, T)
		emitLeftCert(b, w, q, h, l, r)
	default:
		panic(fmt.Sprintf("no Diophantine system for kind %s", w.Kind))
	}
	return b
}

func emitRunning(b *builder, q []Var, states, T int) {
	for t := 0; t <= T; t++ {
		b.eq(fmt.Sprintf("still running at %d", t), inStates(q[t], states-1))
	}
}

// inStates is ∏_{k=0}^{max} (q-k). It is zero exactly on {0, ..., max}.
func inStates(q Var, max int) Poly {
	p := con(1)
	qp := variable(q)
	for k := 0; k <= max; k++ {
		p = mul(p, sub(qp, con(k)))
	}
	return p
}

// emitStep writes the polynomial block for one transition.
//
// Symbol and the bit shifted off the left half-tape are the unique
// natural solutions of
//
//	R = 2 u + s, s(s-1) = 0
//	L = 2 v + b, b(b-1) = 0.
//
// Write, direction, and next state are the multilinear interpolations
// of the four table entries at (q, s). With d in {0,1},
//
//	L' = d (2 L + w) + (1-d) v
//	R' = d u + (1-d) (4 u + 2 w + b)
//	h' = h + 2 d - 1
//	q' = n.
func emitStep(b *builder, m Machine, t int, s Snap, q, l, r, h, q2, l2, r2, h2 Var) {
	sym := s.R & 1
	rest := s.R >> 1
	bit := s.L & 1
	lrest := s.L >> 1
	tr := m.T[s.Q][sym]

	sv := b.fresh(fmt.Sprintf("s_%d", t), sym)
	uv := b.fresh(fmt.Sprintf("u_%d", t), rest)
	bv := b.fresh(fmt.Sprintf("b_%d", t), bit)
	vv := b.fresh(fmt.Sprintf("v_%d", t), lrest)
	wv := b.fresh(fmt.Sprintf("w_%d", t), tr.Write)
	dv := b.fresh(fmt.Sprintf("d_%d", t), tr.Dir)
	nv := b.fresh(fmt.Sprintf("n_%d", t), tr.Next)

	sP := variable(sv)
	bP := variable(bv)
	dP := variable(dv)
	wP := variable(wv)
	nP := variable(nv)
	b.eq(fmt.Sprintf("symbol bit %d", t), mul(sP, sub(sP, con(1))))
	b.eq(fmt.Sprintf("left bit %d", t), mul(bP, sub(bP, con(1))))
	b.eq(fmt.Sprintf("direction bit %d", t), mul(dP, sub(dP, con(1))))
	b.eq(fmt.Sprintf("write bit %d", t), mul(wP, sub(wP, con(1))))
	b.eq(fmt.Sprintf("next state %d in {0,...,%d}", t, m.N), inStates(nv, m.N))
	b.eq(fmt.Sprintf("split right tape %d", t), sub(variable(r), add(mul(con(2), variable(uv)), sP)))
	b.eq(fmt.Sprintf("split left tape %d", t), sub(variable(l), add(mul(con(2), variable(vv)), bP)))

	scale, wPoly, dPoly, nPoly := transitionPolys(m, q, sv)
	b.eq(fmt.Sprintf("write from table %d", t), sub(mul(con(scale), wP), wPoly))
	b.eq(fmt.Sprintf("direction from table %d", t), sub(mul(con(scale), dP), dPoly))
	b.eq(fmt.Sprintf("next from table %d", t), sub(mul(con(scale), nP), nPoly))

	// L' = d (2 L + w) + (1-d) v
	twoLplusW := add(mul(con(2), variable(l)), wP)
	leftNext := add(mul(dP, twoLplusW), mul(sub(con(1), dP), variable(vv)))
	b.eq(fmt.Sprintf("next left tape %d", t), sub(variable(l2), leftNext))

	// R' = d u + (1-d) (4 u + 2 w + b)
	pushed := add(add(mul(con(4), variable(uv)), mul(con(2), wP)), bP)
	rightNext := add(mul(dP, variable(uv)), mul(sub(con(1), dP), pushed))
	b.eq(fmt.Sprintf("next right tape %d", t), sub(variable(r2), rightNext))

	// h' = h + 2 d - 1
	hNext := sub(add(variable(h), mul(con(2), dP)), con(1))
	b.eq(fmt.Sprintf("next head %d", t), sub(variable(h2), hNext))
	b.eq(fmt.Sprintf("next state value %d", t), sub(variable(q2), nP))
}

// transitionPolys interpolates the transition table at state q and
// symbol s. On a step that is actually taken, q is in {0, ..., N-1}
// and s is in {0,1}. The returned polynomials are the Lagrange
// interpolants multiplied by scale, so scale*table = polynomial there.
// For two states the denominators are ±1 and scale is 1, which is the
// bilinear selector (1-q), q.
func transitionPolys(m Machine, q, s Var) (scale int, write, dir, next Poly) {
	qP := variable(q)
	sP := variable(s)
	oneMinusS := sub(con(1), sP)
	scale = lagrangeScale(m.N)
	basis := make([]Poly, m.N)
	for i := 0; i < m.N; i++ {
		den := 1
		prod := con(1)
		for j := 0; j < m.N; j++ {
			if i == j {
				continue
			}
			den *= i - j
			prod = mul(prod, sub(qP, con(j)))
		}
		basis[i] = mul(con(scale/den), prod)
	}
	for st := 0; st < m.N; st++ {
		for sym := 0; sym < 2; sym++ {
			tr := m.T[st][sym]
			// An unused partial transition is never selected on the
			// certified run. Give it a defined polynomial value so the
			// interpolation is total; the selector is zero on the solution.
			w, d, n := 0, 0, 0
			if tr.Defined {
				w, d, n = tr.Write, tr.Dir, tr.Next
			}
			sel := basis[st]
			if sym == 0 {
				sel = mul(sel, oneMinusS)
			} else {
				sel = mul(sel, sP)
			}
			write = add(write, mul(con(w), sel))
			dir = add(dir, mul(con(d), sel))
			next = add(next, mul(con(n), sel))
		}
	}
	return scale, write, dir, next
}

// lagrangeScale is the least common multiple of the absolute Lagrange
// denominators for states 0, ..., n-1. It clears every division.
func lagrangeScale(n int) int {
	scale := 1
	for i := 0; i < n; i++ {
		den := 1
		for j := 0; j < n; j++ {
			if i != j {
				den *= i - j
			}
		}
		if den < 0 {
			den = -den
		}
		scale = lcm(scale, den)
	}
	return scale
}

func lcm(a, b int) int {
	if a == 0 || b == 0 {
		return 0
	}
	return a / gcd(a, b) * b
}

func gcd(a, b int) int {
	if a < 0 {
		a = -a
	}
	if b < 0 {
		b = -b
	}
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// noHaltBuilder builds the system for a machine whose transitions all
// stay in the running states. A halting step would need a transition
// into state N, and each equation ∏_{k=0}^{N-1} (n-k) = 0 rules that out.
func noHaltBuilder(m Machine, stream bool) *builder {
	b := &builder{stream: stream}
	for st := 0; st < m.N; st++ {
		for sym := 0; sym < 2; sym++ {
			tr := m.T[st][sym]
			nv := b.fresh(fmt.Sprintf("n_%d%d", st, sym), tr.Next)
			b.eq(fmt.Sprintf("transition %d%d next state", st, sym), sub(variable(nv), con(tr.Next)))
			b.eq(fmt.Sprintf("transition %d%d does not halt", st, sym), inStates(nv, m.N-1))
		}
	}
	return b
}

// emitOnes forces the named ones-count to be the number of 1-bits on
// the final tape. After T steps the head and every written cell lie in
// [-T, T], so each half-tape fits in 2T+1 bits:
//
//	L = Σ bit_i 2^i, bit_i(bit_i-1) = 0
//	ones = Σ bits of L and of R.
//
// The powers of two in that expansion are int coefficients. Past 60 bits
// the expansion uses the bits of the final half-tapes, which still sum
// to those integers. CheckHaltWitness counts the same width.
func emitOnes(b *builder, final Snap, l, r Var, steps, ones int) {
	bits := onesWidth(bitWidth(final.L), bitWidth(final.R), steps)
	lBits := emitBits(b, "ell", l, final.L, bits)
	rBits := emitBits(b, "rho", r, final.R, bits)
	sum := con(0)
	for _, v := range lBits {
		sum = add(sum, variable(v))
	}
	for _, v := range rBits {
		sum = add(sum, variable(v))
	}
	ov := b.fresh("ones", ones)
	b.eq("ones count", sub(variable(ov), sum))
}

// onesWidth is the bit length of the final-tape expansion. A run of T
// steps fits in 2T+1 bits. When that bound passes 60, the powers of two
// no longer fit in an int coefficient, and the width is the larger
// bit length of the two final half-tapes.
func onesWidth(lBits, rBits, steps int) int {
	bound := 2*steps + 1
	if bound <= 60 {
		return bound
	}
	if lBits > rBits {
		return lBits
	}
	return rBits
}

func bitWidth(v int) int {
	n := 0
	for v > 0 {
		v >>= 1
		n++
	}
	return n
}

// CheckHaltWitness substitutes the blank-tape run into the halting
// Diophantine system, one equation at a time. Half-tapes are unbounded
// integers, so a run whose half-tapes overflow Snap still has a witness.
//
// The equations are the KindHalt system: a blank start, one transition
// block per step, halt in the last state, and the ones count as a bit
// expansion of the final tape. Each block determines the next
// configuration, which is how Solve obtains the run. The returned
// counts match Witness.Check when the half-tapes fit in a machine int.
func CheckHaltWitness(m Machine, limit int) (steps, ones, equations, unknowns int, err error) {
	if m.N < 1 || m.N > 6 {
		return 0, 0, 0, 0, fmt.Errorf("states %d", m.N)
	}
	if limit < 1 {
		return 0, 0, 0, 0, fmt.Errorf("limit %d", limit)
	}
	if err := transitionAgrees(m); err != nil {
		return 0, 0, 0, 0, err
	}
	if err := productAgrees(m.N - 1); err != nil {
		return 0, 0, 0, 0, err
	}
	if err := productAgrees(m.N); err != nil {
		return 0, 0, 0, 0, err
	}

	var L, R, u, v, nL, nR, scratch, acc, addend big.Int
	q := 0
	h := 0
	// Start configuration: state A, blank tape, head at 0.
	// The system stores the head shifted by the step count, so the
	// start-head unknown is that count and the difference equations
	// are unchanged.
	equations = 4
	unknowns = 4

	for steps < limit {
		if inStateValue(q, m.N-1) != 0 {
			return steps, 0, 0, 0, fmt.Errorf("state %d is outside the running states at step %d", q, steps)
		}
		equations++

		sym := int(R.Bit(0))
		bit := int(L.Bit(0))
		u.Rsh(&R, 1)
		v.Rsh(&L, 1)
		if !splitOK(&scratch, &addend, &R, &u, sym) {
			return steps, 0, 0, 0, fmt.Errorf("split right tape %d", steps)
		}
		if !splitOK(&scratch, &addend, &L, &v, bit) {
			return steps, 0, 0, 0, fmt.Errorf("split left tape %d", steps)
		}
		equations += 2

		tr := m.T[q][sym]
		if !tr.Defined {
			return steps, 0, 0, 0, fmt.Errorf("undefined transition at step %d", steps)
		}
		w, d, n := tr.Write, tr.Dir, tr.Next
		if w*(w-1) != 0 || d*(d-1) != 0 || sym*(sym-1) != 0 || bit*(bit-1) != 0 {
			return steps, 0, 0, 0, fmt.Errorf("bit outside {0,1} at step %d", steps)
		}
		equations += 4
		if inStateValue(n, m.N) != 0 {
			return steps, 0, 0, 0, fmt.Errorf("next state %d at step %d", n, steps)
		}
		equations++

		scale, wp, dp, np := transitionAt(m, q, sym)
		if wp != scale*w || dp != scale*d || np != scale*n {
			return steps, 0, 0, 0, fmt.Errorf("transition table at step %d", steps)
		}
		equations += 3

		// L' = d (2 L + w) + (1-d) v
		// R' = d u + (1-d) (4 u + 2 w + b)
		if d == 1 {
			nL.Lsh(&L, 1)
			addend.SetInt64(int64(w))
			nL.Add(&nL, &addend)
			nR.Set(&u)
		} else {
			nL.Set(&v)
			nR.Lsh(&u, 2)
			addend.SetInt64(int64(2*w + bit))
			nR.Add(&nR, &addend)
		}
		equations += 2

		nh := h + 2*d - 1
		equations += 2 // next head, next state
		unknowns += 11

		L.Set(&nL)
		R.Set(&nR)
		q = n
		h = nh
		steps++
		if q == m.N {
			equations++
			if h < -steps {
				return steps, 0, 0, 0, fmt.Errorf("shifted head %d is negative", h+steps)
			}
			nbits := onesWidth(L.BitLen(), R.BitLen(), steps)
			lOnes, ok := expandBits(&acc, &L, nbits)
			if !ok {
				return steps, 0, 0, 0, fmt.Errorf("left bit expansion")
			}
			rOnes, ok := expandBits(&acc, &R, nbits)
			if !ok {
				return steps, 0, 0, 0, fmt.Errorf("right bit expansion")
			}
			ones = lOnes + rOnes
			equations += 2*nbits + 3
			unknowns += 2*nbits + 1
			return steps, ones, equations, unknowns, nil
		}
	}
	return steps, 0, 0, 0, fmt.Errorf("no halt within %d steps", limit)
}

// splitOK reports whether tape = 2*hi + bit.
func splitOK(scratch, addend, tape, hi *big.Int, bit int) bool {
	scratch.Lsh(hi, 1)
	addend.SetInt64(int64(bit))
	scratch.Add(scratch, addend)
	return scratch.Cmp(tape) == 0
}

// expandBits checks tape = Σ_{i<n} bit_i 2^i with bit_i in {0,1} and
// returns the number of 1-bits. Bits at or above n make it fail.
func expandBits(acc, tape *big.Int, n int) (int, bool) {
	acc.SetInt64(0)
	ones := 0
	for i := 0; i < n; i++ {
		if tape.Bit(i) == 1 {
			acc.SetBit(acc, i, 1)
			ones++
		}
	}
	return ones, acc.Cmp(tape) == 0
}

// transitionAgrees checks that transitionAt is the integer value of
// transitionPolys at every state and scanned symbol.
func transitionAgrees(m Machine) error {
	b := &builder{}
	qv := b.fresh("q", 0)
	sv := b.fresh("s", 0)
	for q := 0; q < m.N; q++ {
		for s := 0; s < 2; s++ {
			b.val[int(qv)] = q
			b.val[int(sv)] = s
			scale, wp, dp, np := transitionPolys(m, qv, sv)
			gotScale, gw, gd, gn := transitionAt(m, q, s)
			if gotScale != scale || gw != wp.Eval(b.val) || gd != dp.Eval(b.val) || gn != np.Eval(b.val) {
				return fmt.Errorf("transition polynomial at state %d symbol %d", q, s)
			}
		}
	}
	return nil
}

// productAgrees checks that inStateValue is the integer value of inStates.
func productAgrees(max int) error {
	b := &builder{}
	v := b.fresh("q", 0)
	p := inStates(v, max)
	for q := 0; q <= max+1; q++ {
		b.val[int(v)] = q
		if p.Eval(b.val) != inStateValue(q, max) {
			return fmt.Errorf("state polynomial at %d", q)
		}
	}
	return nil
}

// inStateValue is ∏_{k=0}^{max} (q-k), the value of inStates.
func inStateValue(q, max int) int {
	p := 1
	for k := 0; k <= max; k++ {
		p *= q - k
	}
	return p
}

// transitionAt is transitionPolys evaluated at an integer state and symbol.
func transitionAt(m Machine, qv, s int) (scale, write, dir, next int) {
	scale = lagrangeScale(m.N)
	var basis [6]int
	for i := 0; i < m.N; i++ {
		den := 1
		prod := 1
		for j := 0; j < m.N; j++ {
			if i == j {
				continue
			}
			den *= i - j
			prod *= qv - j
		}
		basis[i] = (scale / den) * prod
	}
	for st := 0; st < m.N; st++ {
		for sym := 0; sym < 2; sym++ {
			tr := m.T[st][sym]
			wv, dv, nv := 0, 0, 0
			if tr.Defined {
				wv, dv, nv = tr.Write, tr.Dir, tr.Next
			}
			sel := basis[st]
			if sym == 0 {
				sel *= 1 - s
			} else {
				sel *= s
			}
			write += wv * sel
			dir += dv * sel
			next += nv * sel
		}
	}
	return scale, write, dir, next
}

func emitBits(b *builder, prefix string, tape Var, value, n int) []Var {
	bits := make([]Var, n)
	acc := con(0)
	if n > 60 {
		panic(fmt.Sprintf("bit expansion of %d bits does not fit in an int coefficient", n))
	}
	pow := 1
	for i := 0; i < n; i++ {
		bit := (value >> uint(i)) & 1
		bits[i] = b.fresh(fmt.Sprintf("%s_%d", prefix, i), bit)
		bp := variable(bits[i])
		b.eq(fmt.Sprintf("%s bit %d", prefix, i), mul(bp, sub(bp, con(1))))
		acc = add(acc, mul(con(pow), bp))
		pow *= 2
	}
	b.eq(prefix+" bit expansion", sub(variable(tape), acc))
	return bits
}

// emitRightCert adds the translated-cycler equations for a rightward
// shift.
//
//	q(t0) = q(t1)
//	R(t0) = R(t1) = 0
//	L(t0) ≡ L(t1) (mod 2^Lrad)
//	h(t1) is strictly right of every earlier head
//	h(t0) is strictly right of every earlier head
//	every head on [t0, t1] is at least h(t0) - Lrad
func emitRightCert(b *builder, w Witness, q, h, l, r []Var) {
	t0, t1 := w.T0, w.T1
	lrad := w.Lrad
	b.eq("record states agree", sub(variable(q[t0]), variable(q[t1])))
	b.eq("right record t0 is blank ahead", sub(variable(r[t0]), con(0)))
	b.eq("right record t1 is blank ahead", sub(variable(r[t1]), con(0)))
	emitLowEqual(b, "left window", l[t0], l[t1], w.Snaps[t0].L, w.Snaps[t1].L, lrad)
	emitStrictlyGreater(b, "rec0", h, t0, 0, t0)
	emitStrictlyGreater(b, "rec1", h, t1, 0, t1)
	// h_t + Lrad - h_t0 ≥ 0 for t in [t0, t1].
	for t := t0; t <= t1; t++ {
		slack := (w.Snaps[t].H + lrad) - w.Snaps[t0].H
		sv := b.fresh(fmt.Sprintf("win_%d", t), slack)
		// h_t - h_t0 + Lrad - slack = 0
		p := add(sub(variable(h[t]), variable(h[t0])), con(lrad))
		b.eq(fmt.Sprintf("head stays within window at %d", t), sub(p, variable(sv)))
	}
}

func emitLeftCert(b *builder, w Witness, q, h, l, r []Var) {
	t0, t1 := w.T0, w.T1
	lrad := w.Lrad
	b.eq("record states agree", sub(variable(q[t0]), variable(q[t1])))
	b.eq("left record t0 is blank behind", sub(variable(l[t0]), con(0)))
	b.eq("left record t1 is blank behind", sub(variable(l[t1]), con(0)))
	emitLowEqual(b, "right window", r[t0], r[t1], w.Snaps[t0].R, w.Snaps[t1].R, lrad+1)
	emitStrictlyLess(b, "rec0", h, t0, 0, t0)
	emitStrictlyLess(b, "rec1", h, t1, 0, t1)
	for t := t0; t <= t1; t++ {
		// h_t0 + Lrad - h_t ≥ 0
		slack := (w.Snaps[t0].H + lrad) - w.Snaps[t].H
		sv := b.fresh(fmt.Sprintf("win_%d", t), slack)
		p := add(sub(variable(h[t0]), variable(h[t])), con(lrad))
		b.eq(fmt.Sprintf("head stays within window at %d", t), sub(p, variable(sv)))
	}
}

// emitLowEqual enforces x ≡ y (mod 2^mod) with x, y ≥ 0, by splitting
// off the same low residue:
//
//	x = hiX * 2^mod + low
//	y = hiY * 2^mod + low
//	low ≤ 2^mod - 1.
func emitLowEqual(b *builder, what string, x, y Var, xVal, yVal, mod int) {
	if mod <= 0 {
		return
	}
	pow := 1 << uint(mod)
	lowVal := xVal & (pow - 1)
	if lowVal != (yVal & (pow - 1)) {
		panic(fmt.Sprintf("%s low bits differ", what))
	}
	hiX := b.fresh(what+"_hi0", xVal>>uint(mod))
	hiY := b.fresh(what+"_hi1", yVal>>uint(mod))
	low := b.fresh(what+"_low", lowVal)
	b.eq(what+" split 0", sub(variable(x), add(mul(con(pow), variable(hiX)), variable(low))))
	b.eq(what+" split 1", sub(variable(y), add(mul(con(pow), variable(hiY)), variable(low))))
	// 2^mod - 1 - low ≥ 0
	gap := b.fresh(what+"_gap", pow-1-lowVal)
	b.eq(what+" low residue bound", sub(con(pow-1), add(variable(low), variable(gap))))
}

// emitStrictlyGreater enforces h[at] ≥ h[t] + 1 for every t in [from, to).
func emitStrictlyGreater(b *builder, what string, h []Var, at, from, to int) {
	for t := from; t < to; t++ {
		// Values are stored shifted by the same margin, so differences match
		// the absolute head. The slack is computed by the caller via snaps;
		// recompute from the already-stored solution values.
		slack := b.val[h[at]] - b.val[h[t]] - 1
		sv := b.fresh(fmt.Sprintf("%s_before_%d", what, t), slack)
		// h[at] - h[t] - 1 - slack = 0
		p := sub(sub(variable(h[at]), variable(h[t])), con(1))
		b.eq(fmt.Sprintf("%s against %d", what, t), sub(p, variable(sv)))
	}
}

// emitStrictlyLess enforces h[at] + 1 ≤ h[t] for every t in [from, to).
func emitStrictlyLess(b *builder, what string, h []Var, at, from, to int) {
	for t := from; t < to; t++ {
		slack := b.val[h[t]] - b.val[h[at]] - 1
		sv := b.fresh(fmt.Sprintf("%s_before_%d", what, t), slack)
		p := sub(sub(variable(h[t]), variable(h[at])), con(1))
		b.eq(fmt.Sprintf("%s against %d", what, t), sub(p, variable(sv)))
	}
}
