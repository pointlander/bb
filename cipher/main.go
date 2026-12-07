// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// The public machine is a reversible Turing machine. Its finite control is
// a linear-feedback shift register over the tape alphabet. Each step reads
// the symbol under the head, adds the register feedback, writes that symbol,
// shifts the read symbol into the register, and moves right. The private key
// holds the taps, the seed, and the alphabet permutation. Replaying that
// register across the ciphertext subtracts the same feedback and returns the
// input.
package main

import (
	"crypto/rand"
	"fmt"
	"math/big"
)

const lfsrLen = 4

// Symbol is a tape letter in 0 .. AlphabetSize-1.
type Symbol int

// Transition is one deterministic reversible step.
type Transition struct {
	Write Symbol
	Move  int
	Next  int
}

// ScrambledRTM is the public machine. State numbers are an arbitrary
// labeling of register contents. Rules is indexed by state*AlphabetSize+symbol.
type ScrambledRTM struct {
	AlphabetSize int
	NumStates    int
	StartState   int
	HaltState    int
	StepBound    int
	Rules        []Transition
}

// TrapdoorKey is the private register.
type TrapdoorKey struct {
	Perm     []Symbol
	InvPerm  []Symbol
	Taps     []Symbol
	Seed     []Symbol
	Alphabet int
}

// GenerateKeys builds a scrambled LFSR machine and the register that inverts it.
func GenerateKeys(alphabetSize, stepBound int) (*ScrambledRTM, *TrapdoorKey, error) {
	if alphabetSize < 2 || stepBound < 1 {
		return nil, nil, fmt.Errorf("alphabet %d steps %d", alphabetSize, stepBound)
	}
	total, err := stateCount(alphabetSize, lfsrLen)
	if err != nil {
		return nil, nil, err
	}
	perm, invPerm, err := symbolPerm(alphabetSize)
	if err != nil {
		return nil, nil, err
	}
	taps := make([]Symbol, lfsrLen)
	taps[0], err = randUnit(alphabetSize)
	if err != nil {
		return nil, nil, err
	}
	for i := 1; i < lfsrLen; i++ {
		taps[i], err = randSymbol(alphabetSize)
		if err != nil {
			return nil, nil, err
		}
	}
	var seed []Symbol
	for {
		seed, err = randRegister(alphabetSize)
		if err != nil {
			return nil, nil, err
		}
		if !allZero(seed) {
			break
		}
	}
	label, err := randInts(total)
	if err != nil {
		return nil, nil, err
	}

	n := Symbol(alphabetSize)
	rules := make([]Transition, total*alphabetSize)
	for enc := 0; enc < total; enc++ {
		reg := decodeReg(enc, alphabetSize, lfsrLen)
		fb := feedback(taps, reg, alphabetSize)
		pub := label[enc]
		for b := 0; b < alphabetSize; b++ {
			read := int(perm[b])
			next := shiftIn(reg, Symbol(b))
			rules[pub*alphabetSize+read] = Transition{
				Write: perm[(Symbol(b)+fb)%n],
				Move:  1,
				Next:  label[encodeReg(next, alphabetSize)],
			}
		}
	}

	pk := &ScrambledRTM{
		AlphabetSize: alphabetSize,
		NumStates:    total,
		StartState:   label[encodeReg(seed, alphabetSize)],
		HaltState:    -1,
		StepBound:    stepBound,
		Rules:        rules,
	}
	sk := &TrapdoorKey{
		Perm:     perm,
		InvPerm:  invPerm,
		Taps:     taps,
		Seed:     seed,
		Alphabet: alphabetSize,
	}
	return pk, sk, nil
}

// BoundedHaltingOracle runs the machine for up to T steps from a blank head
// at the left of input. The fourth result is the register's public label
// after the run.
func BoundedHaltingOracle(m *ScrambledRTM, input []Symbol) (bool, []Symbol, int, int) {
	tapeSize := len(input) + m.StepBound + 2
	tape := make([]Symbol, tapeSize)
	copy(tape, input)
	for i := len(input); i < tapeSize; i++ {
		tape[i] = input[0]
	}

	state := m.StartState
	head := 0
	for step := 0; step < m.StepBound; step++ {
		if state == m.HaltState || state < 0 || state >= m.NumStates {
			return false, tape, step, state
		}
		sym := tape[head]
		if sym < 0 || int(sym) >= m.AlphabetSize {
			return false, tape, step, state
		}
		rule := m.Rules[state*m.AlphabetSize+int(sym)]
		tape[head] = rule.Write
		head += rule.Move
		state = rule.Next
	}
	return true, tape, m.StepBound, state
}

// BruteForceInvert walks the public transition table backward for steps
// steps. finalState is the finite-control label returned by the oracle.
func BruteForceInvert(m *ScrambledRTM, output []Symbol, steps int, finalState int) []Symbol {
	n := m.AlphabetSize
	prev := make([]int, m.NumStates*n)
	read := make([]Symbol, m.NumStates*n)
	for i := range prev {
		prev[i] = -1
	}
	for state := 0; state < m.NumStates; state++ {
		for sym := 0; sym < n; sym++ {
			rule := m.Rules[state*n+sym]
			idx := rule.Next*n + int(rule.Write)
			prev[idx] = state
			read[idx] = Symbol(sym)
		}
	}

	tape := append([]Symbol(nil), output...)
	state := finalState
	head := steps
	for step := steps - 1; step >= 0; step-- {
		head--
		idx := state*n + int(tape[head])
		if prev[idx] < 0 {
			return tape
		}
		tape[head] = read[idx]
		state = prev[idx]
	}
	return tape
}

