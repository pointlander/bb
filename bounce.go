// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import "fmt"

// A bounceSet is a certificate that a machine never halts because its
// blank-tape run reaches a single block of ones and then lengthens
// that block forever.
//
// Theorem. Suppose the blank-tape run reaches a configuration I(L0):
// state Q, a contiguous block of exactly L0 ones, blanks elsewhere, and
// the head on the blank adjacent to that block on side Side (0 = left,
// 1 = right). Suppose that for every m ≥ 0 the schema below, started
// from I(L0 + Modulus·m), is defined, does not halt, and ends at
// I(L0 + Modulus·m + Growth) with Growth > 0. Then the run visits
// I(L0 + Modulus·m) for every m and never halts.
//
// The schema is a prefix of single steps and full-block sweeps, then
// Reps = RepsA·m + RepsB repetitions of Motif, then a suffix. A sweep
// is one transition that writes the symbol it reads, moves one cell,
// and stays in its state, repeated across the whole block. Motif is a
// fixed sequence of transitions whose net effect on a block of ones is
// to restore the block and shift the head by Delta. The repetition
// count is the largest one that keeps every read inside the block.
type bounceSet struct {
	Q, Side      int
	L0           int
	Growth       int
	Modulus      int
	RepsA, RepsB int
	Delta        int
	Prefix       []bTok
	Motif        []bTok
	Suffix       []bTok
}

// A bTok is one schema instruction. Sweep is a full crossing of the
// block by a state that writes the scanned symbol and stays put.
type bTok struct {
	Sweep      bool
	Q, Sym     int
	W, Dir, Nq int
}

func (a bTok) same(b bTok) bool {
	return a.Sweep == b.Sweep && a.Q == b.Q && a.Sym == b.Sym && a.W == b.W && a.Dir == b.Dir && a.Nq == b.Nq
}

type anch struct {
	step, q, side, L int
}

type aff struct{ A, B int }

func (x aff) add(y aff) aff { return aff{x.A + y.A, x.B + y.B} }
func (x aff) sub(y aff) aff { return aff{x.A - y.A, x.B - y.B} }
func (x aff) eq(y aff) bool { return x.A == y.A && x.B == y.B }

// geFrom reports whether A·t + B ≥ min for every integer t ≥ origin.
func geFrom(x aff, min, origin int) bool {
	return x.A >= 0 && x.A*origin+x.B-min >= 0
}

// toM rewrites A·L+B on the progression L = L0 + mod·m as an affine in m.
func toM(x aff, L0, mod int) aff {
	return aff{x.A * mod, x.A*L0 + x.B}
}

type sstate struct {
	lo, hi, head aff
	q            int
	def          bool
	defAt        aff
}

func (s sstate) symbol(origin int) (int, bool) {
	if s.def {
		if s.head.eq(s.defAt) {
			return 0, true
		}
		if !neverEq(s.head, s.defAt, origin) {
			return 0, false
		}
	}
	if geFrom(s.head.sub(s.lo), 0, origin) && geFrom(s.hi.sub(s.head), 0, origin) {
		return 1, true
	}
	if geFrom(s.lo.sub(s.head), 1, origin) || geFrom(s.head.sub(s.hi), 1, origin) {
		return 0, true
	}
	return 0, false
}

func neverEq(x, y aff, origin int) bool {
	d := x.sub(y)
	if d.A == 0 {
		return d.B != 0
	}
	if d.B%d.A != 0 {
		return true
	}
	t := -d.B / d.A
	if d.A*t+d.B != 0 {
		return true
	}
	return t < origin
}

func (s *sstate) clearDef(at aff) {
	if s.def && s.defAt.eq(at) {
		s.def = false
	}
}

func (s *sstate) write(w, origin int) bool {
	if w == 1 && s.head.eq(s.lo.add(aff{0, -1})) {
		s.lo = s.head
		s.clearDef(s.head)
		return true
	}
	if w == 1 && s.head.eq(s.hi.add(aff{0, 1})) {
		s.hi = s.head
		s.clearDef(s.head)
		return true
	}
	inside := geFrom(s.head.sub(s.lo), 0, origin) && geFrom(s.hi.sub(s.head), 0, origin)
	if inside && !s.def {
		if w == 1 {
			return true
		}
		s.def = true
		s.defAt = s.head
		s.defSym()
		return true
	}
	if inside && s.def && !s.head.eq(s.defAt) && neverEq(s.head, s.defAt, origin) {
		if w == 1 {
			return true
		}
		return false
	}
	if inside && s.def && s.head.eq(s.defAt) {
		if w == 1 {
			s.def = false
			return true
		}
		return true
	}
	outside := geFrom(s.lo.sub(s.head), 1, origin) || geFrom(s.head.sub(s.hi), 1, origin)
	if w == 0 && outside {
		return true
	}
	return false
}

