// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"math/big"
	"strings"
)

// A polarization bench is the Fourier cascade with the state carried
// by the beam.
//
// Horizontal is slab A and vertical is slab B. A PBS reads that bit
// and dumps the orthogonal arm. The live arm then hits a half-wave
// plate that rotates it onto s, the horizontal polarization the blazed
// gratings are cut for. The telescope and one transmitted order move
// the tape spot. A second half-wave plate writes the next polarization.
// A halt transition ends on a photodiode; halt is not a third
// polarization. The image-plane knife sits at 1/2 and the boundary
// belongs to the 1-port, so a point spot on the edge takes that port.
//
// Two linear polarizations label two running states. A machine with
// any other number of states does not fit this bench. The blank-tape
// path is wired as a line of the quadrants that path enters, one live
// arm each, so the stages do not overlay images. Building the arm menu
// reads the transition table and does not propagate the spot. This is
// exact geometric optics of one order. A spot of nonzero width on the
// knife is outside the model, and the bench is not a decision
// procedure for arbitrary machines.

// sPlate is the half-wave plate between s and polarization pol.
// s is horizontal, so H is the identity setting and V is a fast axis
// at 45°, which swaps H and V.
func sPlate(pol int) string {
	if pol == 0 {
		return "HWP 0"
	}
	return "HWP 45"
}

func polName(pol int) string {
	if pol == 0 {
		return "H"
	}
	return "V"
}

func headStep(dH int) string {
	if dH < 0 {
		return fmt.Sprintf("head - %d", -dH)
	}
	return fmt.Sprintf("head + %d", dH)
}

// PolarTrain is the arm menu. Each running state is one PBS port, and
// each quadrant of that port is one grating arm. Building it does not
// propagate the spot.
func PolarTrain(m Machine) string {
	var b strings.Builder
	fmt.Fprintf(&b, "polarization bench for %s\n", m)
	b.WriteString("state: H is slab A, V is slab B; a PBS reads it; the halt port is a photodiode\n")
	b.WriteString("normalizer: the live arm rotates onto s before the gratings; s is horizontal\n")
	b.WriteString("gratings: one transmitted order, shift = f2 * λ / Λ; other orders blocked\n")
	b.WriteString("mask: knife at 1/2, boundary in the 1-port\n")
	if m.N != 2 {
		fmt.Fprintf(&b, "bench: two polarizations, this machine has %d running states\n", m.N)
		return b.String()
	}
	b.WriteString("start: H, y = 0, z = 0\n")
	sc := compileScene(m)
	for q := 0; q < m.N; q++ {
		fmt.Fprintf(&b, "slab %c\n", stateLetter(q, m.N))
		for left := 0; left < 2; left++ {
			for sym := 0; sym < 2; sym++ {
				p := sc.pieces[((q*2+left)*2 + sym)]
				fmt.Fprintf(&b, "  leftBit=%d symbol=%d: ", left, sym)
				b.WriteString(polarArmText(p, q))
				b.WriteByte('\n')
			}
		}
	}
	return b.String()
}

func polarArmText(p piece, pol int) string {
	if !p.defined {
		return "escape"
	}
	o, ok := opticOf(p)
	if !ok {
		return "not a telescope and grating"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "PBS pass %s, stop %s; normalizer %s onto s; y %s; z %s",
		polName(pol), polName(1-pol), sPlate(pol), o.y, o.z)
	if o.absorb {
		fmt.Fprintf(&b, "; %s; photodiode", headStep(p.dH))
		return b.String()
	}
	fmt.Fprintf(&b, "; waveplate %s writes %s; %s; route %s",
		sPlate(o.next), polName(o.next), headStep(p.dH), polName(o.next))
	return b.String()
}

// PolarTrace propagates the blank-tape spot through the bench.
// The second result is false when the machine does not fit two
// polarizations; the witness is then not a certificate.
func PolarTrace(m Machine, limit int) (Witness, bool) {
	_, w, ok := polarRun(m, limit)
	return w, ok
}

// PolarLine is the blank-tape path wired as successive stages.
func PolarLine(m Machine, limit int) (string, bool) {
	line, _, ok := polarRun(m, limit)
	return line, ok
}

func polarRun(m Machine, limit int) (string, Witness, bool) {
	var b strings.Builder
	fmt.Fprintf(&b, "polarization line for %s\n", m)
	if m.N != 2 {
		fmt.Fprintf(&b, "bench: two polarizations, this machine has %d running states\n", m.N)
		return b.String(), Witness{M: m, Kind: KindUndecided}, false
	}
	b.WriteString("wired in a line, one live quadrant each\n")
	sc := compileScene(m)
	if sc.noHaltScene() {
		b.WriteString("no photodiode: every arm writes a polarization\n")
		return b.String(), Witness{M: m, Kind: KindNoHalt}, true
	}
	y := big.NewRat(0, 1)
	z := big.NewRat(0, 1)
	snaps := []Snap{{Q: 0, H: 0, L: 0, R: 0}}
	q, h := 0, 0
	for n := 1; n <= limit; n++ {
		left, okL := quadrantBit(y)
		sym, okS := quadrantBit(z)
		if !okL || !okS || q < 0 || q >= sc.n {
			return b.String(), Witness{M: m, Kind: KindOverflow, Snaps: snaps}, true
		}
		p := sc.pieces[((q*2+left)*2 + sym)]
		if !p.defined {
			b.WriteString("escape\n")
			return b.String(), Witness{M: m, Kind: KindUndefined, Snaps: snaps}, true
		}
		o, ok := opticOf(p)
		if !ok {
			return b.String(), Witness{M: m, Kind: KindOverflow, Snaps: snaps}, true
		}
		y2, z2 := o.deflect(y, z)
		h2, okH := addHead(h, p.dH)
		if !okH {
			return b.String(), Witness{M: m, Kind: KindOverflow, Snaps: snaps}, true
		}
		fmt.Fprintf(&b, "stage %d: %s\n", n, polarArmText(p, q))
		if y.Cmp(ratHalf) == 0 {
			b.WriteString("  mask boundary y in the 1-port\n")
		}
		if z.Cmp(ratHalf) == 0 {
			b.WriteString("  mask boundary z in the 1-port\n")
		}
		fmt.Fprintf(&b, "  spot (%s, %s) → (%s, %s)\n", y.RatString(), z.RatString(), y2.RatString(), z2.RatString())
		L, okY := decodeDyadic(y2)
		R, okZ := decodeDyadic(z2)
		if !okY || !okZ {
			return b.String(), Witness{M: m, Kind: KindOverflow, Snaps: snaps}, true
		}
		next := Snap{Q: o.next, H: h2, L: L, R: R}
		snaps = append(snaps, next)
		if o.absorb {
			fmt.Fprintf(&b, "detector after %d stages. Spot (%s, %s) decodes to %d ones.\n",
				n, y2.RatString(), z2.RatString(), next.Ones())
			return b.String(), Witness{M: m, Kind: KindHalt, Snaps: snaps, Ones: next.Ones()}, true
		}
		y, z = y2, z2
		q, h = next.Q, next.H
	}
	fmt.Fprintf(&b, "in flight after %d stages\n", limit)
	return b.String(), Witness{M: m, Kind: KindUndecided, Snaps: snaps}, true
}
