// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"os"
)

func main() {
	proof, err := Prove(2, 64)
	if err != nil {
		fmt.Fprintf(os.Stderr, "BB(2) was not decided: %v\n", err)
		if proof.Machines != 0 {
			fmt.Fprintln(os.Stderr, proof)
		}
		os.Exit(1)
	}
	fmt.Print(proof)
	fmt.Println("Ones champions:")
	for _, s := range proof.SigmaChamps {
		fmt.Printf("  %s\n", s)
	}

	champ := MustParse("1RB1LB_1LA1RZ")
	w := Solve(champ, 64)
	if w.Kind != KindHalt || w.Steps() != proof.BB || w.Ones != proof.Sigma {
		fmt.Fprintf(os.Stderr, "standard champion %s decided as %s in %d steps with %d ones\n",
			champ, w.Kind, w.Steps(), w.Ones)
		os.Exit(1)
	}
	sys, sol := w.System()
	ok, msg := sys.Satisfied(sol)
	if !ok {
		fmt.Fprintln(os.Stderr, msg)
		os.Exit(1)
	}

	fmt.Printf("\nChampion %s halts in %d steps and leaves %d ones.\n", champ, w.Steps(), w.Ones)
	fmt.Printf("Its halting run is the unique natural-number solution of this system:\n\n")
	fmt.Print(sys.Text())
	fmt.Println("Solution:")
	for i, name := range sys.Names {
		fmt.Printf("  %s = %d\n", name, sol.Val[i])
	}
	fmt.Printf("\nEvery one of the %d equations evaluates to 0 at this solution.\n", len(sys.Eqs))

	fmt.Println()
	proof3, err := Prove(3, 64)
	if err != nil {
		fmt.Fprintf(os.Stderr, "BB(3) was not decided: %v\n", err)
		if proof3.Machines != 0 {
			fmt.Fprintln(os.Stderr, proof3)
		}
		os.Exit(1)
	}
	fmt.Print(proof3)
	fmt.Println("Step champions:")
	for _, s := range proof3.StepChamps {
		fmt.Printf("  %s\n", s)
	}
	fmt.Println("Ones champions:")
	for _, s := range proof3.SigmaChamps {
		fmt.Printf("  %s\n", s)
	}

	const stepName = "1RB1RZ_1LB0RC_1LC1LA"
	ones := []string{
		"1RB1RZ_0RC1RB_1LC1LA",
		"1RB1RC_1LC1RZ_1RA0LB",
		"1RB1LC_1LA1RB_1LB1RZ",
		"1RB1RA_1LC1RZ_1RA1LB",
		"1RB1LC_1RC1RZ_1LA0LB",
	}
	if proof3.BB != 21 || proof3.Sigma != 6 || !hasMachine(proof3.StepChamps, stepName) {
		fmt.Fprintf(os.Stderr, "BB(3)=%d Σ(3)=%d\n", proof3.BB, proof3.Sigma)
		os.Exit(1)
	}
	for _, s := range ones {
		if !hasMachine(proof3.SigmaChamps, s) {
			fmt.Fprintf(os.Stderr, "ones champions omit %s\n", s)
			os.Exit(1)
		}
	}

	champ3 := MustParse(stepName)
	w3 := Solve(champ3, 64)
	if w3.Kind != KindHalt || w3.Steps() != 21 || w3.Ones != 5 {
		fmt.Fprintf(os.Stderr, "standard step champion %s decided as %s in %d steps with %d ones\n",
			champ3, w3.Kind, w3.Steps(), w3.Ones)
		os.Exit(1)
	}
	if _, _, err := w3.Check(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, s := range ones {
		m := MustParse(s)
		w := Solve(m, 64)
		if w.Kind != KindHalt || w.Ones != 6 {
			fmt.Fprintf(os.Stderr, "ones champion %s decided as %s in %d steps with %d ones\n",
				m, w.Kind, w.Steps(), w.Ones)
			os.Exit(1)
		}
		if _, _, err := w.Check(); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", m, err)
			os.Exit(1)
		}
	}

	fmt.Printf("\nStep champion %s halts in %d steps and leaves %d ones.\n", champ3, w3.Steps(), w3.Ones)
	fmt.Printf("The ones champions leave %d ones.\n", proof3.Sigma)
}

func hasMachine(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
