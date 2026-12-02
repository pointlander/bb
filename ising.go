// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"math/bits"
)

// A BitPoly is a multilinear polynomial in bits b_i ∈ {0,1}.
// Monomials are keyed by the bitmask of their factors. Squared bits are
// reduced by b_i^2 = b_i, which is the identity on {0,1}.
type BitPoly struct {
	n int
	c map[uint64]int64
}

func bitConst(n int, c int64) BitPoly {
	p := BitPoly{n: n, c: map[uint64]int64{}}
	if c != 0 {
		p.c[0] = c
	}
	return p
}

func bitVar(n, i int) BitPoly {
	if i < 0 || i >= n || n > 64 {
		panic(fmt.Sprintf("bit %d out of range for %d bits", i, n))
	}
	return BitPoly{n: n, c: map[uint64]int64{uint64(1) << uint(i): 1}}
}

func (p BitPoly) clone() BitPoly {
	out := BitPoly{n: p.n, c: make(map[uint64]int64, len(p.c))}
	for m, c := range p.c {
		out.c[m] = c
	}
	return out
}

func (p BitPoly) Add(q BitPoly) BitPoly {
	if p.n != q.n {
		panic("BitPoly size")
	}
	out := p.clone()
	for m, c := range q.c {
		out.c[m] += c
		if out.c[m] == 0 {
			delete(out.c, m)
		}
	}
	return out
}

func (p BitPoly) Scale(k int64) BitPoly {
	if k == 0 {
		return bitConst(p.n, 0)
	}
	out := p.clone()
	for m, c := range out.c {
		out.c[m] = c * k
	}
	return out
}

func (p BitPoly) Mul(q BitPoly) BitPoly {
	if p.n != q.n {
		panic("BitPoly size")
	}
	out := BitPoly{n: p.n, c: map[uint64]int64{}}
	for m1, c1 := range p.c {
		if c1 == 0 {
			continue
		}
		for m2, c2 := range q.c {
			if c2 == 0 {
				continue
			}
			m := m1 | m2
			out.c[m] += c1 * c2
			if out.c[m] == 0 {
				delete(out.c, m)
			}
		}
	}
	return out
}

// EvalBits evaluates p on a 0-1 assignment. len(bits) may exceed p.n;
// only the first p.n entries are read.
func (p BitPoly) EvalBits(bits []int) int64 {
	var sum int64
	for mask, c := range p.c {
		if c == 0 {
			continue
		}
		v := c
		for i := 0; i < p.n; i++ {
			if mask&(uint64(1)<<uint(i)) != 0 && (i >= len(bits) || bits[i] == 0) {
				v = 0
				break
			}
		}
		sum += v
	}
	return sum
}

func (p BitPoly) asPoly(vars []Var) Poly {
	var acc Poly
	for mask, c := range p.c {
		if c == 0 {
			continue
		}
		term := con(int(c))
		for i := 0; i < p.n; i++ {
			if mask&(uint64(1)<<uint(i)) != 0 {
				term = mul(term, variable(vars[i]))
			}
		}
		acc = add(acc, term)
	}
	return acc
}

// A Glass is a 2-local Ising Hamiltonian on spins s_i ∈ {+1,−1},
//
//	H = C + Σ_i h_i s_i + Σ_{i<j} J_ij s_i s_j.
//
// The stored fields are scaled by 4 so every coefficient is an integer.
// Logical spins are the bits of the Diophantine unknowns. Each later spin
// is an ancilla constrained to the product of an earlier pair, which is
// how a higher-degree penalty becomes a quadratic Ising model.
type Glass struct {
	Logical int
	Pair    [][2]int
	H4      []int64
	J4      [][]int64
	C4      int64
}

func (g Glass) spins() int { return len(g.H4) }

// quadratize replaces each degree-3-or-higher monomial by a quadratic
// penalty plus an ancilla. The Rosenberg penalty
//
//	W (b_i b_j − 2 b_i z − 2 b_j z + 3 z)
//
// is zero exactly when z = b_i b_j, and at least W otherwise.
// W is larger than the sum of the absolute values of the original
// coefficients, so a violated ancilla cannot hide inside the penalty.
func quadratize(p BitPoly) (BitPoly, [][2]int, error) {
	if p.n > 64 {
		return BitPoly{}, nil, fmt.Errorf("%d bits do not fit in a monomial mask", p.n)
	}
	var mag int64 = 1
	for _, c := range p.c {
		if c < 0 {
			mag += -c
		} else {
			mag += c
		}
	}
	cur := p.clone()
	var pairs [][2]int
	index := map[[2]int]int{}
	for step := 0; step < 10000; step++ {
		var victim uint64
		found := false
		for mask, c := range cur.c {
			if c != 0 && bits.OnesCount64(mask) > 2 {
				victim = mask
				found = true
				break
			}
		}
		if !found {
			return cur, pairs, nil
		}
		i := bits.TrailingZeros64(victim)
		j := bits.TrailingZeros64(victim ^ (uint64(1) << uint(i)))
		key := [2]int{i, j}
		z, ok := index[key]
		if !ok {
			if cur.n >= 64 {
				return BitPoly{}, nil, fmt.Errorf("ancilla overflow")
			}
			z = cur.n
			cur.n++
			index[key] = z
			pairs = append(pairs, key)
		}
		bi := uint64(1) << uint(i)
		bj := uint64(1) << uint(j)
		bz := uint64(1) << uint(z)
		next := make(map[uint64]int64, len(cur.c))
		for mask, c := range cur.c {
			if c == 0 {
				continue
			}
			// Leave quadratic terms alone. The Rosenberg penalty is quadratic,
			// and rewriting it would replace b_i b_j by the ancilla.
			if bits.OnesCount64(mask) > 2 && mask&bi != 0 && mask&bj != 0 {
				mask = (mask &^ bi &^ bj) | bz
			}
			next[mask] += c
		}
		for mask, c := range next {
			if c == 0 {
				delete(next, mask)
			}
		}
		cur.c = next
		if !ok {
			// Degree 2, so the next pass does not rewrite these terms.
			addMask(cur.c, bz, 3*mag)
			addMask(cur.c, bi|bj, mag)
			addMask(cur.c, bi|bz, -2*mag)
			addMask(cur.c, bj|bz, -2*mag)
		}
	}
	return BitPoly{}, nil, fmt.Errorf("quadratize did not finish")
}

