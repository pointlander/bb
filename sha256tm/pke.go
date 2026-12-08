// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
)

// A PublicKey is the tape and head after Steps of sha256tm. The scan
// history that produced the tape is not included.
//
// Encrypt masks the message with a stream derived from this tape. Open
// removes that mask. The seed is not an input to either function.
type PublicKey struct {
	Steps int
	Head  int
	Tape  map[int]int
}

// A PrivateKey is the initial scan history plus the tape it produces.
type PrivateKey struct {
	Seed []byte
	PublicKey
}

// GenerateKey draws a 32-byte seed and runs the machine for steps.
// The seed is the scan history before the first step.
func GenerateKey(steps int) (*PrivateKey, error) {
	if steps < 1 {
		return nil, fmt.Errorf("steps %d", steps)
	}
	seed := make([]byte, 32)
	if _, err := rand.Read(seed); err != nil {
		return nil, err
	}
	head, tape := replay(seed, steps)
	return &PrivateKey{
		Seed: seed,
		PublicKey: PublicKey{
			Steps: steps,
			Head:  head,
			Tape:  tape,
		},
	}, nil
}

// Encrypt masks plaintext with the stream of the published tape.
func (pk PublicKey) Encrypt(plaintext []byte) []byte {
	return applyStream(pk.canon(), plaintext)
}

// Open removes the mask. It reads the published tape and the ciphertext.
func (pk PublicKey) Open(ciphertext []byte) []byte {
	return applyStream(pk.canon(), ciphertext)
}

// Decrypt replays the seed, checks that it reproduces the published tape,
// and opens the ciphertext with that tape.
func (sk PrivateKey) Decrypt(ciphertext []byte) ([]byte, error) {
	head, tape := replay(sk.Seed, sk.Steps)
	if head != sk.Head || !sameTape(tape, sk.Tape) {
		return nil, fmt.Errorf("seed does not reproduce the public tape")
	}
	return sk.Open(ciphertext), nil
}

// replay runs the machine for steps. seed is the initial scan history
// and is left unchanged.
func replay(seed []byte, steps int) (int, map[int]int) {
	tape := map[int]int{}
	seen := append([]byte{}, seed...)
	head := 0
	for i := 0; i < steps; i++ {
		head, seen, _ = Step(tape, head, seen)
	}
	return head, tape
}

func (pk PublicKey) canon() []byte {
	cells := cellsOf(pk.Tape)
	buf := make([]byte, 0, 16+len(cells)*9)
	var tmp [8]byte
	binary.BigEndian.PutUint64(tmp[:], uint64(int64(pk.Head)))
	buf = append(buf, tmp[:]...)
	binary.BigEndian.PutUint64(tmp[:], uint64(pk.Steps))
	buf = append(buf, tmp[:]...)
	for _, c := range cells {
		binary.BigEndian.PutUint64(tmp[:], uint64(int64(c)))
		buf = append(buf, tmp[:]...)
		buf = append(buf, byte(pk.Tape[c]))
	}
	return buf
}

func applyStream(canon, msg []byte) []byte {
	out := make([]byte, len(msg))
	var ctr [4]byte
	off := 0
	var n uint32
	for off < len(msg) {
		binary.BigEndian.PutUint32(ctr[:], n)
		sum := sha256.Sum256(append(append([]byte{}, canon...), ctr[:]...))
		off += copy(out[off:], sum[:])
		n++
	}
	for i := range msg {
		out[i] ^= msg[i]
	}
	return out
}

func cellsOf(tape map[int]int) []int {
	ones := make([]int, 0, len(tape))
	for cell := range tape {
		ones = append(ones, cell)
	}
	sortInts(ones)
	return ones
}

func sortInts(v []int) {
	for i := 1; i < len(v); i++ {
		j := i
		for j > 0 && v[j] < v[j-1] {
			v[j], v[j-1] = v[j-1], v[j]
			j--
		}
	}
}

func sameTape(a, b map[int]int) bool {
	ca, cb := cellsOf(a), cellsOf(b)
	if len(ca) != len(cb) {
		return false
	}
	for i := range ca {
		if ca[i] != cb[i] || a[ca[i]] != b[cb[i]] {
			return false
		}
	}
	return true
}