func (s *sstate) defSym() {}

func execStep(m Machine, s sstate, t bTok, origin int) (sstate, bool) {
	if t.Sweep || s.q != t.Q {
		return s, false
	}
	sym, ok := s.symbol(origin)
	if !ok || sym != t.Sym {
		return s, false
	}
	tr := m.T[s.q][sym]
	if !tr.Defined || tr.Next < 0 || tr.Next >= m.N || tr.Write != t.W || tr.Dir != t.Dir || tr.Next != t.Nq {
		return s, false
	}
	if !s.write(tr.Write, origin) {
		return s, false
	}
	if tr.Dir == 1 {
		s.head.B++
	} else {
		s.head.B--
	}
	s.q = tr.Next
	return s, true
}

func execSweep(m Machine, s sstate, t bTok, origin int) (sstate, bool) {
	if !t.Sweep || s.def || s.q != t.Q {
		return s, false
	}
	sym, ok := s.symbol(origin)
	if !ok || sym != 1 || sym != t.Sym || t.W != 1 || t.Nq != t.Q {
		return s, false
	}
	tr := m.T[s.q][sym]
	if !tr.Defined || tr.Next != s.q || tr.Write != sym || tr.Dir != t.Dir || tr.Next >= m.N {
		return s, false
	}
	if !geFrom(s.head.sub(s.lo), 0, origin) || !geFrom(s.hi.sub(s.head), 0, origin) {
		return s, false
	}
	if tr.Dir == 1 {
		s.head = s.hi.add(aff{0, 1})
	} else {
		s.head = s.lo.add(aff{0, -1})
	}
	return s, true
}

func execTok(m Machine, s sstate, t bTok, origin int) (sstate, bool) {
	if t.Sweep {
		return execSweep(m, s, t, origin)
	}
	return execStep(m, s, t, origin)
}

func execList(m Machine, s sstate, toks []bTok, origin int) (sstate, bool) {
	for _, t := range toks {
		ns, ok := execTok(m, s, t, origin)
		if !ok {
			return s, false
		}
		s = ns
	}
	return s, true
}

type schema struct {
	modulus      int
	growth       int
	repsA, repsB int
	delta        int
}

// proveSchema checks that prefix, motif, and suffix carry every block
// length L = L0 + s·m, m ≥ 0, to a longer block of the same shape.
// repsDisc is the number of motif repetitions in the sample of length
// Ldisc; it has to equal the closed form.
func proveSchema(m Machine, L0, q, side int, prefix, motif, suffix []bTok, Ldisc, repsDisc int) (schema, error) {
	var none schema
	if L0 < 1 || (side != 0 && side != 1) {
		return none, fmt.Errorf("bad anchor")
	}
	s := startState(L0, q, side)
	var ok bool
	s, ok = execList(m, s, prefix, L0)
	if !ok {
		return none, fmt.Errorf("prefix")
	}
	if len(motif) == 0 {
		return finishSchema(m, s, L0, q, side, 1, aff{}, 0, suffix, L0)
	}
	before := s
	after, offs, ok := runMotif(m, s, motif, L0)
	if !ok {
		return none, fmt.Errorf("motif")
	}
	delta := after.head.sub(before.head)
	if delta.A != 0 || delta.B == 0 || after.q != motif[0].Q || after.def || !after.lo.eq(before.lo) || !after.hi.eq(before.hi) {
		return none, fmt.Errorf("motif shift q %d->%d want %d def %v lo %v->%v hi %v->%v head %v delta %v offs %v toks %v",
			before.q, after.q, motif[0].Q, after.def, before.lo, after.lo, before.hi, after.hi, before.head, delta, offs, motif)
	}
	minOff, maxOff := offs[0], offs[0]
	for _, o := range offs {
		if o < minOff {
			minOff = o
		}
		if o > maxOff {
			maxOff = o
		}
	}
	var dist aff
	if delta.B < 0 {
		dist = before.head.add(aff{0, minOff}).sub(before.lo)
	} else {
		dist = before.hi.sub(before.head.add(aff{0, maxOff}))
	}
	if !geFrom(dist, 0, L0) {
		return none, fmt.Errorf("motif does not fit")
	}
	c := delta.B
	if c < 0 {
		c = -c
	}
	mod, quot, ok := familyQuotient(dist, c, L0)
	if !ok {
		return none, fmt.Errorf("repetition count is not linear")
	}
	// The last read of the extreme offset lands on the block edge,
	// so the number of repetitions is quot+1.
	reps := aff{quot.A, quot.B + 1}
	if reps.A < 0 || reps.B < 1 {
		return none, fmt.Errorf("repetition count %d·m+%d", reps.A, reps.B)
	}
	if (Ldisc-L0)%mod != 0 {
		return none, fmt.Errorf("sample length is off the progression")
	}
	md := (Ldisc - L0) / mod
	if reps.A*md+reps.B != repsDisc {
		return none, fmt.Errorf("closed form gives %d repetitions, sample has %d", reps.A*md+reps.B, repsDisc)
	}
	// Every repetition stays inside the block iff the far end of the
	// last repetition does. The extreme offset lands on the edge, and
	// the other end of the footprint is edge + (maxOff-minOff).
	loM := toM(before.lo, L0, mod)
	hiM := toM(before.hi, L0, mod)
	width := maxOff - minOff
	if !geFrom(hiM.sub(loM), width, 0) {
		return none, fmt.Errorf("footprint leaves the block")
	}
	headM := toM(before.head, L0, mod).add(aff{delta.B * reps.A, delta.B * reps.B})
	cur := sstate{lo: loM, hi: hiM, head: headM, q: after.q}
	return finishSchema(m, cur, L0, q, side, mod, reps, delta.B, suffix, 0)
}

