// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"math/big"
	"strings"
	"testing"
)

func TestChampionRay(t *testing.T) {
	m := MustParse("1RB1LB_1LA1RZ")
	text := RayProblem(m)
	for _, line := range []string{
		"ray tracing problem for 1RB1LB_1LA1RZ",
		"question: does the ray enter an absorbing halt slab?",
		"absorbers: 2",
		"escapes: 0",
		"  leftBit=0 symbol=0: y' = 1/2 y + 1/2, z' = 2 z, head' = head + 1, into slab B",
		"  leftBit=0 symbol=1: y' = 2 y, z' = 1/2 z, head' = head - 1, into slab B",
		"  leftBit=1 symbol=0: y' = 1/2 y + 1/2, z' = 2 z, head' = head + 1, into slab B",
		"  leftBit=1 symbol=1: y' = 2 y - 1, z' = 1/2 z + 1/2, head' = head - 1, into slab B",
		"  leftBit=0 symbol=0: y' = 2 y, z' = 1/2 z + 1/4, head' = head - 1, into slab A",
		"  leftBit=0 symbol=1: y' = 1/2 y + 1/2, z' = 2 z - 1, head' = head + 1, into absorber",
		"  leftBit=1 symbol=0: y' = 2 y - 1, z' = 1/2 z + 3/4, head' = head - 1, into slab A",
		"  leftBit=1 symbol=1: y' = 1/2 y + 1/2, z' = 2 z - 1, head' = head + 1, into absorber",
	} {
		if !strings.Contains(text, line+"\n") {
			t.Fatalf("missing %q\nscene:\n%s", line, text)
		}
	}
	if strings.Contains(text, "answer from the scene") {
		t.Fatalf("scene answers the champion without a trace:\n%s", text)
	}

	if got := Trace(m, 0); got.Kind != KindUndecided || len(got.Snaps) != 1 {
		t.Fatalf("untraced champion: %s snaps=%d", got.Kind, len(got.Snaps))
	}
	if got := Trace(m, 5); got.Kind != KindUndecided {
		t.Fatalf("five refractions: %s", got.Kind)
	}

	// Optical coordinates after each refraction, then the decoded tape.
	wantY := []string{"0", "1/2", "0", "0", "0", "1/2", "3/4"}
	wantZ := []string{"0", "0", "3/4", "3/8", "7/16", "7/8", "3/4"}
	want := []Snap{
		{Q: 0, H: 0, L: 0, R: 0},
		{Q: 1, H: 1, L: 1, R: 0},
		{Q: 0, H: 0, L: 0, R: 3},
		{Q: 1, H: -1, L: 0, R: 6},
		{Q: 0, H: -2, L: 0, R: 14},
		{Q: 1, H: -1, L: 1, R: 7},
		{Q: 2, H: 0, L: 3, R: 3},
	}
	sc := compileScene(m)
	y := big.NewRat(0, 1)
	z := big.NewRat(0, 1)
	q, h := 0, 0
	for i := 0; i < 6; i++ {
		next, y2, z2, stop := advance(sc, q, h, y, z)
		if y2.RatString() != wantY[i+1] || z2.RatString() != wantZ[i+1] {
			t.Fatalf("refraction %d: y=%s z=%s, want y=%s z=%s", i+1, y2.RatString(), z2.RatString(), wantY[i+1], wantZ[i+1])
		}
		if next != want[i+1] {
			t.Fatalf("refraction %d: %+v, want %+v", i+1, next, want[i+1])
		}
		if i < 5 && stop != rayGo {
			t.Fatalf("refraction %d stop %d", i+1, stop)
		}
		if i == 5 && stop != rayHalt {
			t.Fatalf("sixth refraction stop %d", stop)
		}
		y, z = y2, z2
		q, h = next.Q, next.H
	}

	w := Trace(m, 6)
	if w.Kind != KindHalt || w.Steps() != 6 || w.Ones != 4 {
		t.Fatalf("ray %s steps=%d ones=%d", w.Kind, w.Steps(), w.Ones)
	}
	if len(w.Snaps) != len(want) {
		t.Fatalf("snaps %d, want %d", len(w.Snaps), len(want))
	}
	for i := range want {
		if w.Snaps[i] != want[i] {
			t.Fatalf("snap %d: %+v, want %+v", i, w.Snaps[i], want[i])
		}
	}
	sol := Solve(m, 6)
	if sol.Kind != KindHalt || sol.Steps() != w.Steps() || sol.Ones != w.Ones || len(sol.Snaps) != len(w.Snaps) {
		t.Fatalf("solve %s steps=%d ones=%d snaps=%d", sol.Kind, sol.Steps(), sol.Ones, len(sol.Snaps))
	}
	for i := range w.Snaps {
		if w.Snaps[i] != sol.Snaps[i] {
			t.Fatalf("snap %d: ray %+v solve %+v", i, w.Snaps[i], sol.Snaps[i])
		}
	}
	sys, solution := w.System()
	if ok, msg := sys.Satisfied(solution); !ok {
		t.Fatal(msg)
	}
	if eqs, unknowns, err := w.Check(); err != nil || eqs != len(sys.Eqs) || unknowns != len(sys.Names) {
		t.Fatalf("check eqs=%d unknowns=%d err=%v, system eqs=%d unknowns=%d",
			eqs, unknowns, err, len(sys.Eqs), len(sys.Names))
	}
	if kind, steps, ones := RayHalt(m, 6); kind != KindHalt || steps != 6 || ones != 4 {
		t.Fatalf("wide ray %s steps=%d ones=%d", kind, steps, ones)
	}
}

