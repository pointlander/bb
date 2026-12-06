// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// A Proof is the result of solving every machine with States running states.
type Proof struct {
	States      int
	Machines    int
	Halt        int
	Cycler      int
	Right       int
	Left        int
	NoHalt      int
	Closed      int
	Bounce      int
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
	fmt.Fprintf(&b, "BB(%d) = %d\n", p.States, p.BB)
	fmt.Fprintf(&b, "Σ(%d) = %d\n", p.States, p.Sigma)
	fmt.Fprintf(&b, "machines %d: %d halt, %d cyclers, %d translated cyclers to the right, %d to the left, %d with no halt transition",
		p.Machines, p.Halt, p.Cycler, p.Right, p.Left, p.NoHalt)
	if p.Closed > 0 {
		fmt.Fprintf(&b, ", %d closed position sets", p.Closed)
	}
	if p.Bounce > 0 {
		fmt.Fprintf(&b, ", %d bouncers", p.Bounce)
	}
	b.WriteByte('\n')
	fmt.Fprintf(&b, "verified %d Diophantine equations in %d unknowns\n", p.Equations, p.Unknowns)
	fmt.Fprintf(&b, "longest non-halting certificate uses a configuration at step %d\n", p.MaxCert)
	fmt.Fprintf(&b, "step champions: %d, ones champions: %d\n", len(p.StepChamps), len(p.SigmaChamps))
	return b.String()
}

// Prove converts every `states`-state, 2-symbol machine into a
// Diophantine system and solves that system. A halting solution
// contributes its step count and its ones count. A cycler or
// translated-cycler solution proves that the machine never halts, so
// it does not contribute. limit is the maximum number of steps searched
// for a certificate.
//
// Machines are visited one at a time. Each equation is evaluated as it
// is built and then discarded. Prove retains the census. The walk is
// split across GOMAXPROCS ranges.
func Prove(states, limit int) (Proof, error) {
	total, err := machineCount(states)
	if err != nil {
		return Proof{States: states}, err
	}
	workers := runtime.GOMAXPROCS(0)
	if workers > total {
		workers = total
	}
	if workers < 1 {
		workers = 1
	}
	partials := make([]Proof, workers)
	pendings := make([][]string, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		lo := total * w / workers
		hi := total * (w + 1) / workers
		wg.Add(1)
		go func(w, lo, hi int) {
			defer wg.Done()
			partials[w], pendings[w], errs[w] = proveRange(states, limit, lo, hi)
		}(w, lo, hi)
	}
	wg.Wait()
	var p Proof
	p.States = states
	var pending []string
	for w := 0; w < workers; w++ {
		if errs[w] != nil && err == nil {
			err = errs[w]
		}
		p.absorb(partials[w])
		pending = append(pending, pendings[w]...)
	}
	if err != nil {
		return p, err
	}
	if missed := p.Machines - p.Halt - p.Cycler - p.Right - p.Left - p.NoHalt - p.Closed - p.Bounce; missed != 0 {
		if len(pending) > 8 {
			pending = pending[:8]
		}
		return p, fmt.Errorf("%d machines had no certificate: %s", missed, strings.Join(pending, "; "))
	}
	sort.Strings(p.StepChamps)
	sort.Strings(p.SigmaChamps)
	return p, nil
}

func proveRange(states, limit, lo, hi int) (Proof, []string, error) {
	var p Proof
	p.States = states
	var pending []string
	n, err := eachMachineRange(states, lo, hi, func(m Machine) error {
		w := Solve(m, limit)
		switch w.Kind {
		case KindHalt, KindCycler, KindRight, KindLeft, KindNoHalt, KindClosed, KindBounce:
			eqs, unknowns, cerr := w.Check()
			if cerr != nil {
				return fmt.Errorf("%s: %s", m, cerr)
			}
			p.note(m, w, eqs, unknowns)
		default:
			if len(pending) < 8 {
				pending = append(pending, fmt.Sprintf("%s (%s)", m, w.Kind))
			}
		}
		return nil
	})
	p.Machines = n
	return p, pending, err
}

func (p *Proof) note(m Machine, w Witness, eqs, unknowns int) {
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
	case KindClosed:
		p.Closed++
	case KindBounce:
		p.Bounce++
	}
}

func (p *Proof) absorb(q Proof) {
	p.Machines += q.Machines
	p.Halt += q.Halt
	p.Cycler += q.Cycler
	p.Right += q.Right
	p.Left += q.Left
	p.NoHalt += q.NoHalt
	p.Closed += q.Closed
	p.Bounce += q.Bounce
	p.Equations += q.Equations
	p.Unknowns += q.Unknowns
	if q.MaxCert > p.MaxCert {
		p.MaxCert = q.MaxCert
	}
	if q.BB > p.BB {
		p.BB = q.BB
		p.StepChamps = append([]string(nil), q.StepChamps...)
	} else if q.BB == p.BB {
		p.StepChamps = append(p.StepChamps, q.StepChamps...)
	}
	if q.Sigma > p.Sigma {
		p.Sigma = q.Sigma
		p.SigmaChamps = append([]string(nil), q.SigmaChamps...)
	} else if q.Sigma == p.Sigma {
		p.SigmaChamps = append(p.SigmaChamps, q.SigmaChamps...)
	}
}
