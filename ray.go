// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"math/big"
	"math/bits"
	"strings"
)

// A scene is the ray-tracing problem of one machine.
//
// The configuration space is a stack of slabs. Slab q is running state
// q. The transverse coordinates y and z are the head-centered half-tapes,
// as dyadic rationals in [0, 1): the bit closest to the head is the
// one-half place. The scanned symbol is 1 when z ≥ 1/2, and the left bit
// is 1 when y ≥ 1/2. Each quadrant of a slab is one affine refraction
// read off that state's transition on the quadrant's symbol. A halt
// transition is an absorbing image of that refraction. An undefined
// transition is a window the ray escapes through. The head position is
// the ray's accumulated deflection, one cell per refraction.
//
// compileScene reads the transition table. It does not run the machine,
// and the absorber is not placed by a precomputed trace. Propagating the
// ray is what answers the blank-tape question. A scene with no absorber
// and no escape answers it at once: the ray cannot enter a halt slab.
// These certificates decide the 2-state 2-symbol machines inside the
// same step bound used for BB(2). A ray still in flight at that bound is
// undecided, which is a property of the bound. This is not a decision
// procedure for arbitrary machines.
//
// RayHalt evaluates the same refractions on unbounded dyadic integers,
// the numerators of y and z. That carries the BB(3), BB(4), and BB(5)
// champions to the absorber. It keeps no configuration list.

var (
	ratZero = big.NewRat(0, 1)
	ratOne  = big.NewRat(1, 1)
	ratHalf = big.NewRat(1, 2)
	ratTwo  = big.NewRat(2, 1)
)

// A piece is the optical law of one quadrant. The image is
//
//	y' = yy·y + yz·z + yb
//	z' = zy·y + zz·z + zb
//
// and the ray then sits in slab next, deflected by dH.
type piece struct {
	defined    bool
	absorb     bool
	next       int
	write      int
	dH         int
	yy, yz, yb *big.Rat
	zy, zz, zb *big.Rat
}

type scene struct {
	n      int
	pieces []piece // index ((q*2+leftBit)*2+symbol)
}

func compileScene(m Machine) scene {
	sc := scene{n: m.N, pieces: make([]piece, m.N*4)}
	for q := 0; q < m.N; q++ {
		for left := 0; left < 2; left++ {
			for sym := 0; sym < 2; sym++ {
				var tr Trans
				if q < len(m.T) {
					tr = m.T[q][sym]
				}
				sc.pieces[((q*2+left)*2 + sym)] = refraction(tr, left, sym, m.N)
			}
		}
	}
	return sc
}

// refraction is the affine law of one transition on one quadrant.
//
// Right, write w, symbol s: y' = y/2 + w/2 and z' = 2z − s.
// The new left half-tape is the written symbol followed by the old left
// tape, and the new right half-tape is the old right tape with the
// scanned bit removed.
//
// Left, left bit b: y' = 2y − b and z' = z/2 + b/2 + (w−s)/4.
// The new left half-tape is the old left tape with its head bit removed,
// and that bit is inserted behind the written symbol on the right.
func refraction(tr Trans, leftBit, symbol, haltState int) piece {
	if !tr.Defined || (tr.Write != 0 && tr.Write != 1) || (tr.Dir != 0 && tr.Dir != 1) {
		return piece{}
	}
	p := piece{defined: true, absorb: tr.Next == haltState, next: tr.Next, write: tr.Write}
	if tr.Dir == 1 {
		p.dH = 1
		p.yy = big.NewRat(1, 2)
		p.yz = big.NewRat(0, 1)
		p.yb = big.NewRat(int64(tr.Write), 2)
		p.zy = big.NewRat(0, 1)
		p.zz = big.NewRat(2, 1)
		p.zb = big.NewRat(int64(-symbol), 1)
		return p
	}
	p.dH = -1
	p.yy = big.NewRat(2, 1)
	p.yz = big.NewRat(0, 1)
	p.yb = big.NewRat(int64(-leftBit), 1)
	p.zy = big.NewRat(0, 1)
	p.zz = big.NewRat(1, 2)
	p.zb = big.NewRat(int64(2*leftBit+tr.Write-symbol), 4)
	return p
}

