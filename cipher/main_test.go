package main

import "testing"

func TestInversionMatchesInput(t *testing.T) {
	input := []Symbol{3, 14, 1, 5, 9, 2, 6, 5}
	pk, sk, err := GenerateKeys(16, 64)
	if err != nil {
		t.Fatal(err)
	}
	halted, tape, steps := BoundedHaltingOracle(pk, input)
	if !halted {
		t.Fatal("oracle did not finish")
	}
	fast := TrapdoorInvert(sk, tape, len(input), pk.AlphabetSize)
	if !sameSymbols(fast, input) {
		t.Fatalf("trapdoor %v input %v", fast, input)
	}
	slow := BruteForceInvert(pk, tape, steps)
	if !sameSymbols(slow[:len(input)], input) {
		t.Fatalf("brute %v input %v", slow[:len(input)], input)
	}
}

func sameSymbols(a, b []Symbol) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