func finishSchema(m Machine, s sstate, L0, q, side, mod int, reps aff, delta int, suffix []bTok, origin int) (schema, error) {
	var none schema
	// origin is L0 when the state is still in the L coordinate (no
	// motif). It is 0 when the state has been rewritten in m.
	ns, ok := execList(m, s, suffix, origin)
	if !ok {
		return none, fmt.Errorf("suffix")
	}
	if ns.def || ns.q != q {
		return none, fmt.Errorf("suffix does not return to state %d", q)
	}
	var want aff
	if side == 0 {
		want = ns.lo.add(aff{0, -1})
	} else {
		want = ns.hi.add(aff{0, 1})
	}
	if !ns.head.eq(want) {
		return none, fmt.Errorf("head %d·t+%d is not on the adjacent blank", ns.head.A, ns.head.B)
	}
	length := ns.hi.sub(ns.lo).add(aff{0, 1})
	var growth int
	if origin == 0 {
		// length should be Modulus·m + L0 + Growth.
		if length.A != mod || length.B <= L0 {
			return none, fmt.Errorf("length %d·m+%d", length.A, length.B)
		}
		growth = length.B - L0
		if growth%mod != 0 {
			return none, fmt.Errorf("growth %d is not a multiple of %d", growth, mod)
		}
	} else {
		// No motif: length = 1·L + Growth, and the progression can
		// step by that growth.
		if length.A != 1 || length.B <= 0 {
			return none, fmt.Errorf("length %d·L+%d", length.A, length.B)
		}
		growth = length.B
		mod = growth
	}
	return schema{modulus: mod, growth: growth, repsA: reps.A, repsB: reps.B, delta: delta}, nil
}

func startState(L0, q, side int) sstate {
	s := sstate{lo: aff{0, 0}, hi: aff{1, -1}, q: q}
	if side == 0 {
		s.head = aff{0, -1}
	} else {
		s.head = aff{1, 0}
	}
	_ = L0
	return s
}

func runMotif(m Machine, s sstate, motif []bTok, origin int) (sstate, []int, bool) {
	start := s.head
	var offs []int
	for _, t := range motif {
		off := s.head.sub(start)
		if off.A != 0 {
			return s, nil, false
		}
		offs = append(offs, off.B)
		ns, ok := execStep(m, s, t, origin)
		if !ok {
			return s, nil, false
		}
		s = ns
	}
	if len(offs) == 0 {
		return s, nil, false
	}
	return s, offs, true
}

func familyQuotient(dist aff, c, L0 int) (int, aff, bool) {
	if c <= 0 {
		return 0, aff{}, false
	}
	g := gcd(dist.A, c)
	if g == 0 {
		return 0, aff{}, false
	}
	mod := c / g
	slope := dist.A * mod
	inter := dist.A*L0 + dist.B
	if slope%c != 0 || inter%c != 0 {
		return 0, aff{}, false
	}
	return mod, aff{slope / c, inter / c}, true
}

