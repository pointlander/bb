package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math/big"
	"time"
)

// powBits is the number of leading zero bits required of each step's
// SHA-256. A public step searches for a nonce. The private key stores the
// nonces found at key generation and does not search.
const powBits = 14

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
	PowBits      int
	Challenge    [32]byte
	// Transition table: [state][readSymbol] -> Transition, before the proof mix.
	Rules map[int]map[Symbol]Transition
	// AddOne and SubOne are one unit in the base alphabet, after scrambling.
	AddOne []Symbol
	SubOne []Symbol
}

// TrapdoorKey represents the Private Key (sk)
type TrapdoorKey struct {
	Perm      []Symbol // pi: Base symbol -> Scrambled symbol
	InvPerm   []Symbol // pi^-1: Scrambled symbol -> Base symbol
	Shift     Symbol   // Secret algebraic key 'k' in M_base
	Challenge [32]byte
	PowBits   int
	Nonces    []uint64 // proof nonce at each step; Nonces[t] chains into step t+1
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
		jBig, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return nil, nil, err
		}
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

	addOne := make([]Symbol, alphabetSize)
	subOne := make([]Symbol, alphabetSize)
	for base := 0; base < alphabetSize; base++ {
		src := perm[base]
		dst := perm[(Symbol(base)+1)%Symbol(alphabetSize)]
		addOne[src] = dst
		subOne[dst] = src
	}
	var challenge [32]byte
	if _, err := rand.Read(challenge[:]); err != nil {
		return nil, nil, err
	}
	nonces := make([]uint64, stepBound)
	var prev uint64
	for step := 0; step < stepBound; step++ {
		nonce, _ := searchStep(challenge[:], step, prev, powBits, alphabetSize)
		nonces[step] = nonce
		prev = nonce
	}

	pk := &ScrambledRTM{
		AlphabetSize: alphabetSize,
		NumStates:    2,
		StartState:   0,
		HaltState:    1,
		StepBound:    stepBound,
		PowBits:      powBits,
		Challenge:    challenge,
		Rules:        rules,
		AddOne:       addOne,
		SubOne:       subOne,
	}

	sk := &TrapdoorKey{
		Perm:      perm,
		InvPerm:   invPerm,
		Shift:     k,
		Challenge: challenge,
		PowBits:   powBits,
		Nonces:    nonces,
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
	var prev uint64
	var lastMix Symbol

	for step := 0; step < m.StepBound; step++ {
		if state == m.HaltState {
			return true, tape, step
		}
		currentSym := tape[head]
		rule, exists := m.Rules[state][currentSym]
		if !exists {
			return false, tape, step
		}

		// The written symbol depends on this step's proof. The search input
		// is the previous nonce, so step t waits on steps 0..t-1.
		nonce, mix := searchStep(m.Challenge[:], step, prev, m.PowBits, m.AlphabetSize)
		prev = nonce
		lastMix = mix
		tape[head] = shiftSymbol(m.AddOne, rule.Write, int(mix))
		head += rule.Move
		state = rule.Next
	}
	// The last proof is added to every visited cell, so a message cell is
	// not readable until the chain has been solved through the step bound.
	for i := 0; i < m.StepBound && i < len(tape); i++ {
		tape[i] = shiftSymbol(m.AddOne, tape[i], int(lastMix))
	}

	// Reached step bound T cleanly (bounded halting condition satisfied)
	return true, tape, m.StepBound
}

// BruteForceInvert reverses the Turing machine without the stored nonces.
// Each step solves the same proof the forward run solved. The nonce at
// step t is an input to step t+1, and the last proof is mixed into every
// visited cell, so the walk solves one proof per step of the bound.
func BruteForceInvert(m *ScrambledRTM, output []Symbol, steps int) []Symbol {
	tape := make([]Symbol, len(output))
	copy(tape, output)
	if steps == 0 {
		return tape
	}

	revWrite := make(map[Symbol]Symbol)
	for readSym, rule := range m.Rules[0] {
		revWrite[rule.Write] = readSym
	}

	mixes := make([]Symbol, steps)
	var prev uint64
	for step := 0; step < steps; step++ {
		nonce, mix := searchStep(m.Challenge[:], step, prev, m.PowBits, m.AlphabetSize)
		mixes[step] = mix
		prev = nonce
	}
	lastMix := int(mixes[steps-1])

	head := steps // Head ended at position T
	for step := steps - 1; step >= 0; step-- {
		head-- // Move left (-1)
		unmixed := shiftSymbol(m.SubOne, tape[head], lastMix)
		unmixed = shiftSymbol(m.SubOne, unmixed, int(mixes[step]))
		tape[head] = revWrite[unmixed]
	}

	return tape
}

