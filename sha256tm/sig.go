// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
)

// sigSteps is the length of the walk published for each Lamport seed.
// A walk of one step publishes one digest byte and one direction.
// TestOneStepTapeHasAShortPreimage finds another seed that replays to
// that tape.
const sigSteps = 32

// A SigPublic is a one-time signature key. Half[i][b] is the tape of the
// seed that stands for bit b of message-hash position i.
type SigPublic struct {
	Steps int
	Half  [256][2]TapePub
}

// A TapePub is the head and the non-blank cells of one walk.
type TapePub struct {
	Head int
	Tape map[int]int
}

// A SigPrivate holds both seeds for each bit of a SHA-256 message digest.
type SigPrivate struct {
	Seeds [256][2][]byte
	Pub   SigPublic
}

// A Signature reveals one seed per digest bit.
type Signature struct {
	Seeds [256][]byte
}

// GenerateSig draws 512 seeds and publishes the walk of each one.
func GenerateSig() (*SigPrivate, error) {
	sk := &SigPrivate{Pub: SigPublic{Steps: sigSteps}}
	for i := 0; i < 256; i++ {
		for b := 0; b < 2; b++ {
			seed := make([]byte, 32)
			if _, err := rand.Read(seed); err != nil {
				return nil, err
			}
			head, tape := replay(seed, sigSteps)
			sk.Seeds[i][b] = seed
			sk.Pub.Half[i][b] = TapePub{Head: head, Tape: tape}
		}
	}
	return sk, nil
}

// Sign reveals the seed selected by each bit of SHA-256(message).
func (sk *SigPrivate) Sign(message []byte) Signature {
	sum := sha256.Sum256(message)
	var sig Signature
	for i := 0; i < 256; i++ {
		b := digestBit(sum, i)
		sig.Seeds[i] = append([]byte{}, sk.Seeds[i][b]...)
	}
	return sig
}

// Verify replays each revealed seed for Pub.Steps and compares the tape
// with the half selected by SHA-256(message).
func (pk SigPublic) Verify(message []byte, sig Signature) bool {
	if pk.Steps < 1 {
		return false
	}
	sum := sha256.Sum256(message)
	for i := 0; i < 256; i++ {
		if len(sig.Seeds[i]) == 0 {
			return false
		}
		b := digestBit(sum, i)
		head, tape := replay(sig.Seeds[i], pk.Steps)
		if head != pk.Half[i][b].Head || !sameTape(tape, pk.Half[i][b].Tape) {
			return false
		}
	}
	return true
}

func digestBit(sum [32]byte, i int) int {
	return int((sum[i/8] >> (i % 8)) & 1)
}

// forgeOneStep searches for a seed other than the one that was drawn
// whose single step reproduces head and tape.
func forgeOneStep(head int, tape map[int]int) ([]byte, error) {
	for n := uint32(0); n < 1<<20; n++ {
		seed := []byte{byte(n), byte(n >> 8), byte(n >> 16), byte(n >> 24)}
		h, got := replay(seed, 1)
		if h == head && sameTape(got, tape) {
			return seed, nil
		}
	}
	return nil, fmt.Errorf("no one-step preimage in 2^20 seeds")
}