// noHaltScene reports that every quadrant refracts into a running slab.
// No ray through that scene can enter an absorber.
func (sc scene) noHaltScene() bool {
	if sc.n < 1 || len(sc.pieces) != sc.n*4 {
		return false
	}
	for _, p := range sc.pieces {
		if !p.defined || p.absorb {
			return false
		}
	}
	return true
}

func (p piece) image(y, z *big.Rat) (y2, z2 *big.Rat) {
	y2 = new(big.Rat).Mul(p.yy, y)
	y2.Add(y2, new(big.Rat).Mul(p.yz, z))
	y2.Add(y2, p.yb)
	z2 = new(big.Rat).Mul(p.zy, y)
	z2.Add(z2, new(big.Rat).Mul(p.zz, z))
	z2.Add(z2, p.zb)
	return y2, z2
}

// RayProblem is the scene as a ray-tracing question. Building it does
// not propagate the ray.
func RayProblem(m Machine) string {
	sc := compileScene(m)
	var b strings.Builder
	fmt.Fprintf(&b, "ray tracing problem for %s\n", m)
	fmt.Fprintf(&b, "space: state slab x in [0, %d), left tape y in [0, 1), right tape z in [0, 1)\n", m.N)
	b.WriteString("encoding: the bit closest to the head is the 1/2 place; symbol = 1 when z >= 1/2; left bit = 1 when y >= 1/2\n")
	b.WriteString("start: slab A, y = 0, z = 0, head = 0\n")
	absorbers, escapes := 0, 0
	for _, p := range sc.pieces {
		if p.absorb {
			absorbers++
		}
		if !p.defined {
			escapes++
		}
	}
	fmt.Fprintf(&b, "absorbers: %d\nescapes: %d\n", absorbers, escapes)
	b.WriteString("question: does the ray enter an absorbing halt slab?\n")
	if sc.noHaltScene() {
		b.WriteString("answer from the scene: there is no absorbing slab, so the ray does not enter one\n")
	}
	for q := 0; q < m.N; q++ {
		fmt.Fprintf(&b, "slab %c\n", stateLetter(q, m.N))
		for left := 0; left < 2; left++ {
			for sym := 0; sym < 2; sym++ {
				p := sc.pieces[((q*2+left)*2 + sym)]
				fmt.Fprintf(&b, "  leftBit=%d symbol=%d: %s\n", left, sym, p.line(m.N))
			}
		}
	}
	return b.String()
}

func (p piece) line(states int) string {
	if !p.defined {
		return "escape"
	}
	dest := "absorber"
	if !p.absorb {
		dest = fmt.Sprintf("slab %c", stateLetter(p.next, states))
	}
	delta := fmt.Sprintf("head + %d", p.dH)
	if p.dH < 0 {
		delta = fmt.Sprintf("head - %d", -p.dH)
	}
	return fmt.Sprintf("y' = %s, z' = %s, head' = %s, into %s",
		formatLin(p.yy, p.yz, p.yb), formatLin(p.zy, p.zz, p.zb), delta, dest)
}

func formatLin(ay, az, c *big.Rat) string {
	type term struct {
		c    *big.Rat
		name string
	}
	var terms []term
	if ay.Sign() != 0 {
		terms = append(terms, term{ay, "y"})
	}
	if az.Sign() != 0 {
		terms = append(terms, term{az, "z"})
	}
	if c.Sign() != 0 || len(terms) == 0 {
		terms = append(terms, term{c, ""})
	}
	var b strings.Builder
	for i, tm := range terms {
		abs := new(big.Rat).Abs(tm.c)
		if i == 0 {
			if tm.c.Sign() < 0 {
				b.WriteByte('-')
			}
		} else if tm.c.Sign() < 0 {
			b.WriteString(" - ")
		} else {
			b.WriteString(" + ")
		}
		if tm.name == "" {
			b.WriteString(abs.RatString())
			continue
		}
		if abs.Cmp(ratOne) != 0 {
			b.WriteString(abs.RatString())
			b.WriteByte(' ')
		}
		b.WriteString(tm.name)
	}
	return b.String()
}