func solveBounce(m Machine) (bounceSet, []Snap, bool) {
	bs, snaps, err := discoverBounce(m)
	return bs, snaps, err == nil
}

func discoverBounce(m Machine) (bounceSet, []Snap, error) {
	snaps, ancs, err := bounceAnchors(m, 800)
	if err != nil {
		return bounceSet{}, nil, err
	}
	var last error = fmt.Errorf("no block anchor")
	for _, ch := range groupAnchors(ancs) {
		if len(ch.idx) < 2 {
			continue
		}
		type parsed struct {
			prefix, motif, suffix []bTok
			reps, Ldisc           int
			cover                 int
		}
		var cands []parsed
		for i := 0; i < len(ch.idx)-1; i++ {
			a := ancs[ch.idx[i]]
			b := ancs[ch.idx[i+1]]
			toks := micros(m, snaps, a.step, b.step)
			for _, cand := range findRepeats(toks) {
				cands = append(cands, parsed{
					prefix: append([]bTok(nil), toks[:cand.start]...),
					motif:  append([]bTok(nil), toks[cand.start:cand.start+cand.p]...),
					suffix: append([]bTok(nil), toks[cand.start+cand.reps*cand.p:]...),
					reps:   cand.reps,
					Ldisc:  a.L,
					cover:  cand.cover,
				})
			}
		}
		if len(cands) == 0 {
			last = fmt.Errorf("no repeated motif")
			continue
		}
		for _, cand := range cands {
			for _, ib := range ch.idx {
				base := ancs[ib]
				if base.L > cand.Ldisc {
					continue
				}
				sch, perr := proveSchema(m, base.L, ch.q, ch.side, cand.prefix, cand.motif, cand.suffix, cand.Ldisc, cand.reps)
				if perr != nil {
					last = perr
					continue
				}
				if !schemaAgrees(m, snaps, ancs, base, sch, cand.prefix, cand.motif, cand.suffix) {
					last = fmt.Errorf("schema disagrees with the run at length %d", base.L)
					continue
				}
				bs := bounceSet{
					Q: ch.q, Side: ch.side, L0: base.L, Growth: sch.growth, Modulus: sch.modulus,
					RepsA: sch.repsA, RepsB: sch.repsB, Delta: sch.delta,
					Prefix: append([]bTok(nil), cand.prefix...),
					Motif:  append([]bTok(nil), cand.motif...),
					Suffix: append([]bTok(nil), cand.suffix...),
				}
				return bs, append([]Snap(nil), snaps[:base.step+1]...), nil
			}
		}
	}
	return bounceSet{}, nil, last
}

type chain struct {
	q, side int
	idx     []int
}

func groupAnchors(ancs []anch) []chain {
	var out []chain
	for i, a := range ancs {
		found := false
		for k := range out {
			if out[k].q == a.q && out[k].side == a.side {
				out[k].idx = append(out[k].idx, i)
				found = true
				break
			}
		}
		if !found {
			out = append(out, chain{q: a.q, side: a.side, idx: []int{i}})
		}
	}
	return out
}

func bounceAnchors(m Machine, limit int) ([]Snap, []anch, error) {
	snaps := []Snap{{Q: 0, H: 0, L: 0, R: 0}}
	var ancs []anch
	for step := 0; step < limit; step++ {
		if side, L, ok := snapShape(snaps[step]); ok && snaps[step].Q < m.N {
			ancs = append(ancs, anch{step: step, q: snaps[step].Q, side: side, L: L})
		}
		next, err := m.Step(snaps[step])
		if err != nil || next.Q == m.N {
			break
		}
		snaps = append(snaps, next)
	}
	if len(ancs) == 0 {
		return snaps, nil, fmt.Errorf("no anchor in %d steps", limit)
	}
	return snaps, ancs, nil
}

func snapShape(s Snap) (side, L int, ok bool) {
	seen := map[int]bool{}
	lo, hi := 0, 0
	n := 0
	r := s.R
	for i := 0; r > 0; i++ {
		if r&1 == 1 {
			p := s.H + i
			seen[p] = true
			if n == 0 || p < lo {
				lo = p
			}
			if n == 0 || p > hi {
				hi = p
			}
			n++
		}
		r >>= 1
	}
	l := s.L
	for i := 0; l > 0; i++ {
		if l&1 == 1 {
			p := s.H - 1 - i
			seen[p] = true
			if n == 0 || p < lo {
				lo = p
			}
			if n == 0 || p > hi {
				hi = p
			}
			n++
		}
		l >>= 1
	}
	if n == 0 || s.R&1 != 0 {
		return 0, 0, false
	}
	for p := lo; p <= hi; p++ {
		if !seen[p] {
			return 0, 0, false
		}
	}
	if s.H == lo-1 {
		return 0, hi - lo + 1, true
	}
	if s.H == hi+1 {
		return 1, hi - lo + 1, true
	}
	return 0, 0, false
}

