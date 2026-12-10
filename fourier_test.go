// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"math/big"
	"os"
	"strings"
	"testing"
)

func TestFourierChampion(t *testing.T) {
	m := MustParse("1RB1LB_1LA1RZ")
	text := FourierTrain(m)
	for _, line := range []string{
		"Fourier cascade for 1RB1LB_1LA1RZ",
		"mask: left bit 1 when y >= 1/2, symbol 1 when z >= 1/2, boundary in the 1-port",
		"grating: Fourier plane, one transmitted order, shift = f2 * λ / Λ; other orders blocked",
		"  leftBit=0 symbol=0: y lens f1=2 f2=1, grating order +1, Λ/λ=2, shift 1/2; z lens f1=1 f2=2, grating order 0; head + 1; route slab B",
		"  leftBit=1 symbol=1: y lens f1=1 f2=2, grating order -1, Λ/λ=2, shift -1; z lens f1=2 f2=1, grating order +1, Λ/λ=2, shift 1/2; head - 1; route slab B",
		"  leftBit=0 symbol=0: y lens f1=1 f2=2, grating order 0; z lens f1=2 f2=1, grating order +1, Λ/λ=4, shift 1/4; head - 1; route slab A",
		"  leftBit=1 symbol=0: y lens f1=1 f2=2, grating order -1, Λ/λ=2, shift -1; z lens f1=2 f2=1, grating order +1, Λ/λ=4/3, shift 3/4; head - 1; route slab A",
		"  leftBit=0 symbol=1: y lens f1=2 f2=1, grating order +1, Λ/λ=2, shift 1/2; z lens f1=1 f2=2, grating order -1, Λ/λ=2, shift -1; head + 1; route absorber",
	} {
		if !strings.Contains(text, line) {
			t.Fatalf("missing %q\ntrain:\n%s", line, text)
		}
	}

	sc := compileScene(m)
	for q := 0; q < m.N; q++ {
		for left := 0; left < 2; left++ {
			for sym := 0; sym < 2; sym++ {
				p := sc.pieces[((q*2+left)*2 + sym)]
				o, ok := opticOf(p)
				if !ok {
					t.Fatalf("slab %d quadrant %d %d", q, left, sym)
				}
				checkGrating(t, o.y)
				checkGrating(t, o.z)
			}
		}
	}

	if got := FourierTrace(m, 5); got.Kind != KindUndecided {
		t.Fatalf("five stages: %s", got.Kind)
	}
	w := FourierTrace(m, 6)
	if w.Kind != KindHalt || w.Steps() != 6 || w.Ones != 4 {
		t.Fatalf("cascade %s steps=%d ones=%d", w.Kind, w.Steps(), w.Ones)
	}
	want := []Snap{
		{Q: 0, H: 0, L: 0, R: 0},
		{Q: 1, H: 1, L: 1, R: 0},
		{Q: 0, H: 0, L: 0, R: 3},
		{Q: 1, H: -1, L: 0, R: 6},
		{Q: 0, H: -2, L: 0, R: 14},
		{Q: 1, H: -1, L: 1, R: 7},
		{Q: 2, H: 0, L: 3, R: 3},
	}
	wantY := []string{"0", "1/2", "0", "0", "0", "1/2", "3/4"}
	wantZ := []string{"0", "0", "3/4", "3/8", "7/16", "7/8", "3/4"}
	if len(w.Snaps) != len(want) {
		t.Fatalf("snaps %d", len(w.Snaps))
	}
	y := big.NewRat(0, 1)
	z := big.NewRat(0, 1)
	for i, snap := range want {
		if w.Snaps[i] != snap {
			t.Fatalf("snap %d: %+v, want %+v", i, w.Snaps[i], snap)
		}
		if y.RatString() != wantY[i] || z.RatString() != wantZ[i] {
			t.Fatalf("spot %d: (%s, %s), want (%s, %s)", i, y.RatString(), z.RatString(), wantY[i], wantZ[i])
		}
		if i == len(want)-1 {
			break
		}
		left, okL := quadrantBit(y)
		sym, okS := quadrantBit(z)
		if !okL || !okS {
			t.Fatalf("mask %d", i)
		}
		// The champion sits on y = 1/2 at the input of stage 2 and stage 6.
		if (i == 1 || i == 5) && left != 1 {
			t.Fatalf("boundary spot %d classified as left bit %d", i, left)
		}
		o, ok := opticOf(sc.pieces[((snap.Q*2+left)*2 + sym)])
		if !ok {
			t.Fatalf("stage %d", i)
		}
		y, z = o.deflect(y, z)
	}
	if y.Cmp(big.NewRat(3, 4)) != 0 || z.Cmp(big.NewRat(3, 4)) != 0 {
		t.Fatalf("detector spot (%s, %s)", y.RatString(), z.RatString())
	}

	sol := Trace(m, 6)
	if sol.Kind != w.Kind || sol.Steps() != w.Steps() || sol.Ones != w.Ones || len(sol.Snaps) != len(w.Snaps) {
		t.Fatalf("trace %s steps=%d ones=%d", sol.Kind, sol.Steps(), sol.Ones)
	}
	for i := range w.Snaps {
		if w.Snaps[i] != sol.Snaps[i] {
			t.Fatalf("snap %d: cascade %+v trace %+v", i, w.Snaps[i], sol.Snaps[i])
		}
	}
	sys, solution := w.System()
	if ok, msg := sys.Satisfied(solution); !ok {
		t.Fatal(msg)
	}
	if _, _, err := w.Check(); err != nil {
		t.Fatal(err)
	}
}