type rayStop int

const (
	rayGo rayStop = iota
	rayHalt
	rayEscape
	rayOverflow
)

// advance refracts the ray that sits in slab q at head h. The next snap
// is the decoded image. rayHalt means that image is the absorbing
// configuration. rayEscape and rayOverflow leave the snap unset.
func advance(sc scene, q, h int, y, z *big.Rat) (next Snap, y2, z2 *big.Rat, stop rayStop) {
	left, okL := quadrantBit(y)
	sym, okS := quadrantBit(z)
	if !okL || !okS || q < 0 || q >= sc.n {
		return Snap{}, nil, nil, rayOverflow
	}
	p := sc.pieces[((q*2+left)*2 + sym)]
	if !p.defined {
		return Snap{}, nil, nil, rayEscape
	}
	y2, z2 = p.image(y, z)
	h2, okH := addHead(h, p.dH)
	if !okH {
		return Snap{}, nil, nil, rayOverflow
	}
	L, okY := decodeDyadic(y2)
	R, okZ := decodeDyadic(z2)
	if !okY || !okZ {
		return Snap{}, nil, nil, rayOverflow
	}
	next = Snap{Q: p.next, H: h2, L: L, R: R}
	if p.absorb {
		return next, y2, z2, rayHalt
	}
	return next, y2, z2, rayGo
}