func micros(m Machine, snaps []Snap, a, b int) []bTok {
	var raw []bTok
	for s := a; s < b && s < len(snaps); s++ {
		sym := snaps[s].R & 1
		q := snaps[s].Q
		if q < 0 || q >= m.N {
			break
		}
		tr := m.T[q][sym]
		raw = append(raw, bTok{Q: q, Sym: sym, W: tr.Write, Dir: tr.Dir, Nq: tr.Next})
	}
	return compressToks(raw)
}

func compressToks(raw []bTok) []bTok {
	if len(raw) == 0 {
		return nil
	}
	var out []bTok
	cur := raw[0]
	n := 1
	flush := func() {
		tok := cur
		if n > 1 && cur.W == cur.Sym && cur.Nq == cur.Q && cur.Nq >= 0 {
			tok.Sweep = true
		}
		out = append(out, tok)
	}
	for _, t := range raw[1:] {
		if t.same(cur) && cur.W == cur.Sym && cur.Nq == cur.Q {
			n++
			continue
		}
		flush()
		cur = t
		n = 1
	}
	flush()
	return out
}

type repeat struct {
	start, p, reps, cover int
}

func findRepeats(toks []bTok) []repeat {
	var out []repeat
	n := len(toks)
	for p := 1; p <= 8 && p <= n/2; p++ {
		for start := 0; start+2*p <= n; start++ {
			motif := toks[start : start+p]
			if !allSteps(motif) {
				continue
			}
			reps := 1
			for start+(reps+1)*p <= n && sameSlice(toks[start+reps*p:start+(reps+1)*p], motif) {
				reps++
			}
			if reps >= 2 {
				out = append(out, repeat{start: start, p: p, reps: reps, cover: reps * p})
			}
		}
	}
	// Longest covered stretch first, then the earliest start.
	for i := 1; i < len(out); i++ {
		j := i
		for j > 0 && (out[j].cover > out[j-1].cover || (out[j].cover == out[j-1].cover && out[j].start < out[j-1].start)) {
			out[j], out[j-1] = out[j-1], out[j]
			j--
		}
	}
	if len(out) > 12 {
		out = out[:12]
	}
	return out
}

func allSteps(toks []bTok) bool {
	for _, t := range toks {
		if t.Sweep {
			return false
		}
	}
	return len(toks) > 0
}

func sameSlice(a, b []bTok) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !a[i].same(b[i]) {
			return false
		}
	}
	return true
}

func schemaAgrees(m Machine, snaps []Snap, ancs []anch, base anch, sch schema, prefix, motif, suffix []bTok) bool {
	// The next same-shape anchor in the concrete run is one phase later.
	var next anch
	found := false
	for _, a := range ancs {
		if a.step > base.step && a.q == base.q && a.side == base.side {
			next = a
			found = true
			break
		}
	}
	if !found || next.L != base.L+sch.growth {
		return false
	}
	for s := base.step; s <= next.step; s++ {
		if snaps[s].Q >= m.N {
			return false
		}
	}
	if !runSchema(m, base.L, base.q, base.side, prefix, motif, suffix, sch.repsB, base.L+sch.growth) {
		return false
	}
	// One phase further, if that anchor was simulated.
	L1 := base.L + sch.modulus
	reps1 := sch.repsA + sch.repsB
	for _, a := range ancs {
		if a.q == base.q && a.side == base.side && a.L == L1 {
			return runSchema(m, L1, base.q, base.side, prefix, motif, suffix, reps1, L1+sch.growth)
		}
	}
	return runSchema(m, L1, base.q, base.side, prefix, motif, suffix, reps1, L1+sch.growth)
}

