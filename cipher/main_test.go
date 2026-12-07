package main

import "testing"

func TestInversionMatchesInput(t *testing.T) {
	cases := []struct {
		n     int
		input []Symbol
		steps int
	}{
		{16, []Symbol{3, 14, 1, 5, 9, 2, 6, 5}, 64},
		{5, []Symbol{3, 1, 4, 0, 2}, 32},
	}
	for _, tc := range cases {
		pk, sk, err := GenerateKeys(tc.n, tc.steps)
		if err != nil {
			t.Fatal(err)
		}
		halted, tape, steps, finalState := BoundedHaltingOracle(pk, tc.input)
		if !halted {
			t.Fatal("oracle did not finish")
		}
		fast := TrapdoorInvert(sk, tape, len(tc.input), pk.AlphabetSize)
		if !symbolsEqual(fast, tc.input) {
			t.Fatalf("trapdoor %v input %v", fast, tc.input)
		}
		slow := BruteForceInvert(pk, tape, steps, finalState)
		if !symbolsEqual(slow[:len(tc.input)], tc.input) {
			t.Fatalf("brute %v input %v", slow[:len(tc.input)], tc.input)
		}
		for i := len(tc.input); i < steps && i < len(slow); i++ {
			if slow[i] != tc.input[0] {
				t.Fatalf("padding cell %d is %d", i, slow[i])
			}
		}
	}
}

func TestLFSRRecurrence(t *testing.T) {
	input := []Symbol{3, 14, 1, 5, 9, 2, 6, 5}
	varied := false
	for attempt := 0; attempt < 30 && !varied; attempt++ {
		pk, sk, err := GenerateKeys(16, len(input))
		if err != nil {
			t.Fatal(err)
		}
		if len(sk.Taps) != lfsrLen || len(sk.Seed) != lfsrLen || allZero(sk.Seed) {
			t.Fatalf("register taps %v seed %v", sk.Taps, sk.Seed)
		}
		if gcd(int(sk.Taps[0]), 16) != 1 {
			t.Fatalf("tap %d is not a unit", sk.Taps[0])
		}
		halted, tape, steps, _ := BoundedHaltingOracle(pk, input)
		if !halted || steps != len(input) {
			t.Fatalf("halted %v steps %d", halted, steps)
		}
		reg := append([]Symbol(nil), sk.Seed...)
		var first Symbol
		varied = false
		for i, sym := range input {
			fb := feedback(sk.Taps, reg, 16)
			if i == 0 {
				first = fb
			} else if fb != first {
				varied = true
			}
			base := sk.InvPerm[sym]
			want := sk.Perm[(base+fb)%16]
			if tape[i] != want {
				t.Fatalf("cell %d tape %d want %d", i, tape[i], want)
			}
			reg = shiftIn(reg, base)
		}
	}
	if !varied {
		t.Fatal("feedback did not change")
	}
}
