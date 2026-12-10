// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"math/big"
	"strings"
)

// A Fourier cascade is the slab ray realized as coherent 4f stages.
//
// The spot coordinates (y, z) are the image-plane position in the unit
// square. Each quadrant of a slab is one stage compiled from that
// transition. A telescope of focal lengths f1, f2 magnifies by f2/f1.
// A grating in the Fourier plane shifts the image by one transmitted
// order, shift = f2·λ/Λ; an aperture blocks the other orders. The
// image-plane mask reads the leading bits, with the boundary y = 1/2
// and z = 1/2 included in the 1-port. The next slab is the port the
// transition names. The absorber is the halt-port detector.
//
// The cascade is exact geometric optics of that single order. A
// diffraction-limited spot centered on the knife edge is outside this
// model. compile of the stages reads the transition table and does not
// run the machine.

// An axisOptic is the telescope and the transmitted grating order on
// one image coordinate.
type axisOptic struct {
	f1, f2 *big.Rat
	order  int
	period *big.Rat // Λ/λ of the transmitted order; nil when order is 0
	mag    *big.Rat
	shift  *big.Rat
}

// A stageOptic is one quadrant of the cascade.
type stageOptic struct {
	defined bool
	absorb  bool
	next    int
	y, z    axisOptic
}

func opticOf(p piece) (stageOptic, bool) {
	if !p.defined || p.yy == nil || p.zz == nil || p.yz == nil || p.zy == nil {
		return stageOptic{}, false
	}
	if p.yz.Sign() != 0 || p.zy.Sign() != 0 || p.yy.Sign() <= 0 || p.zz.Sign() <= 0 {
		return stageOptic{}, false
	}
	return stageOptic{
		defined: true,
		absorb:  p.absorb,
		next:    p.next,
		y:       axisOf(p.yy, p.yb),
		z:       axisOf(p.zz, p.zb),
	}, true
}

func axisOf(mag, shift *big.Rat) axisOptic {
	f1, f2 := focalPair(mag)
	order, period := gratingOf(shift, f2)
	return axisOptic{f1: f1, f2: f2, order: order, period: period, mag: mag, shift: shift}
}

// focalPair writes M = f2/f1 in lowest positive integers.
func focalPair(m *big.Rat) (f1, f2 *big.Rat) {
	f1 = new(big.Rat).SetInt(m.Denom())
	f2 = new(big.Rat).SetInt(new(big.Int).Abs(m.Num()))
	return f1, f2
}

// gratingOf is the Fourier-plane grating whose first transmitted order
// shifts the image by shift after a lens of focal length f2.
// shift = f2·λ/Λ, so Λ/λ = f2/|shift|. A zero shift is an empty
// Fourier plane, order 0.
func gratingOf(shift, f2 *big.Rat) (order int, period *big.Rat) {
	if shift.Sign() == 0 {
		return 0, nil
	}
	order = 1
	if shift.Sign() < 0 {
		order = -1
	}
	period = new(big.Rat).Quo(f2, new(big.Rat).Abs(shift))
	return order, period
}

// deflect is one telescope and one transmitted order on each axis.
func (o stageOptic) deflect(y, z *big.Rat) (y2, z2 *big.Rat) {
	y2 = new(big.Rat).Mul(o.y.mag, y)
	y2.Add(y2, o.y.shift)
	z2 = new(big.Rat).Mul(o.z.mag, z)
	z2.Add(z2, o.z.shift)
	return y2, z2
}

func (a axisOptic) String() string {
	s := fmt.Sprintf("lens f1=%s f2=%s", a.f1.RatString(), a.f2.RatString())
	if a.order == 0 {
		return s + ", grating order 0"
	}
	return s + fmt.Sprintf(", grating order %+d, Λ/λ=%s, shift %s", a.order, a.period.RatString(), a.shift.RatString())
}

// FourierTrain is the cascade prescription. Building it does not
// propagate the spot.
func FourierTrain(m Machine) string {
	sc := compileScene(m)
	var b strings.Builder
	fmt.Fprintf(&b, "Fourier cascade for %s\n", m)
	b.WriteString("field: image-plane spot (y, z) in [0, 1)\n")
	b.WriteString("mask: left bit 1 when y >= 1/2, symbol 1 when z >= 1/2, boundary in the 1-port\n")
	b.WriteString("grating: Fourier plane, one transmitted order, shift = f2 * λ / Λ; other orders blocked\n")
	b.WriteString("start: slab A, y = 0, z = 0\n")
	for q := 0; q < m.N; q++ {
		fmt.Fprintf(&b, "slab %c\n", stateLetter(q, m.N))
		for left := 0; left < 2; left++ {
			for sym := 0; sym < 2; sym++ {
				p := sc.pieces[((q*2+left)*2 + sym)]
				fmt.Fprintf(&b, "  leftBit=%d symbol=%d: ", left, sym)
				if !p.defined {
					b.WriteString("escape\n")
					continue
				}
				o, ok := opticOf(p)
				if !ok {
					b.WriteString("not a telescope and grating\n")
					continue
				}
				dest := "absorber"
				if !o.absorb {
					dest = fmt.Sprintf("slab %c", stateLetter(o.next, m.N))
				}
				defl := fmt.Sprintf("head + %d", p.dH)
				if p.dH < 0 {
					defl = fmt.Sprintf("head - %d", -p.dH)
				}
				fmt.Fprintf(&b, "y %s; z %s; %s; route %s\n", o.y, o.z, defl, dest)
			}
		}
	}
	return b.String()
}

// FourierTrace propagates the blank-tape spot through the cascade for
// at most limit stages. The mask chooses the quadrant, and the
// telescope and the transmitted grating order move the spot. Hitting
// the halt-port detector is halt.
func FourierTrace(m Machine, limit int) Witness {
	sc := compileScene(m)
	if sc.noHaltScene() {
		return Witness{M: m, Kind: KindNoHalt}
	}
	y := big.NewRat(0, 1)
	z := big.NewRat(0, 1)
	snaps := []Snap{{Q: 0, H: 0, L: 0, R: 0}}
	q, h := 0, 0
	for t := 0; t < limit; t++ {
		left, okL := quadrantBit(y)
		sym, okS := quadrantBit(z)
		if !okL || !okS || q < 0 || q >= sc.n {
			return Witness{M: m, Kind: KindOverflow, Snaps: snaps}
		}
		p := sc.pieces[((q*2+left)*2 + sym)]
		if !p.defined {
			return Witness{M: m, Kind: KindUndefined, Snaps: snaps}
		}
		o, ok := opticOf(p)
		if !ok {
			return Witness{M: m, Kind: KindOverflow, Snaps: snaps}
		}
		y2, z2 := o.deflect(y, z)
		h2, okH := addHead(h, p.dH)
		if !okH {
			return Witness{M: m, Kind: KindOverflow, Snaps: snaps}
		}
		L, okY := decodeDyadic(y2)
		R, okZ := decodeDyadic(z2)
		if !okY || !okZ {
			return Witness{M: m, Kind: KindOverflow, Snaps: snaps}
		}
		next := Snap{Q: o.next, H: h2, L: L, R: R}
		snaps = append(snaps, next)
		if o.absorb {
			return Witness{M: m, Kind: KindHalt, Snaps: snaps, Ones: next.Ones()}
		}
		y, z = y2, z2
		q, h = next.Q, next.H
	}
	return Witness{M: m, Kind: KindUndecided, Snaps: snaps}
}