func addMask(c map[uint64]int64, mask uint64, v int64) {
	c[mask] += v
	if c[mask] == 0 {
		delete(c, mask)
	}
}

func (p BitPoly) Glass() (Glass, error) {
	q, pairs, err := quadratize(p)
	if err != nil {
		return Glass{}, err
	}
	spins := q.n
	h4 := make([]int64, spins)
	j4 := make([][]int64, spins)
	for i := range j4 {
		j4[i] = make([]int64, spins)
	}
	lin := make([]int64, spins)
	var c0 int64
	for mask, c := range q.c {
		if c == 0 {
			continue
		}
		switch bits.OnesCount64(mask) {
		case 0:
			c0 += c
		case 1:
			lin[bits.TrailingZeros64(mask)] += c
		case 2:
			i := bits.TrailingZeros64(mask)
			j := bits.TrailingZeros64(mask ^ (uint64(1) << uint(i)))
			if i > j {
				i, j = j, i
			}
			j4[i][j] += c
		default:
			return Glass{}, fmt.Errorf("degree %d survived quadratize", bits.OnesCount64(mask))
		}
	}
	c4 := 4 * c0
	for i := 0; i < spins; i++ {
		c4 += 2 * lin[i]
		h4[i] = -2 * lin[i]
	}
	for i := 0; i < spins; i++ {
		for j := i + 1; j < spins; j++ {
			c4 += j4[i][j]
			h4[i] -= j4[i][j]
			h4[j] -= j4[i][j]
		}
	}
	return Glass{Logical: p.n, Pair: pairs, H4: h4, J4: j4, C4: c4}, nil
}

// Energy is the Ising Hamiltonian on a full spin assignment s_i = ±1.
// The returned value is the integer penalty, equal to H/4.
func (g Glass) Energy(s []int8) (int64, error) {
	if len(s) != g.spins() {
		return 0, fmt.Errorf("expected %d spins, got %d", g.spins(), len(s))
	}
	e := g.C4
	for i := 0; i < g.spins(); i++ {
		if s[i] != 1 && s[i] != -1 {
			return 0, fmt.Errorf("spin %d is %d", i, s[i])
		}
		e += g.H4[i] * int64(s[i])
		for j := i + 1; j < g.spins(); j++ {
			e += g.J4[i][j] * int64(s[i]) * int64(s[j])
		}
	}
	if e%4 != 0 {
		return 0, fmt.Errorf("scaled energy %d is not divisible by 4", e)
	}
	return e / 4, nil
}

func (g Glass) spinsOf(logical []int) ([]int8, error) {
	if len(logical) != g.Logical {
		return nil, fmt.Errorf("expected %d logical bits, got %d", g.Logical, len(logical))
	}
	vals := make([]int, g.spins())
	for i, b := range logical {
		if b != 0 && b != 1 {
			return nil, fmt.Errorf("bit %d is %d", i, b)
		}
		vals[i] = b
	}
	for k, pair := range g.Pair {
		vals[g.Logical+k] = vals[pair[0]] * vals[pair[1]]
	}
	s := make([]int8, g.spins())
	for i, b := range vals {
		if b == 0 {
			s[i] = 1
		} else {
			s[i] = -1
		}
	}
	return s, nil
}

// EnergyBits evaluates the Hamiltonian on logical bits, with each ancilla
// set to the product it stands for.
func (g Glass) EnergyBits(logical []int) (int64, error) {
	s, err := g.spinsOf(logical)
	if err != nil {
		return 0, err
	}
	return g.Energy(s)
}

// Solve returns a minimum of H. The search enumerates the logical bits
// and sets every ancilla to its product. exactBound is the largest
// logical width that is enumerated.
func (g Glass) Solve(exactBound int) (logical []int, energy int64, err error) {
	if g.Logical > exactBound {
		return nil, 0, fmt.Errorf("%d logical spins exceeds the exact search bound of %d", g.Logical, exactBound)
	}
	if g.Logical > 62 {
		return nil, 0, fmt.Errorf("%d logical spins", g.Logical)
	}
	bestE := int64(1<<62 - 1)
	var best []int
	n := g.Logical
	total := uint64(1) << uint(n)
	buf := make([]int, n)
	for mask := uint64(0); mask < total; mask++ {
		for i := 0; i < n; i++ {
			if mask&(uint64(1)<<uint(i)) != 0 {
				buf[i] = 1
			} else {
				buf[i] = 0
			}
		}
		e, err := g.EnergyBits(buf)
		if err != nil {
			return nil, 0, err
		}
		if e < bestE {
			bestE = e
			best = append([]int(nil), buf...)
		}
	}
	return best, bestE, nil
}