func runSchema(m Machine, L, q, side int, prefix, motif, suffix []bTok, reps, wantL int) bool {
	if reps < 1 && len(motif) > 0 {
		return false
	}
	tape := map[int]int{}
	lo, hi := 0, L-1
	for i := lo; i <= hi; i++ {
		tape[i] = 1
	}
	h := -1
	if side == 1 {
		h = L
	}
	apply := func(tok bTok) bool {
		sym := tape[h]
		if sym != tok.Sym || q != tok.Q {
			return false
		}
		tr := m.T[q][sym]
		if !tr.Defined || tr.Write != tok.W || tr.Dir != tok.Dir || tr.Next != tok.Nq || tr.Next >= m.N {
			return false
		}
		if tr.Write == 0 {
			delete(tape, h)
		} else {
			tape[h] = 1
		}
		if tr.Dir == 1 {
			h++
		} else {
			h--
		}
		q = tr.Next
		return true
	}
	play := func(tok bTok) bool {
		if !tok.Sweep {
			return apply(tok)
		}
		n := 0
		for tape[h] == tok.Sym && q == tok.Q {
			tr := m.T[q][tok.Sym]
			if !tr.Defined || tr.Write != tok.W || tr.Dir != tok.Dir || tr.Next != tok.Nq {
				break
			}
			if !apply(tok) {
				return false
			}
			n++
			if n > L+8 {
				return false
			}
		}
		return n >= 1
	}
	for _, t := range prefix {
		if !play(t) {
			return false
		}
	}
	for i := 0; i < reps; i++ {
		for _, t := range motif {
			if !play(t) {
				return false
			}
		}
	}
	for _, t := range suffix {
		if !play(t) {
			return false
		}
	}
	// Rebuild the support and compare with the wanted anchor.
	if len(tape) == 0 || tape[h] != 0 {
		return false
	}
	nlo, nhi := 0, 0
	first := true
	for p, v := range tape {
		if v != 1 {
			return false
		}
		if first || p < nlo {
			nlo = p
		}
		if first || p > nhi {
			nhi = p
		}
		first = false
	}
	for p := nlo; p <= nhi; p++ {
		if tape[p] != 1 {
			return false
		}
	}
	got := nhi - nlo + 1
	if got != wantL {
		return false
	}
	if side == 0 && h != nlo-1 {
		return false
	}
	if side == 1 && h != nhi+1 {
		return false
	}
	return true
}

func emitBounce(b *builder, w Witness) {
	if w.Bounce == nil || len(w.Snaps) < 1 {
		b.eq("bounce certificate", con(1))
		return
	}
	cert := *w.Bounce
	// Re-derive the closed form from the stored schema. A certificate
	// whose instructions do not prove the growth emits 1 = 0.
	Ldisc := cert.L0
	repsDisc := cert.RepsB
	if cert.Modulus > 0 && cert.RepsA != 0 {
		// The stored base is on the progression, so m = 0 there.
		repsDisc = cert.RepsB
	}
	sch, err := proveSchema(w.M, cert.L0, cert.Q, cert.Side, cert.Prefix, cert.Motif, cert.Suffix, Ldisc, repsDisc)
	if err != nil || sch.growth != cert.Growth || sch.modulus != cert.Modulus || sch.repsA != cert.RepsA || sch.repsB != cert.RepsB || sch.delta != cert.Delta {
		b.eq("bounce schema", con(1))
		return
	}
	emitBounceTrace(b, w)
	emitBounceSchema(b, w.M, cert)
	emitMotifCycle(b, w.M, cert)
}

func emitBounceTrace(b *builder, w Witness) {
	m := w.M
	snaps := w.Snaps
	T := len(snaps) - 1
	margin := T
	if margin < 1 {
		margin = 1
	}
	q := make([]Var, T+1)
	h := make([]Var, T+1)
	l := make([]Var, T+1)
	r := make([]Var, T+1)
	for t := 0; t <= T; t++ {
		s := snaps[t]
		q[t] = b.fresh(fmt.Sprintf("q_%d", t), s.Q)
		h[t] = b.fresh(fmt.Sprintf("h_%d", t), s.H+margin)
		l[t] = b.fresh(fmt.Sprintf("L_%d", t), s.L)
		r[t] = b.fresh(fmt.Sprintf("R_%d", t), s.R)
	}
	b.eq("start state", sub(variable(q[0]), con(0)))
	b.eq("start left tape", sub(variable(l[0]), con(0)))
	b.eq("start right tape", sub(variable(r[0]), con(0)))
	b.eq("start head", sub(variable(h[0]), con(margin)))
	for t := 0; t < T; t++ {
		emitStep(b, m, t, snaps[t], q[t], l[t], r[t], h[t], q[t+1], l[t+1], r[t+1], h[t+1])
	}
	for t := 0; t <= T; t++ {
		b.eq(fmt.Sprintf("running at %d", t), inStates(q[t], m.N-1))
	}
	b.eq("anchor state", sub(variable(q[T]), con(w.Bounce.Q)))
	emitAnchorBits(b, snaps[T], l[T], r[T], w.Bounce.Side, w.Bounce.L0, T)
}

