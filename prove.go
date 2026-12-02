// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"sort"
	"strings"
)

// A Proof is the result of solving every 2-state machine.
type Proof struct {
	Machines    int
	Halt        int
	Cycler      int
	Right       int
	Left        int
	NoHalt      int
	BB          int
	Sigma       int
	Equations   int
	Unknowns    int
	MaxCert     int
	StepChamps  []string
	SigmaChamps []string
}

func (p Proof) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "BB(2) = %d\n", p.BB)
	fmt.Fprintf(&b, "Σ(2) = %d\n", p.Sigma)
	fmt.Fprintf(&b, "machines %d: %d halt, %d cyclers, %d translated cyclers to the right, %d to the left, %d with no halt transition\n",
		p.Machines, p.Halt, p.Cycler, p.Right, p.Left, p.NoHalt)
	fmt.Fprintf(&b, "verified %d Diophantine equations in %d unknowns\n", p.Equations, p.Unknowns)
	fmt.Fprintf(&b, "longest non-halting certificate uses a configuration at step %d\n", p.MaxCert)
	fmt.Fprintf(&b, "step champions: %d, ones champions: %d\n", len(p.StepChamps), len(p.SigmaChamps))
	return b.String()
}

// Prove converts every 2-state, 2-symbol machine into a Diophantine
// system and solves that system. A halting solution contributes its
// step count and its ones count. A cycler or translated-cycler solution
// proves that the machine never halts, so it does not contribute.
// limit is the maximum number of steps searched for a certificate.
//
// Machines are visited one at a time. Each equation is evaluated as it
// is built and then discarded. Prove retains the census.
func Prove(limit int) (Proof, error) {
	var p Proof
	var pending []string
	n, err := EachMachine(func(m Machine) error {
		w := Solve(m, limit)
		switch w.Kind {
		case KindHalt, KindCycler, KindRight, KindLeft, KindNoHalt:
			eqs, unknowns, cerr := w.Check()
			if cerr != nil {
				return fmt.Errorf("%s: %s", m, cerr)
			}
			p.Equations += eqs
			p.Unknowns += unknowns
			switch w.Kind {
			case KindHalt:
				p.Halt++
				steps := w.Steps()
				if steps > p.BB {
					p.BB = steps
					p.StepChamps = []string{m.String()}
				} else if steps == p.BB {
					p.StepChamps = append(p.StepChamps, m.String())
				}
				if w.Ones > p.Sigma {
					p.Sigma = w.Ones
					p.SigmaChamps = []string{m.String()}
				} else if w.Ones == p.Sigma {
					p.SigmaChamps = append(p.SigmaChamps, m.String())
				}
			case KindCycler:
				p.Cycler++
				if w.T1 > p.MaxCert {
					p.MaxCert = w.T1
				}
			case KindRight:
				p.Right++
				if w.T1 > p.MaxCert {
					p.MaxCert = w.T1
				}
			case KindLeft:
				p.Left++
				if w.T1 > p.MaxCert {
					p.MaxCert = w.T1
				}
			case KindNoHalt:
				p.NoHalt++
			}
		default:
			if len(pending) < 8 {
				pending = append(pending, fmt.Sprintf("%s (%s)", m, w.Kind))
			}
		}
		return nil
	})
	p.Machines = n
	if err != nil {
		return p, err
	}
	if missed := p.Machines - p.Halt - p.Cycler - p.Right - p.Left - p.NoHalt; missed != 0 {
		return p, fmt.Errorf("%d machines had no certificate: %s", missed, strings.Join(pending, "; "))
	}
	sort.Strings(p.StepChamps)
	sort.Strings(p.SigmaChamps)
	return p, nil
}
