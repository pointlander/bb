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
	revOnly := make([]Symbol, len(input))
	revWrite := map[Symbol]Symbol{}
	for readSym, rule := range pk.Rules[0] {
		revWrite[rule.Write] = readSym
	}
	for i := range revOnly {
		revOnly[i] = revWrite[tape[i]]
	}
	if sameSymbols(revOnly, input) {
		t.Fatal("public table recovered the input without the proofs")
	}
	short := *sk
	short.Nonces = sk.Nonces[:len(input)]
	if sameSymbols(TrapdoorInvert(&short, tape, len(input), pk.AlphabetSize), input) {
		t.Fatal("a prefix of the proof chain recovered the input")
	}
}

func TestStoredWork(t *testing.T) {
	const steps = 32
	pk, sk, err := GenerateKeys(16, steps)
	if err != nil {
		t.Fatal(err)
	}
	if len(sk.Nonces) != steps || pk.PowBits != powBits {
		t.Fatalf("nonces %d bits %d", len(sk.Nonces), pk.PowBits)
	}
	var prev uint64
	tried := 0
	for step, nonce := range sk.Nonces {
		sum := stepHash(pk.Challenge[:], step, prev, nonce)
		if !hasWork(sum, pk.PowBits) {
			t.Fatalf("step %d nonce %d is not work", step, nonce)
		}
		tried += int(nonce) + 1
		prev = nonce
	}
	floor := steps * (1 << (pk.PowBits - 2))
	if tried < floor {
		t.Fatalf("searched %d hashes, floor %d", tried, floor)
	}
}