func emitAnchorBits(b *builder, s Snap, l, r Var, side, L0, steps int) {
	n := 2*steps + 1
	if n < L0+2 {
		n = L0 + 2
	}
	if n > 60 {
		b.eq("anchor bit window", con(1))
		return
	}
	lBits := emitBits(b, "ell", l, s.L, n)
	rBits := emitBits(b, "rho", r, s.R, n)
	// R bit i is the cell i places to the right of the head, bit 0
	// under the head. L bit i is the cell i+1 places to the left.
	for i := 0; i < n; i++ {
		wantR, wantL := 0, 0
		if side == 0 {
			if i >= 1 && i <= L0 {
				wantR = 1
			}
		} else if i < L0 {
			wantL = 1
		}
		b.eq(fmt.Sprintf("anchor right bit %d", i), sub(variable(rBits[i]), con(wantR)))
		b.eq(fmt.Sprintf("anchor left bit %d", i), sub(variable(lBits[i]), con(wantL)))
	}
}

func emitBounceSchema(b *builder, m Machine, cert bounceSet) {
	lv := b.fresh("L0", cert.L0)
	gv := b.fresh("growth", cert.Growth)
	mv := b.fresh("modulus", cert.Modulus)
	b.eq("growth is positive", sub(variable(gv), con(cert.Growth)))
	b.eq("modulus steps the lengths", sub(variable(mv), con(cert.Modulus)))
	b.eq("base length", sub(variable(lv), con(cert.L0)))
	if cert.Growth < 1 || cert.Modulus < 1 || cert.Growth%cert.Modulus != 0 {
		b.eq("growth divides", con(1))
	}
	ra := b.fresh("repsA", cert.RepsA)
	rb := b.fresh("repsB", cert.RepsB)
	b.eq("repetition slope", sub(variable(ra), con(cert.RepsA)))
	b.eq("repetition at the base", sub(variable(rb), con(cert.RepsB)))
	emitTokTable(b, m, "pre", cert.Prefix)
	emitTokTable(b, m, "mot", cert.Motif)
	emitTokTable(b, m, "suf", cert.Suffix)
}

func emitTokTable(b *builder, m Machine, tag string, toks []bTok) {
	for i, t := range toks {
		if t.Q < 0 || t.Q >= m.N || t.Sym < 0 || t.Sym > 1 {
			b.eq(fmt.Sprintf("%s %d domain", tag, i), con(1))
			return
		}
		qv := b.fresh(fmt.Sprintf("%s_q_%d", tag, i), t.Q)
		sv := b.fresh(fmt.Sprintf("%s_s_%d", tag, i), t.Sym)
		scale, wPoly, dPoly, nPoly := transitionPolys(m, qv, sv)
		wv := b.fresh(fmt.Sprintf("%s_w_%d", tag, i), t.W)
		dv := b.fresh(fmt.Sprintf("%s_d_%d", tag, i), t.Dir)
		nv := b.fresh(fmt.Sprintf("%s_n_%d", tag, i), t.Nq)
		b.eq(fmt.Sprintf("%s %d write", tag, i), sub(mul(con(scale), variable(wv)), wPoly))
		b.eq(fmt.Sprintf("%s %d direction", tag, i), sub(mul(con(scale), variable(dv)), dPoly))
		b.eq(fmt.Sprintf("%s %d next", tag, i), sub(mul(con(scale), variable(nv)), nPoly))
		b.eq(fmt.Sprintf("%s %d runs", tag, i), inStates(nv, m.N-1))
		if t.Sweep {
			b.eq(fmt.Sprintf("%s %d sweep write", tag, i), sub(variable(wv), variable(sv)))
			b.eq(fmt.Sprintf("%s %d sweep state", tag, i), sub(variable(nv), variable(qv)))
		}
	}
}