// Trace propagates the blank-tape ray for at most limit refractions.
//
// The ray starts at slab A, y = 0, z = 0, head 0. An absorber is halt.
// A repeated configuration is a cycler. A new right or left record is
// handed to the translated-cycler test, which steps the decoded window
// only to check that the window determines the next period. The point
// the ray travels to is the slab image, not that check.
func Trace(m Machine, limit int) Witness {
	sc := compileScene(m)
	if sc.noHaltScene() {
		return Witness{M: m, Kind: KindNoHalt}
	}
	y := big.NewRat(0, 1)
	z := big.NewRat(0, 1)
	snaps := []Snap{{Q: 0, H: 0, L: 0, R: 0}}
	seen := map[[4]int]int{{0, 0, 0, 0}: 0}
	rightRec := []int{0}
	leftRec := []int{0}
	maxH, minH := 0, 0
	q, h := 0, 0
	for t := 0; t < limit; t++ {
		next, y2, z2, stop := advance(sc, q, h, y, z)
		switch stop {
		case rayEscape:
			return Witness{M: m, Kind: KindUndefined, Snaps: snaps}
		case rayOverflow:
			return Witness{M: m, Kind: KindOverflow, Snaps: snaps}
		}
		snaps = append(snaps, next)
		if stop == rayHalt {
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
		y, z = y2, z2
		q, h = next.Q, next.H
	}
	return Witness{M: m, Kind: KindUndecided, Snaps: snaps}
}

func quadrantBit(r *big.Rat) (int, bool) {
	if r == nil || r.Cmp(ratZero) < 0 || r.Cmp(ratOne) >= 0 {
		return 0, false
	}
	if r.Cmp(ratHalf) >= 0 {
		return 1, true
	}
	return 0, true
}

// decodeDyadic reads a value in [0, 1) whose bits are the half-tape,
// least significant bit first. More than 62 bits is an overflow.
func decodeDyadic(r *big.Rat) (int, bool) {
	if r.Cmp(ratZero) < 0 || r.Cmp(ratOne) >= 0 {
		return 0, false
	}
	x := new(big.Rat).Set(r)
	n := 0
	for i := 0; i < 62; i++ {
		if x.Sign() == 0 {
			return n, true
		}
		x.Mul(x, ratTwo)
		if x.Cmp(ratOne) >= 0 {
			n += 1 << uint(i)
			x.Sub(x, ratOne)
		}
	}
	if x.Sign() == 0 {
		return n, true
	}
	return 0, false
}

// encodeDyadic is the inverse of decodeDyadic on a non-negative int.
func encodeDyadic(n int) *big.Rat {
	if n < 0 {
		panic("encode dyadic")
	}
	r := big.NewRat(0, 1)
	place := big.NewRat(1, 2)
	for n > 0 {
		if n&1 == 1 {
			r.Add(r, place)
		}
		place.Mul(place, ratHalf)
		n >>= 1
	}
	return r
}

func addHead(h, d int) (int, bool) {
	const maxInt = int(^uint(0) >> 1)
	const minInt = -maxInt - 1
	if d > 0 && h > maxInt-d {
		return 0, false
	}
	if d < 0 && h < minInt-d {
		return 0, false
	}
	return h + d, true
}

// applyPiece is one refraction on the dyadic numerators. L and R are the
// half-tapes whose place values are the bits of y and z, least significant
// bit closest to the head. nL and nR must not alias L or R. The shifts are
// the affine laws in refraction: a right move inserts the written bit at
// the head of the left tape and drops the scanned bit, and a left move
// does the mirror.
func applyPiece(p piece, L, R, nL, nR *big.Int) {
	if p.dH == 1 {
		nL.Lsh(L, 1)
		if p.write == 1 {
			nL.SetBit(nL, 0, 1)
		}
		nR.Rsh(R, 1)
		return
	}
	left := L.Bit(0)
	nL.Rsh(L, 1)
	nR.Rsh(R, 1)
	nR.Lsh(nR, 2)
	if p.write == 1 {
		nR.SetBit(nR, 1, 1)
	}
	if left == 1 {
		nR.SetBit(nR, 0, 1)
	}
}

// RayHalt follows the blank-tape ray until it enters an absorber, escapes,
// or has refracted limit times.
//
// Half-tapes stay dyadic integers, so a champion whose tape does not fit
// in a snap still reaches the absorber. Configurations are not stored, and
// this does not search for a cycler or a translated cycler. A ray still in
// flight at the bound is undecided. The BB(5) champions are two such runs;
// the bound has to be at least the halting step.
func RayHalt(m Machine, limit int) (kind Kind, steps, ones int) {
	sc := compileScene(m)
	if sc.noHaltScene() {
		return KindNoHalt, 0, 0
	}
	var buf [2][2]big.Int
	for i := range buf {
		for j := range buf[i] {
			reserveDyadic(&buf[i][j], 32768)
		}
	}
	cur := 0
	q := 0
	for steps < limit {
		if q < 0 || q >= sc.n {
			return KindOverflow, steps, 0
		}
		L := &buf[cur][0]
		R := &buf[cur][1]
		left := int(L.Bit(0))
		sym := int(R.Bit(0))
		p := sc.pieces[((q*2+left)*2 + sym)]
		if !p.defined {
			return KindUndefined, steps, 0
		}
		next := 1 - cur
		applyPiece(p, L, R, &buf[next][0], &buf[next][1])
		cur = next
		q = p.next
		steps++
		if p.absorb {
			return KindHalt, steps, popcountBig(&buf[cur][0]) + popcountBig(&buf[cur][1])
		}
	}
	return KindUndecided, steps, 0
}

// reserveDyadic gives z room for a half-tape of n bits and then clears it.
func reserveDyadic(z *big.Int, n int) {
	z.SetBit(z, n, 1)
	z.SetUint64(0)
}

func popcountBig(x *big.Int) int {
	n := 0
	for _, w := range x.Bits() {
		n += bits.OnesCount(uint(w))
	}
	return n
}
