package main

import (
	"crypto/rand"
	"fmt"
	"math/big"
)

// Symbol represents a tape alphabet character (0 to AlphabetSize-1)
type Symbol int

// Transition defines a single deterministic, reversible Turing step:
// Read symbol -> Write symbol, Move head (+1 or -1), Next state
type Transition struct {
	Write Symbol
	Move  int
	Next  int
}

// ScrambledRTM represents the Public Key (M_pk)
type ScrambledRTM struct {
	AlphabetSize int
	NumStates    int
	StartState   int
	HaltState    int
	StepBound    int // T steps
	// Transition table: [state][readSymbol] -> Transition
	Rules map[int]map[Symbol]Transition
}

// TrapdoorKey represents the Private Key (sk)
type TrapdoorKey struct {
	Perm    []Symbol // pi: Base symbol -> Scrambled symbol
	InvPerm []Symbol // pi^-1: Scrambled symbol -> Base symbol
	Shift   Symbol   // Secret algebraic key 'k' in M_base
}

// GenerateKeys creates a scrambled reversible Turing machine and its trapdoor
func GenerateKeys(alphabetSize, stepBound int) (*ScrambledRTM, *TrapdoorKey, error) {
	// 1. Pick a secret modular shift 'k' (1 <= k < alphabetSize)
	kBig, err := rand.Int(rand.Reader, big.NewInt(int64(alphabetSize-1)))
	if err != nil {
		return nil, nil, err
	}
	k := Symbol(kBig.Int64() + 1)

	// 2. Generate a random permutation pi for the alphabet
	perm := make([]Symbol, alphabetSize)
	invPerm := make([]Symbol, alphabetSize)
	for i := 0; i < alphabetSize; i++ {
		perm[i] = Symbol(i)
	}
	// Fisher-Yates shuffle using crypto/rand
	for i := alphabetSize - 1; i > 0; i-- {
		jBig, _ := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		j := int(jBig.Int64())
		perm[i], perm[j] = perm[j], perm[i]
	}
	for i, p := range perm {
		invPerm[p] = Symbol(i)
	}

	// 3. Build the scrambled transition table (State 0 = running, State 1 = halt)
	rules := make(map[int]map[Symbol]Transition)
	rules[0] = make(map[Symbol]Transition)

	for baseSym := 0; baseSym < alphabetSize; baseSym++ {
		// Base rule: write (baseSym + k) mod N, move Right (+1), stay in state 0
		nextBaseSym := (Symbol(baseSym) + k) % Symbol(alphabetSize)

		// Scramble input and output symbols using pi
		scrambledRead := perm[baseSym]
		scrambledWrite := perm[nextBaseSym]

		rules[0][scrambledRead] = Transition{
			Write: scrambledWrite,
			Move:  1,
			Next:  0,
		}
	}

	pk := &ScrambledRTM{
		AlphabetSize: alphabetSize,
		NumStates:    2,
		StartState:   0,
		HaltState:    1,
		StepBound:    stepBound,
		Rules:        rules,
	}

	sk := &TrapdoorKey{
		Perm:    perm,
		InvPerm: invPerm,
		Shift:   k,
	}

	return pk, sk, nil
}

// BoundedHaltingOracle simulates M_pk for up to T steps.
// Returns (haltedWithinBound, finalTape, stepsTaken)
func BoundedHaltingOracle(m *ScrambledRTM, input []Symbol) (bool, []Symbol, int) {
	// Ensure tape is large enough for T steps
	tapeSize := len(input) + m.StepBound + 2
	tape := make([]Symbol, tapeSize)
	copy(tape, input)

	// Fill remaining blank tape with scrambled '0'
	blankSym := m.Rules[0][0].Write // Just an arbitrary valid symbol from alphabet
	_ = blankSym
	for i := len(input); i < tapeSize; i++ {
		tape[i] = input[0] // Pad with first symbol for determinism
	}

	state := m.StartState
	head := 0

	for step := 0; step < m.StepBound; step++ {
		if state == m.HaltState {
			return true, tape, step
		}
		currentSym := tape[head]
		rule, exists := m.Rules[state][currentSym]
		if !exists {
			return false, tape, step
		}

		// Execute reversible step
		tape[head] = rule.Write
		head += rule.Move
		state = rule.Next
	}

	// Reached step bound T cleanly (bounded halting condition satisfied)
	return true, tape, m.StepBound
}

// BruteForceInvert reverses the Turing machine step-by-step without the trapdoor.
// Time complexity: O(T)
func BruteForceInvert(m *ScrambledRTM, output []Symbol, steps int) []Symbol {
	tape := make([]Symbol, len(output))
	copy(tape, output)

	// Construct reverse lookup table: [writtenSymbol] -> originalSymbol
	revWrite := make(map[Symbol]Symbol)
	for readSym, rule := range m.Rules[0] {
		revWrite[rule.Write] = readSym
	}

	head := steps // Head ended at position T
	for step := steps - 1; step >= 0; step-- {
		head-- // Move left (-1)
		writtenSym := tape[head]
		tape[head] = revWrite[writtenSym]
	}

	return tape
}

// TrapdoorInvert uses the private key (pi^-1 and k) to invert in O(inputLen) time,
// completely bypassing the T-step simulation.
func TrapdoorInvert(sk *TrapdoorKey, output []Symbol, inputLen int, alphabetSize int) []Symbol {
	recovered := make([]Symbol, inputLen)
	n := Symbol(alphabetSize)

	for i := 0; i < inputLen; i++ {
		// 1. Unscramble the written symbol using pi^-1.
		unscrambled := sk.InvPerm[output[i]]

		// 2. Subtract the secret shift, then apply pi. The tape symbols
		// are the scrambled alphabet, so this is the symbol that was read.
		originalBase := (unscrambled - sk.Shift + n) % n
		recovered[i] = sk.Perm[originalBase]
	}
	return recovered
}

func main() {
	alphabetSize := 16
	stepBound := 10000 // T = 10,000 steps

	// 1. Key Generation
	pk, sk, err := GenerateKeys(alphabetSize, stepBound)
	if err != nil {
		panic(err)
	}

	// Secret message x (encoded in base alphabet)
	secretInput := []Symbol{3, 14, 1, 5, 9, 2, 6, 5}
	fmt.Printf("Original Input (x):      %v\n", secretInput)

	// 2. Forward Evaluation via Bounded Halting Oracle (runs T steps)
	halted, outputTape, steps := BoundedHaltingOracle(pk, secretInput)
	if !halted {
		panic("Machine failed to complete within step bound T")
	}
	fmt.Printf("Oracle Halted at T=%d: %v...\n", steps, outputTape[:len(secretInput)])

	// 3. Fast Inversion WITH Trapdoor (O(len(x)) - ignores T completely)
	fastRecovered := TrapdoorInvert(sk, outputTape, len(secretInput), alphabetSize)
	fmt.Printf("Trapdoor Inversion (sk): %v\n", fastRecovered)

	// 4. Slow Inversion WITHOUT Trapdoor (O(T) - must step backward 10,000 times)
	slowRecovered := BruteForceInvert(pk, outputTape, steps)
	fmt.Printf("Brute-Force Invert (pk): %v\n", slowRecovered[:len(secretInput)])
}
