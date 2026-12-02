// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"os"
)

func main() {
	proof, err := Prove(64)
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
}