// TrapdoorInvert replays the stored nonces. Each nonce is one hash, not a
// search. The last proof is removed from every message cell.
func TrapdoorInvert(sk *TrapdoorKey, output []Symbol, inputLen int, alphabetSize int) []Symbol {
	recovered := make([]Symbol, inputLen)
	n := Symbol(alphabetSize)
	mixes := make([]Symbol, inputLen)
	var prev uint64
	var lastMix Symbol
	for i, nonce := range sk.Nonces {
		sum := stepHash(sk.Challenge[:], i, prev, nonce)
		lastMix = mixOf(sum, alphabetSize)
		if i < inputLen {
			mixes[i] = lastMix
		}
		prev = nonce
	}

	for i := 0; i < inputLen; i++ {
		unscrambled := sk.InvPerm[output[i]]
		originalBase := (unscrambled - sk.Shift - mixes[i] - lastMix + 3*n) % n
		recovered[i] = sk.Perm[originalBase]
	}
	return recovered
}

func searchStep(challenge []byte, step int, prev uint64, bits, alphabet int) (uint64, Symbol) {
	var nonce uint64
	for {
		sum := stepHash(challenge, step, prev, nonce)
		if hasWork(sum, bits) {
			return nonce, mixOf(sum, alphabet)
		}
		nonce++
	}
}

func stepHash(challenge []byte, step int, prev, nonce uint64) [32]byte {
	var buf [56]byte
	copy(buf[:32], challenge)
	binary.LittleEndian.PutUint64(buf[32:], uint64(step))
	binary.LittleEndian.PutUint64(buf[40:], prev)
	binary.LittleEndian.PutUint64(buf[48:], nonce)
	return sha256.Sum256(buf[:])
}

func hasWork(sum [32]byte, bits int) bool {
	i := 0
	for bits >= 8 {
		if sum[i] != 0 {
			return false
		}
		i++
		bits -= 8
	}
	if bits == 0 {
		return true
	}
	return sum[i]>>(8-bits) == 0
}

func mixOf(sum [32]byte, alphabet int) Symbol {
	return Symbol(sum[31]) % Symbol(alphabet)
}

func shiftSymbol(table []Symbol, sym Symbol, times int) Symbol {
	for i := 0; i < times; i++ {
		sym = table[sym]
	}
	return sym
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
	tOracle := time.Now()
	halted, outputTape, steps := BoundedHaltingOracle(pk, secretInput)
	oracleElapsed := time.Since(tOracle)
	if !halted {
		panic("Machine failed to complete within step bound T")
	}
	fmt.Printf("Oracle Halted at T=%d in %s: %v...\n", steps, oracleElapsed, outputTape[:len(secretInput)])

	// 3. Fast Inversion WITH Trapdoor (replays stored nonces)
	tFast := time.Now()
	fastRecovered := TrapdoorInvert(sk, outputTape, len(secretInput), alphabetSize)
	fmt.Printf("Trapdoor Inversion (sk) in %s: %v\n", time.Since(tFast), fastRecovered)

	// 4. Slow Inversion WITHOUT Trapdoor (one proof of work per step)
	tSlow := time.Now()
	slowRecovered := BruteForceInvert(pk, outputTape, steps)
	fmt.Printf("Brute-Force Invert (pk) in %s: %v\n", time.Since(tSlow), slowRecovered[:len(secretInput)])
	if !sameSymbols(fastRecovered, secretInput) || !sameSymbols(slowRecovered[:len(secretInput)], secretInput) {
		panic("inversion differs from input")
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