func checkGrating(t *testing.T, a axisOptic) {
	t.Helper()
	ratio := new(big.Rat).Quo(a.f2, a.f1)
	if ratio.Cmp(a.mag) != 0 {
		t.Fatalf("f2/f1 = %s, magnification %s", ratio.RatString(), a.mag.RatString())
	}
	if a.order == 0 {
		if a.shift.Sign() != 0 || a.period != nil {
			t.Fatalf("empty Fourier plane has shift %s", a.shift.RatString())
		}
		return
	}
	got := new(big.Rat).Quo(a.f2, a.period)
	if a.order < 0 {
		got.Neg(got)
	}
	if got.Cmp(a.shift) != 0 {
		t.Fatalf("f2·λ/Λ = %s, shift %s, order %d", got.RatString(), a.shift.RatString(), a.order)
	}
}

func TestFourierEscapeAndNoAbsorber(t *testing.T) {
	open := MustParse("1RB1LB_1LA1LA")
	if !strings.Contains(FourierTrain(open), "grating order") {
		t.Fatal(FourierTrain(open))
	}
	if got := FourierTrace(open, 0); got.Kind != KindNoHalt {
		t.Fatalf("no absorber: %s", got.Kind)
	}
	partial := MustParse("1RB---_------")
	if got := FourierTrace(partial, 8); got.Kind != KindUndefined {
		t.Fatalf("escape: %s", got.Kind)
	}
	if !strings.Contains(FourierTrain(partial), "escape") {
		t.Fatal(FourierTrain(partial))
	}
}

func TestFourierDiagram(t *testing.T) {
	m := MustParse("1RB1LB_1LA1RZ")
	page := FourierHTML(m)
	for _, s := range []string{
		"Fourier cascade for 1RB1LB_1LA1RZ",
		"Halt-port detector after 6 stages. Spot (3/4, 3/4) decodes to 4 ones.",
		"spot (0, 0) → (1/2, 0)",
		"spot (1/2, 0) → (0, 3/4)",
		"spot (0, 3/4) → (0, 3/8)",
		"spot (0, 3/8) → (0, 7/16)",
		"spot (0, 7/16) → (1/2, 7/8)",
		"spot (1/2, 7/8) → (3/4, 3/4)",
		`data-period="2" data-order="+1" data-teeth="4"`,
		`data-period="2" data-order="-1" data-teeth="4"`,
		`data-period="4" data-order="+1" data-teeth="2"`,
		`data-period="4/3" data-order="+1" data-teeth="6"`,
		`data-order="0" data-teeth="0"`,
		"head + 1 · absorber",
	} {
		if !strings.Contains(page, s) {
			t.Fatalf("missing %q", s)
		}
	}
	if err := os.WriteFile("fourier.html", []byte(page), 0644); err != nil {
		t.Fatal(err)
	}
}
