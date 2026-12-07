package main

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"time"
)

// PublicRTM represents the Public Key (pk)
type PublicRTM struct {
	N         *big.Int // Public RSA modulus N = p * q
	StartQ    *big.Int // Initial state q_0
	StepBound *big.Int // T steps (e.g., 2^64)
}

// TrapdoorKey represents the Private Key (sk)
type TrapdoorKey struct {
	P   *big.Int
	Q   *big.Int
	Phi *big.Int // Euler's totient (p-1)*(q-1)
}

// GenerateRSWKeys generates a 1024-bit RSA modulus and trapdoor for T steps
func GenerateRSWKeys(bits int, stepBound *big.Int) (*PublicRTM, *TrapdoorKey, error) {
	p, err := rand.Prime(rand.Reader, bits/2)
	if err != nil {
		return nil, nil, err
	}
	q, err := rand.Prime(rand.Reader, bits/2)
	if err != nil {
		return nil, nil, err
	}

	N := new(big.Int).Mul(p, q)

	// phi(N) = (p - 1) * (q - 1)
	pMinus1 := new(big.Int).Sub(p, big.NewInt(1))
	qMinus1 := new(big.Int).Sub(q, big.NewInt(1))
	phi := new(big.Int).Mul(pMinus1, qMinus1)

	// Pick random start state q_0 in [2, N-1]
	startQ, err := rand.Int(rand.Reader, new(big.Int).Sub(N, big.NewInt(3)))
	if err != nil {
		return nil, nil, err
	}
	startQ.Add(startQ, big.NewInt(2))

	pk := &PublicRTM{
		N:         N,
		StartQ:    startQ,
		StepBound: stepBound,
	}

	sk := &TrapdoorKey{
		P:   p,
		Q:   q,
		Phi: phi,
	}

	return pk, sk, nil
}

// TrapdoorFastForward computes state q_T = q_0^(2^T) mod N in O(log T) time
// using Euler's totient phi(N). Works instantaneously even for T = 2^64.
func TrapdoorFastForward(pk *PublicRTM, sk *TrapdoorKey, steps *big.Int) *big.Int {
	// 1. Compute exponent e = 2^steps mod phi(N)
	two := big.NewInt(2)
	e := new(big.Int).Exp(two, steps, sk.Phi)

	// 2. Compute q_T = q_0^e mod N
	qT := new(big.Int).Exp(pk.StartQ, e, pk.N)
	return qT
}

// SequentialPoWRun simulates the Turing machine step-by-step for 'steps' iterations.
// At each step t:
//
//	q_{t+1} = q_t^2 mod N
//	tape[head] ^= lowByte(q_{t+1})
//	head = (head + 1) % len(tape)
//
// Time complexity: O(T) strictly sequential (cannot be parallelized).
func SequentialPoWRun(pk *PublicRTM, tape []byte, steps int64) ([]byte, *big.Int) {
	out := make([]byte, len(tape))
	copy(out, tape)

	q := new(big.Int).Set(pk.StartQ)
	two := big.NewInt(2)
	head := 0
	n := len(out)

	for step := int64(0); step < steps; step++ {
		// Sequential squaring bottleneck: q = q^2 mod N
		q.Exp(q, two, pk.N)

		// Mix lowest byte of state q into the tape cell under the head
		qBytes := q.Bytes()
		lowByte := byte(0)
		if len(qBytes) > 0 {
			lowByte = qBytes[len(qBytes)-1]
		}
		out[head] ^= lowByte
		head = (head + 1) % n
	}

	return out, q
}

// TrapdoorEncryptAtT masks the plaintext with the bytes of q_T. The jump to
// q_T uses TrapdoorFastForward, so the mask does not require T squarings.
func TrapdoorEncryptAtT(pk *PublicRTM, sk *TrapdoorKey, plaintext []byte) []byte {
	return applyMask(plaintext, maskAtT(pk, sk))
}

// TrapdoorDecrypt removes the mask TrapdoorEncryptAtT applied. It jumps to
// the same q_T with TrapdoorFastForward.
func TrapdoorDecrypt(pk *PublicRTM, sk *TrapdoorKey, ciphertext []byte) []byte {
	return applyMask(ciphertext, maskAtT(pk, sk))
}

func maskAtT(pk *PublicRTM, sk *TrapdoorKey) []byte {
	return TrapdoorFastForward(pk, sk, pk.StepBound).Bytes()
}

func applyMask(msg, mask []byte) []byte {
	out := make([]byte, len(msg))
	for i := range msg {
		out[i] = msg[i] ^ mask[i%len(mask)]
	}
	return out
}

func main() {
	// Set T = 2^64 steps (~1.84 * 10^19 sequential squarings)
	T := new(big.Int).Exp(big.NewInt(2), big.NewInt(64), nil)

	pk, sk, err := GenerateRSWKeys(1024, T)
	if err != nil {
		panic(err)
	}

	secretMsg := []byte("TRAPDOOR_RTM_2^64")
	fmt.Printf("Secret Message:        %s\n", secretMsg)
	fmt.Printf("Target PoW Steps (T):  2^64 (%s)\n\n", T.String())

	// 1. Trapdoor owner jumps to T = 2^64 in O(log T) time to encrypt/verify
	start := time.Now()
	ciphertext := TrapdoorEncryptAtT(pk, sk, secretMsg)
	trapdoorTime := time.Since(start)
	fmt.Printf("Trapdoor Jump (2^64):  Completed in %v\n", trapdoorTime)
	fmt.Printf("Ciphertext (hex):      %x\n\n", ciphertext)

	start = time.Now()
	recovered := TrapdoorDecrypt(pk, sk, ciphertext)
	decryptTime := time.Since(start)
	fmt.Printf("Trapdoor Decrypt:      Completed in %v\n", decryptTime)
	fmt.Printf("Recovered Message:     %s\n\n", recovered)
	if string(recovered) != string(secretMsg) {
		panic("decryption differs from input")
	}

	// 2. Benchmark a small sample of sequential PoW steps (e.g., 1,000,000 steps)
	// to estimate how long T = 2^64 would take via brute-force Turing simulation
	sampleSteps := int64(1_000_000)
	dummyTape := make([]byte, len(secretMsg))

	start = time.Now()
	_, _ = SequentialPoWRun(pk, dummyTape, sampleSteps)
	sampleTime := time.Since(start)

	stepsPerSec := float64(sampleSteps) / sampleTime.Seconds()
	totalSeconds := 18446744073709551616.0 / stepsPerSec // 2^64 / rate
	totalYears := totalSeconds / (60 * 60 * 24 * 365.25)

	fmt.Printf("Brute-Force Benchmark: %d steps took %v (%.0f squarings/sec)\n",
		sampleSteps, sampleTime, stepsPerSec)
	fmt.Printf("Estimated Brute-Force Time for T = 2^64: ~%.2e years\n", totalYears)
}