// TrapdoorInvert replays the shift register for inputLen symbols and
// subtracts each feedback value. The result is the tape that entered the run.
func TrapdoorInvert(sk *TrapdoorKey, output []Symbol, inputLen int, alphabetSize int) []Symbol {
	recovered := make([]Symbol, inputLen)
	n := Symbol(alphabetSize)
	reg := append([]Symbol(nil), sk.Seed...)
	for i := 0; i < inputLen; i++ {
		fb := feedback(sk.Taps, reg, alphabetSize)
		plain := (sk.InvPerm[output[i]] - fb + n) % n
		recovered[i] = sk.Perm[plain]
		reg = shiftIn(reg, plain)
	}
	return recovered
}

func feedback(taps, reg []Symbol, n int) Symbol {
	sum := 0
	for i := range taps {
		sum += int(taps[i]) * int(reg[i])
	}
	return Symbol(sum % n)
}

func shiftIn(reg []Symbol, sym Symbol) []Symbol {
	next := make([]Symbol, len(reg))
	copy(next, reg[1:])
	next[len(reg)-1] = sym
	return next
}

func encodeReg(reg []Symbol, n int) int {
	enc := 0
	pow := 1
	for _, s := range reg {
		enc += int(s) * pow
		pow *= n
	}
	return enc
}

func decodeReg(enc, n, length int) []Symbol {
	reg := make([]Symbol, length)
	for i := 0; i < length; i++ {
		reg[i] = Symbol(enc % n)
		enc /= n
	}
	return reg
}

func stateCount(alphabet, length int) (int, error) {
	const maxStates = 1 << 20
	total := 1
	for i := 0; i < length; i++ {
		if alphabet == 0 || total > maxStates/alphabet {
			return 0, fmt.Errorf("alphabet %d", alphabet)
		}
		total *= alphabet
	}
	return total, nil
}

func symbolPerm(n int) ([]Symbol, []Symbol, error) {
	order, err := randInts(n)
	if err != nil {
		return nil, nil, err
	}
	perm := make([]Symbol, n)
	inv := make([]Symbol, n)
	for i, p := range order {
		perm[i] = Symbol(p)
		inv[p] = Symbol(i)
	}
	return perm, inv, nil
}

func randRegister(n int) ([]Symbol, error) {
	reg := make([]Symbol, lfsrLen)
	for i := range reg {
		s, err := randSymbol(n)
		if err != nil {
			return nil, err
		}
		reg[i] = s
	}
	return reg, nil
}

func randUnit(n int) (Symbol, error) {
	for {
		s, err := randSymbol(n)
		if err != nil {
			return 0, err
		}
		if gcd(int(s), n) == 1 {
			return s, nil
		}
	}
}

func randSymbol(n int) (Symbol, error) {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0, err
	}
	return Symbol(v.Int64()), nil
}

func randInts(n int) ([]int, error) {
	p := make([]int, n)
	for i := range p {
		p[i] = i
	}
	for i := n - 1; i > 0; i-- {
		jBig, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return nil, err
		}
		j := int(jBig.Int64())
		p[i], p[j] = p[j], p[i]
	}
	return p, nil
}

func allZero(reg []Symbol) bool {
	for _, s := range reg {
		if s != 0 {
			return false
		}
	}
	return true
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	if a < 0 {
		return -a
	}
	return a
}

func symbolsEqual(a, b []Symbol) bool {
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

func main() {
	alphabetSize := 16
	stepBound := 10000

	pk, sk, err := GenerateKeys(alphabetSize, stepBound)
	if err != nil {
		panic(err)
	}

	secretInput := []Symbol{3, 14, 1, 5, 9, 2, 6, 5}
	fmt.Printf("LFSR taps %v seed %v\n", sk.Taps, sk.Seed)
	fmt.Printf("Original Input (x):      %v\n", secretInput)

	halted, outputTape, steps, finalState := BoundedHaltingOracle(pk, secretInput)
	if !halted {
		panic("Machine failed to complete within step bound T")
	}
	fmt.Printf("Oracle Halted at T=%d: %v...\n", steps, outputTape[:len(secretInput)])

	fastRecovered := TrapdoorInvert(sk, outputTape, len(secretInput), alphabetSize)
	fmt.Printf("Trapdoor Inversion (sk): %v\n", fastRecovered)

	slowRecovered := BruteForceInvert(pk, outputTape, steps, finalState)
	fmt.Printf("Brute-Force Invert (pk): %v\n", slowRecovered[:len(secretInput)])
	if !symbolsEqual(fastRecovered, secretInput) || !symbolsEqual(slowRecovered[:len(secretInput)], secretInput) {
		panic("inversion differs from input")
	}
}
