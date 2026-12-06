// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// A Var is an unknown in a Diophantine system. Every variable ranges
// over the natural numbers (including 0).
type Var int

// A Poly is a polynomial with integer coefficients. Monomials are
// stored expanded: vars lists each factor, so q^2 is [q, q].
//
// add, sub, and mul do not combine like terms. Eval is unchanged by
// that, so a streamed check never normalizes. An equation kept for
// printing is normalized once, which merges like terms and orders them.
type Poly []mono

type mono struct {
	c    int
	vars []int
}

func con(c int) Poly {
	if c == 0 {
		return nil
	}
	return Poly{{c: c}}
}

func variable(v Var) Poly {
	return Poly{{c: 1, vars: []int{int(v)}}}
}

func add(a, b Poly) Poly {
	out := make(Poly, 0, len(a)+len(b))
	out = append(out, a...)
	out = append(out, b...)
	return out
}

func sub(a, b Poly) Poly {
	out := make(Poly, 0, len(a)+len(b))
	out = append(out, a...)
	for _, m := range b {
		out = append(out, mono{c: -m.c, vars: m.vars})
	}
	return out
}

func mul(a, b Poly) Poly {
	if len(a) == 0 || len(b) == 0 {
		return nil
	}
	out := make(Poly, 0, len(a)*len(b))
	for _, x := range a {
		for _, y := range b {
			vars := make([]int, 0, len(x.vars)+len(y.vars))
			vars = append(vars, x.vars...)
			vars = append(vars, y.vars...)
			sort.Ints(vars)
			out = append(out, mono{c: x.c * y.c, vars: vars})
		}
	}
	return out
}

func norm(p Poly) Poly {
	if len(p) == 0 {
		return nil
	}
	type acc struct {
		c    int
		vars []int
	}
	buckets := make(map[string]*acc, len(p))
	order := make([]string, 0, len(p))
	for _, m := range p {
		if m.c == 0 {
			continue
		}
		key := monoKey(m.vars)
		if e, ok := buckets[key]; ok {
			e.c += m.c
			continue
		}
		vars := append([]int(nil), m.vars...)
		buckets[key] = &acc{c: m.c, vars: vars}
		order = append(order, key)
	}
	out := make(Poly, 0, len(order))
	for _, key := range order {
		e := buckets[key]
		if e.c != 0 {
			out = append(out, mono{c: e.c, vars: e.vars})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if len(out[i].vars) != len(out[j].vars) {
			return len(out[i].vars) > len(out[j].vars)
		}
		ni, nj := len(out[i].vars), len(out[j].vars)
		n := ni
		if nj < n {
			n = nj
		}
		for k := 0; k < n; k++ {
			if out[i].vars[k] != out[j].vars[k] {
				return out[i].vars[k] < out[j].vars[k]
			}
		}
		return out[i].c < out[j].c
	})
	return out
}

func monoKey(vars []int) string {
	if len(vars) == 0 {
		return ""
	}
	var b strings.Builder
	for i, v := range vars {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.Itoa(v))
	}
	return b.String()
}

// Eval substitutes natural-number values and returns P(sol).
func (p Poly) Eval(sol []int) int {
	sum := 0
	for _, m := range p {
		v := m.c
		for _, i := range m.vars {
			v *= sol[i]
		}
		sum += v
	}
	return sum
}

// String renders P with the given variable names.
func (p Poly) String(names []string) string {
	if len(p) == 0 {
		return "0"
	}
	var b strings.Builder
	first := true
	for _, m := range p {
		c := m.c
		if c == 0 {
			continue
		}
		if first {
			if c < 0 {
				b.WriteByte('-')
				if len(m.vars) > 0 && c == -1 {
					// unary minus on a monomial, suppress the coefficient 1
					c = 0
				} else {
					c = -c
				}
			}
			first = false
		} else if c < 0 {
			b.WriteString(" - ")
			c = -c
		} else {
			b.WriteString(" + ")
		}
		writeCoeff := c != 1 || len(m.vars) == 0
		if c == 0 {
			writeCoeff = false
		}
		if writeCoeff {
			b.WriteString(strconv.Itoa(c))
		}
		wrote := writeCoeff
		for i := 0; i < len(m.vars); {
			v := m.vars[i]
			k := 1
			for i+k < len(m.vars) && m.vars[i+k] == v {
				k++
			}
			if wrote {
				b.WriteByte(' ')
			}
			b.WriteString(names[v])
			if k > 1 {
				b.WriteByte('^')
				b.WriteString(strconv.Itoa(k))
			}
			wrote = true
			i += k
		}
	}
	if first {
		return "0"
	}
	return b.String()
}

// An Eq is one polynomial equation P = 0.
type Eq struct {
	Desc string
	P    Poly
}

// A System is a finite set of polynomial equations. A solution is a
// natural-number assignment to Names that makes every equation zero.
type System struct {
	Names []string
	Eqs   []Eq
}

// A Solution is a natural-number assignment parallel to System.Names.
type Solution struct {
	Val []int
}

// Satisfied reports whether sol is a natural-number solution.
func (s System) Satisfied(sol Solution) (bool, string) {
	if len(sol.Val) != len(s.Names) {
		return false, fmt.Sprintf("solution has %d values, system has %d unknowns", len(sol.Val), len(s.Names))
	}
	for i, v := range sol.Val {
		if v < 0 {
			return false, fmt.Sprintf("%s = %d is negative", s.Names[i], v)
		}
	}
	for i, e := range s.Eqs {
		got := e.P.Eval(sol.Val)
		if got != 0 {
			return false, fmt.Sprintf("eq %d (%s): %s = %d, want 0", i+1, e.Desc, e.P.String(s.Names), got)
		}
	}
	return true, ""
}

// Text renders the system as numbered equations P = 0.
func (s System) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d unknowns, %d equations, unknowns in the natural numbers\n", len(s.Names), len(s.Eqs))
	for i, e := range s.Eqs {
		fmt.Fprintf(&b, "%3d. %s = 0", i+1, e.P.String(s.Names))
		if e.Desc != "" {
			fmt.Fprintf(&b, "    [%s]", e.Desc)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

type builder struct {
	names []string
	val   []int
	eqs   []Eq
	// stream evaluates each equation against val and drops the
	// polynomial. The solution vector stays, because a later equation
	// indexes unknowns created earlier.
	stream  bool
	checked int
	fail    string
}

func (b *builder) fresh(name string, value int) Var {
	if value < 0 {
		panic(fmt.Sprintf("variable %s has negative value %d", name, value))
	}
	v := Var(len(b.names))
	b.names = append(b.names, name)
	b.val = append(b.val, value)
	return v
}

func (b *builder) eq(desc string, p Poly) {
	if !b.stream {
		b.eqs = append(b.eqs, Eq{Desc: desc, P: norm(p)})
		return
	}
	b.checked++
	if b.fail != "" {
		return
	}
	if got := p.Eval(b.val); got != 0 {
		b.fail = fmt.Sprintf("eq %d (%s): %s = %d, want 0", b.checked, desc, p.String(b.names), got)
	}
}

func (b *builder) system() (System, Solution) {
	return System{Names: b.names, Eqs: b.eqs}, Solution{Val: b.val}
}
