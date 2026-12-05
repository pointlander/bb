// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"math"
	"math/cmplx"
)

// maxDiQASpins is the largest glass DiQA will evolve. The statevector
// holds one complex amplitude per basis state of every spin, ancillas
// included.
const maxDiQASpins = 16

// DiQA runs discretized quantum annealing on every spin of the glass,
// ancillas included. steps is the Trotter number p and must be at least 2.
// tau is the positive step in the second-order Trotter angles of Willsch et al.
//
//	s_k = (k-1)/(p-1)
//	A(s) = 1-s, B(s) = s
//	β_k = -τ (A(s_{k+1})+A(s_k))/2 for k < p, and β_p = -τ A(s_p)/2
//	γ_k = τ B(s_k)
//
// Layer k applies exp(-i γ_k H_C) and then exp(-i β_k H_D). H_D is the
// sum of σ^x. H_C is the problem Hamiltonian with fields H4/4 and
// couplings J4/4, divided by the largest |h| or |J| so the largest
// coefficient has magnitude 1. A constant Hamiltonian returns every spin +1.
//
// The returned spins are the most likely computational-basis state.
// Bit value 0 is spin +1 and bit value 1 is spin -1, the same map as
// Energy. The lowest index wins a tie. The energy is the original integer
// penalty of those spins, so it is an upper bound on the ground penalty.
// Solve enumerates that ground penalty exactly.
func (g Glass) DiQA(steps int, tau float64) (spins []int8, energy int64, err error) {
	spins, energy, _, err = g.diqa(steps, tau)
	return spins, energy, err
}

func (g Glass) diqa(steps int, tau float64) (spins []int8, energy int64, peak float64, err error) {
	if steps < 2 {
		return nil, 0, 0, fmt.Errorf("DiQA needs at least 2 steps, got %d", steps)
	}
	if !(tau > 0) || math.IsInf(tau, 0) {
		return nil, 0, 0, fmt.Errorf("DiQA step must be positive, got %v", tau)
	}
	n := g.spins()
	if n > maxDiQASpins {
		return nil, 0, 0, fmt.Errorf("%d spins exceeds the DiQA statevector bound of %d", n, maxDiQASpins)
	}
	if err := g.couplingShape(); err != nil {
		return nil, 0, 0, err
	}
	scale := g.diqaScale()
	if scale == 0 {
		s := make([]int8, n)
		for i := range s {
			s[i] = 1
		}
		e, err := g.Energy(s)
		return s, e, 1, err
	}
	beta, gamma := diqaAngles(steps, tau)
	diag := g.problemDiag(scale)
	amp := make([]complex128, 1<<uint(n))
	norm := 1 / math.Sqrt(float64(len(amp)))
	for i := range amp {
		amp[i] = complex(norm, 0)
	}
	for k := range beta {
		applyProblem(amp, diag, gamma[k])
		applyMixer(amp, n, beta[k])
	}
	spins, peak, err = modeSpins(amp, n)
	if err != nil {
		return nil, 0, 0, err
	}
	energy, err = g.Energy(spins)
	return spins, energy, peak, err
}

func (g Glass) couplingShape() error {
	n := g.spins()
	if len(g.J4) != n {
		return fmt.Errorf("ising couplings: %d rows for %d spins", len(g.J4), n)
	}
	for i := range g.J4 {
		if len(g.J4[i]) != n {
			return fmt.Errorf("ising couplings: row %d has %d entries", i, len(g.J4[i]))
		}
	}
	return nil
}

// diqaScale is the largest |h_i| or |J_ij| of the unscaled problem
// Hamiltonian. The stored fields are four times those coefficients.
func (g Glass) diqaScale() float64 {
	n := g.spins()
	var scale int64
	for i := 0; i < n; i++ {
		if a := absInt64(g.H4[i]); a > scale {
			scale = a
		}
		for j := i + 1; j < n; j++ {
			if a := absInt64(g.J4[i][j]); a > scale {
				scale = a
			}
		}
	}
	return float64(scale) / 4
}

func absInt64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func diqaAngles(steps int, tau float64) (beta, gamma []float64) {
	den := float64(steps - 1)
	beta = make([]float64, steps)
	gamma = make([]float64, steps)
	for k := 1; k <= steps; k++ {
		s := float64(k-1) / den
		a := 1 - s
		gamma[k-1] = tau * s
		if k == steps {
			beta[k-1] = -tau * a / 2
			continue
		}
		aNext := 1 - float64(k)/den
		beta[k-1] = -tau * (aNext + a) / 2
	}
	return beta, gamma
}

// problemDiag is the eigenvalue of the rescaled H_C on each basis state.
// Basis bit 1 means spin -1, which is the σ^z eigenvalue -1.
func (g Glass) problemDiag(scale float64) []float64 {
	n := g.spins()
	diag := make([]float64, 1<<uint(n))
	for i := 0; i < n; i++ {
		h := float64(g.H4[i]) / 4 / scale
		if h == 0 {
			continue
		}
		bit := 1 << uint(i)
		for x := range diag {
			if x&bit == 0 {
				diag[x] += h
			} else {
				diag[x] -= h
			}
		}
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			coup := float64(g.J4[i][j]) / 4 / scale
			if coup == 0 {
				continue
			}
			bi := 1 << uint(i)
			bj := 1 << uint(j)
			for x := range diag {
				same := (x&bi == 0) == (x&bj == 0)
				if same {
					diag[x] += coup
				} else {
					diag[x] -= coup
				}
			}
		}
	}
	return diag
}

func applyProblem(amp []complex128, diag []float64, gamma float64) {
	if gamma == 0 {
		return
	}
	for x, eig := range diag {
		amp[x] *= cmplx.Exp(complex(0, -gamma*eig))
	}
}

// applyMixer multiplies by exp(-i β σ^x) on every spin.
// exp(-i β σ^x) = cos(β) I - i sin(β) σ^x.
func applyMixer(amp []complex128, n int, beta float64) {
	if beta == 0 {
		return
	}
	c := complex(math.Cos(beta), 0)
	off := complex(0, -math.Sin(beta)) // -i sin(β)
	dim := len(amp)
	for q := 0; q < n; q++ {
		step := 1 << uint(q)
		for base := 0; base < dim; base += step << 1 {
			for k := 0; k < step; k++ {
				i0 := base + k
				i1 := i0 + step
				a0 := amp[i0]
				a1 := amp[i1]
				amp[i0] = c*a0 + off*a1
				amp[i1] = off*a0 + c*a1
			}
		}
	}
}

// modeSpins returns the most probable basis state. The lowest index wins
// when two probabilities compare equal.
func modeSpins(amp []complex128, n int) ([]int8, float64, error) {
	var sum float64
	best := 0
	bestP := -1.0
	for i, a := range amp {
		p := real(a)*real(a) + imag(a)*imag(a)
		sum += p
		if p > bestP {
			bestP = p
			best = i
		}
	}
	if math.IsNaN(sum) || math.Abs(sum-1) > 1e-6 {
		return nil, 0, fmt.Errorf("DiQA state norm is %g", sum)
	}
	s := make([]int8, n)
	for q := range s {
		if best&(1<<uint(q)) == 0 {
			s[q] = 1
		} else {
			s[q] = -1
		}
	}
	return s, bestP, nil
}