func TestRayAgreesWithStep(t *testing.T) {
	m := MustParse("1RB1LB_1LA1RZ")
	sc := compileScene(m)
	for n := 0; n < 128; n++ {
		got := encodeDyadic(n)
		back, ok := decodeDyadic(got)
		if !ok || back != n {
			t.Fatalf("round trip %d: ok=%v back=%d rat=%s", n, ok, back, got.RatString())
		}
	}
	for L := 0; L < 64; L++ {
		for R := 0; R < 64; R++ {
			for q := 0; q < m.N; q++ {
				s := Snap{Q: q, H: L - R - 2, L: L, R: R}
				y, z := encodeDyadic(L), encodeDyadic(R)
				next, _, _, stop := advance(sc, s.Q, s.H, y, z)
				want, err := m.Step(s)
				if err != nil {
					t.Fatalf("step %+v: %v", s, err)
				}
				if stop == rayHalt {
					if want.Q != m.N || next != want {
						t.Fatalf("absorb %+v: ray %+v step %+v", s, next, want)
					}
					continue
				}
				if stop != rayGo || next != want {
					t.Fatalf("fly %+v: stop %d ray %+v step %+v", s, stop, next, want)
				}
			}
		}
	}
}

func TestRayNoAbsorber(t *testing.T) {
	m := MustParse("1RB1LB_1LA1LA")
	text := RayProblem(m)
	const answer = "answer from the scene: there is no absorbing slab, so the ray does not enter one\n"
	if !strings.Contains(text, answer) || !strings.Contains(text, "absorbers: 0\n") {
		t.Fatalf("scene:\n%s", text)
	}
	if got := Trace(m, 0); got.Kind != KindNoHalt {
		t.Fatalf("limit 0: %s", got.Kind)
	}
	if got := Solve(m, 0); got.Kind != KindNoHalt {
		t.Fatalf("solve %s", got.Kind)
	}
}

func TestRayEscape(t *testing.T) {
	m := MustParse("1RB---_------")
	w := Trace(m, 8)
	sol := Solve(m, 8)
	if w.Kind != KindUndefined || sol.Kind != KindUndefined {
		t.Fatalf("ray %s solve %s", w.Kind, sol.Kind)
	}
	if len(w.Snaps) != len(sol.Snaps) {
		t.Fatalf("snaps ray %d solve %d", len(w.Snaps), len(sol.Snaps))
	}
	for i := range w.Snaps {
		if w.Snaps[i] != sol.Snaps[i] {
			t.Fatalf("snap %d: ray %+v solve %+v", i, w.Snaps[i], sol.Snaps[i])
		}
	}
	if !strings.Contains(RayProblem(m), "  leftBit=0 symbol=0: y' = 1/2 y + 1/2, z' = 2 z, head' = head + 1, into slab B\n") {
		t.Fatal(RayProblem(m))
	}
	if !strings.Contains(RayProblem(m), "  leftBit=0 symbol=1: escape\n") {
		t.Fatal(RayProblem(m))
	}
}