// emitMotifCycle simulates one motif on a finite block of ones and
// records that the block is restored and the head moves by Delta.
func emitMotifCycle(b *builder, m Machine, cert bounceSet) {
	if len(cert.Motif) == 0 {
		if cert.Delta != 0 || cert.RepsA != 0 || cert.RepsB != 0 {
			b.eq("empty motif", con(1))
		}
		return
	}
	// Place the head at 4 so a left shift of a few cells stays positive.
	const origin = 4
	tape := map[int]int{}
	for i := 0; i <= origin+4; i++ {
		tape[i] = 1
	}
	snaps := []Snap{mapSnap(cert.Motif[0].Q, origin, tape)}
	h, q := origin, cert.Motif[0].Q
	for _, t := range cert.Motif {
		sym := tape[h]
		if sym != t.Sym || q != t.Q {
			b.eq("motif local symbol", con(1))
			return
		}
		tr := m.T[q][sym]
		if !tr.Defined || tr.Next >= m.N || tr.Write != t.W || tr.Dir != t.Dir || tr.Next != t.Nq {
			b.eq("motif local transition", con(1))
			return
		}
		if tr.Write == 0 {
			delete(tape, h)
		} else {
			tape[h] = 1
		}
		if tr.Dir == 1 {
			h++
		} else {
			h--
		}
		q = tr.Next
		if h < 0 {
			b.eq("motif head", con(1))
			return
		}
		snaps = append(snaps, mapSnap(q, h, tape))
	}
	if q != cert.Motif[0].Q || h != origin+cert.Delta {
		b.eq("motif shift", con(1))
		return
	}
	T := len(snaps) - 1
	qv := make([]Var, T+1)
	hv := make([]Var, T+1)
	lv := make([]Var, T+1)
	rv := make([]Var, T+1)
	for t := 0; t <= T; t++ {
		s := snaps[t]
		qv[t] = b.fresh(fmt.Sprintf("mq_%d", t), s.Q)
		hv[t] = b.fresh(fmt.Sprintf("mh_%d", t), s.H)
		lv[t] = b.fresh(fmt.Sprintf("mL_%d", t), s.L)
		rv[t] = b.fresh(fmt.Sprintf("mR_%d", t), s.R)
	}
	for t := 0; t < T; t++ {
		emitStep(b, m, t+1000, snaps[t], qv[t], lv[t], rv[t], hv[t], qv[t+1], lv[t+1], rv[t+1], hv[t+1])
	}
	b.eq("motif returns to its state", sub(variable(qv[T]), variable(qv[0])))
	if cert.Delta >= 0 {
		b.eq("motif head shift", sub(variable(hv[T]), add(variable(hv[0]), con(cert.Delta))))
	} else {
		b.eq("motif head shift", sub(add(variable(hv[T]), con(-cert.Delta)), variable(hv[0])))
	}
	// The head-relative tapes differ because the head moved. Compare
	// the absolute cells of the window instead: each cell is one bit
	// of L or of R, and the motif puts that bit back.
	const width = origin + 5
	nbit := width + 4
	l0 := emitBits(b, "mell0", lv[0], snaps[0].L, nbit)
	r0 := emitBits(b, "mrho0", rv[0], snaps[0].R, nbit)
	lT := emitBits(b, "mellT", lv[T], snaps[T].L, nbit)
	rT := emitBits(b, "mrhoT", rv[T], snaps[T].R, nbit)
	for p := 0; p < width; p++ {
		b0, ok0 := absBit(snaps[0].H, l0, r0, p)
		bT, okT := absBit(snaps[T].H, lT, rT, p)
		if !ok0 || !okT {
			b.eq(fmt.Sprintf("motif cell %d", p), con(1))
			return
		}
		want := 0
		if _, on := tapeAt(snaps[0], p); on {
			want = 1
		}
		b.eq(fmt.Sprintf("motif cell %d start", p), sub(variable(b0), con(want)))
		b.eq(fmt.Sprintf("motif cell %d restored", p), sub(variable(b0), variable(bT)))
	}
}

func tapeAt(s Snap, p int) (int, bool) {
	if p >= s.H {
		return (s.R >> uint(p-s.H)) & 1, true
	}
	shift := s.H - 1 - p
	if shift < 0 {
		return 0, false
	}
	return (s.L >> uint(shift)) & 1, true
}

func absBit(h int, lBits, rBits []Var, p int) (Var, bool) {
	if p >= h {
		i := p - h
		if i < 0 || i >= len(rBits) {
			return 0, false
		}
		return rBits[i], true
	}
	i := h - 1 - p
	if i < 0 || i >= len(lBits) {
		return 0, false
	}
	return lBits[i], true
}

func mapSnap(q, h int, tape map[int]int) Snap {
	var L, R int
	for p, v := range tape {
		if v != 1 {
			continue
		}
		if p >= h {
			R |= 1 << uint(p-h)
		} else {
			L |= 1 << uint(h-1-p)
		}
	}
	return Snap{Q: q, H: h, L: L, R: R}
}
