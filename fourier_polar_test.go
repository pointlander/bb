// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"strings"
	"testing"
)

func TestPolarChampion(t *testing.T) {
	m := MustParse("1RB1LB_1LA1RZ")
	text := PolarTrain(m)
	for _, line := range []string{
		"polarization bench for 1RB1LB_1LA1RZ",
		"state: H is slab A, V is slab B; a PBS reads it; the halt port is a photodiode",
		"normalizer: the live arm rotates onto s before the gratings; s is horizontal",
		"mask: knife at 1/2, boundary in the 1-port",
		"start: H, y = 0, z = 0",
		"  leftBit=0 symbol=0: PBS pass H, stop V; normalizer HWP 0 onto s; y lens f1=2 f2=1, grating order +1, Λ/λ=2, shift 1/2; z lens f1=1 f2=2, grating order 0; waveplate HWP 45 writes V; head + 1; route V",
		"  leftBit=1 symbol=0: PBS pass V, stop H; normalizer HWP 45 onto s; y lens f1=1 f2=2, grating order -1, Λ/λ=2, shift -1; z lens f1=2 f2=1, grating order +1, Λ/λ=4/3, shift 3/4; waveplate HWP 0 writes H; head - 1; route H",
		"  leftBit=0 symbol=1: PBS pass V, stop H; normalizer HWP 45 onto s; y lens f1=2 f2=1, grating order +1, Λ/λ=2, shift 1/2; z lens f1=1 f2=2, grating order -1, Λ/λ=2, shift -1; head + 1; photodiode",
	} {
		if !strings.Contains(text, line) {
			t.Fatalf("missing %q\ntrain:\n%s", line, text)
		}
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "photodiode") && strings.Contains(line, "waveplate") {
			t.Fatalf("halt arm writes a polarization: %s", line)
		}
	}

	early, ok := PolarTrace(m, 5)
	if !ok || early.Kind != KindUndecided {
		t.Fatalf("five stages: %s ok=%v", early.Kind, ok)
	}
	w, ok := PolarTrace(m, 6)
	if !ok || w.Kind != KindHalt || w.Steps() != 6 || w.Ones != 4 {
		t.Fatalf("bench %s steps=%d ones=%d ok=%v", w.Kind, w.Steps(), w.Ones, ok)
	}
	fourier := FourierTrace(m, 6)
	if fourier.Kind != w.Kind || fourier.Steps() != w.Steps() || fourier.Ones != w.Ones || len(fourier.Snaps) != len(w.Snaps) {
		t.Fatalf("fourier %s steps=%d ones=%d", fourier.Kind, fourier.Steps(), fourier.Ones)
	}
	for i := range w.Snaps {
		if w.Snaps[i] != fourier.Snaps[i] {
			t.Fatalf("snap %d: polar %+v fourier %+v", i, w.Snaps[i], fourier.Snaps[i])
		}
	}
	if _, _, err := w.Check(); err != nil {
		t.Fatal(err)
	}

	line, ok := PolarLine(m, 6)
	if !ok {
		t.Fatal(line)
	}
	for _, part := range []string{
		"polarization line for 1RB1LB_1LA1RZ",
		"wired in a line, one live quadrant each",
		"stage 1: PBS pass H, stop V; normalizer HWP 0 onto s",
		"stage 2: PBS pass V, stop H; normalizer HWP 45 onto s; y lens f1=1 f2=2, grating order -1, Λ/λ=2, shift -1; z lens f1=2 f2=1, grating order +1, Λ/λ=4/3, shift 3/4; waveplate HWP 0 writes H; head - 1",
		"  mask boundary y in the 1-port",
		"  spot (1/2, 0) → (0, 3/4)",
		"stage 6: PBS pass V, stop H; normalizer HWP 45 onto s; y lens f1=2 f2=1, grating order +1, Λ/λ=2, shift 1/2; z lens f1=1 f2=2, grating order -1, Λ/λ=2, shift -1; head + 1; photodiode",
		"  spot (1/2, 7/8) → (3/4, 3/4)",
		"detector after 6 stages. Spot (3/4, 3/4) decodes to 4 ones.",
	} {
		if !strings.Contains(line, part) {
			t.Fatalf("missing %q\nline:\n%s", part, line)
		}
	}
	if got := strings.Count(line, "mask boundary y in the 1-port"); got != 2 {
		t.Fatalf("boundary hits %d\n%s", got, line)
	}
	if strings.Contains(line, "mask boundary z") {
		t.Fatalf("z knife:\n%s", line)
	}
	short, ok := PolarLine(m, 5)
	if !ok || !strings.Contains(short, "in flight after 5 stages") {
		t.Fatalf("short line:\n%s", short)
	}
}

func TestPolarBenchFit(t *testing.T) {
	wide := MustParse("1RB1RZ_1LB0RC_1LC1LA")
	text := PolarTrain(wide)
	if !strings.Contains(text, "bench: two polarizations, this machine has 3 running states") {
		t.Fatal(text)
	}
	if _, ok := PolarTrace(wide, 8); ok {
		t.Fatal("three states fit one PBS")
	}
	if line, ok := PolarLine(wide, 8); ok || !strings.Contains(line, "3 running states") {
		t.Fatal(line)
	}

	open := MustParse("1RB1LB_1LA1LA")
	w, ok := PolarTrace(open, 0)
	if !ok || w.Kind != KindNoHalt {
		t.Fatalf("no photodiode: %s", w.Kind)
	}
	line, ok := PolarLine(open, 0)
	if !ok || !strings.Contains(line, "no photodiode: every arm writes a polarization") {
		t.Fatal(line)
	}

	partial := MustParse("1RB---_------")
	if !strings.Contains(PolarTrain(partial), "escape") {
		t.Fatal(PolarTrain(partial))
	}
	w, ok = PolarTrace(partial, 8)
	if !ok || w.Kind != KindUndefined {
		t.Fatalf("escape: %s", w.Kind)
	}
}