func TestBB2RayAgrees(t *testing.T) {
	_, err := EachMachine(2, func(m Machine) error {
		ray := Trace(m, 64)
		sol := Solve(m, 64)
		switch ray.Kind {
		case KindHalt, KindCycler, KindRight, KindLeft, KindNoHalt:
		default:
			t.Fatalf("%s: ray %s", m, ray.Kind)
		}
		switch sol.Kind {
		case KindHalt, KindCycler, KindRight, KindLeft, KindNoHalt:
		default:
			t.Fatalf("%s: solve %s", m, sol.Kind)
		}
		if ray.Kind != sol.Kind || ray.Steps() != sol.Steps() || ray.Ones != sol.Ones ||
			ray.T0 != sol.T0 || ray.T1 != sol.T1 || ray.Lrad != sol.Lrad ||
			len(ray.Snaps) != len(sol.Snaps) {
			t.Fatalf("%s: ray %s steps=%d ones=%d t=%d:%d lrad=%d snaps=%d; solve %s steps=%d ones=%d t=%d:%d lrad=%d snaps=%d",
				m, ray.Kind, ray.Steps(), ray.Ones, ray.T0, ray.T1, ray.Lrad, len(ray.Snaps),
				sol.Kind, sol.Steps(), sol.Ones, sol.T0, sol.T1, sol.Lrad, len(sol.Snaps))
		}
		for i := range ray.Snaps {
			if ray.Snaps[i] != sol.Snaps[i] {
				t.Fatalf("%s snap %d: ray %+v solve %+v", m, i, ray.Snaps[i], sol.Snaps[i])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestWideRayAgreesWithStep(t *testing.T) {
	machines := []string{
		"1RB1LB_1LA1RZ",
		"1RB1RZ_1LB0RC_1LC1LA",
		"1RB1LC_1RC1RB_1RD0LE_1LA1LD_1RZ0LA",
	}
	for _, tm := range machines {
		m := MustParse(tm)
		sc := compileScene(m)
		var L, R, nL, nR big.Int
		for l := 0; l < 32; l++ {
			for r := 0; r < 32; r++ {
				for q := 0; q < m.N; q++ {
					s := Snap{Q: q, H: 0, L: l, R: r}
					want, err := m.Step(s)
					if err != nil {
						t.Fatalf("%s step %+v: %v", tm, s, err)
					}
					p := sc.pieces[((q*2+(l&1))*2 + (r & 1))]
					L.SetInt64(int64(l))
					R.SetInt64(int64(r))
					applyPiece(p, &L, &R, &nL, &nR)
					if !nL.IsInt64() || !nR.IsInt64() || nL.Int64() != int64(want.L) || nR.Int64() != int64(want.R) {
						t.Fatalf("%s %+v: wide L=%s R=%s, step L=%d R=%d", tm, s, nL.String(), nR.String(), want.L, want.R)
					}
					if p.next != want.Q || p.absorb != (want.Q == m.N) {
						t.Fatalf("%s %+v: piece next=%d absorb=%v, step q=%d", tm, s, p.next, p.absorb, want.Q)
					}
				}
			}
		}
	}
}

// Champions only. BB(3) = 21 and Σ(3) = 6. BB(4) = 107 and Σ(4) = 13.
// BB(5) = 47176870 and Σ(5) = 4098. The wide ray is required for BB(5),
// whose half-tapes do not fit in a snap. The smaller champions also agree
// with Trace.
func TestRayChampions(t *testing.T) {
	champs := []struct {
		tm        string
		steps     int
		ones      int
		unbounded bool
	}{
		{"1RB1RZ_1LB0RC_1LC1LA", 21, 5, false},
		{"1RB1RZ_0RC1RB_1LC1LA", 14, 6, false},
		{"1RB1RC_1LC1RZ_1RA0LB", 13, 6, false},
		{"1RB1LC_1LA1RB_1LB1RZ", 13, 6, false},
		{"1RB1RA_1LC1RZ_1RA1LB", 12, 6, false},
		{"1RB1LC_1RC1RZ_1LA0LB", 11, 6, false},
		{"1RB1LB_1LA0LC_1RZ1LD_1RD0RA", 107, 13, false},
		{"1RB0RC_1LA1RA_1RZ1RD_1LD0LB", 96, 13, false},
		{"1RB1LC_1RC1RB_1RD0LE_1LA1LD_1RZ0LA", 47176870, 4098, true},
		{"1RB1RA_1LC1LB_1RA1LD_1RA1LE_1RZ0LC", 11798826, 4098, true},
	}
	for _, row := range champs {
		t.Run(row.tm, func(t *testing.T) {
			t.Parallel()
			m := MustParse(row.tm)
			kind, steps, ones := RayHalt(m, row.steps)
			if kind != KindHalt || steps != row.steps || ones != row.ones {
				t.Fatalf("wide ray %s steps=%d ones=%d, want halt %d %d", kind, steps, ones, row.steps, row.ones)
			}
			if row.unbounded {
				return
			}
			w := Trace(m, row.steps)
			if w.Kind != KindHalt || w.Steps() != row.steps || w.Ones != row.ones {
				t.Fatalf("trace %s steps=%d ones=%d, want halt %d %d", w.Kind, w.Steps(), w.Ones, row.steps, row.ones)
			}
		})
	}
}
