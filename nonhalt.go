// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
)

// Non-halting witness encryption, for one restricted domain.
//
// The public key is a machine that does not halt, a step budget, and an
// X25519 point. The private key is a bouncer schema for that machine. The
// schema is a finite certificate that the blank-tape run lengthens one
// block of ones forever. Checking it replays the tape only until the
// first certified block, which is inside the budget, then checks the
// schema symbolically. Stepping the machine for the whole budget does not
// produce that certificate and does not decide non-halting.
//
// The X25519 scalar is derived from the schema, so opening the ciphertext
// requires the certificate. Anyone can encrypt to the public point.
//
// solveBounce recomputes this schema from the public machine. An adversary
// who may run that proof search learns the private scalar. The step budget
// is the restriction that keeps the certificate private; the bouncer
// decider is outside that restriction.

const (
	nonhaltVersion = 2
	nonhaltInfo    = "bb nonhalt witness v1"
	nonhaltMachine = "1RB0LB_1LC1RB_0LZ1LA"
	nonhaltKeyLen  = 32
	nonhaltPoint   = 32
	nonhaltNonce   = 12
	nonhaltTag     = 16
)

// A NonhaltPublic is the instance a sender can encrypt to.
type NonhaltPublic struct {
	Machine string
	Budget  int
	k       *ecdh.PublicKey
}

// A NonhaltPrivate is the bouncer certificate and the scalar it derives.
type NonhaltPrivate struct {
	Machine string
	Budget  int
	Cert    bounceSet
	k       *ecdh.PrivateKey
}

// GenerateNonhalt draws the private key for the fixed bouncer instance.
// budget is the largest number of concrete transition steps decryption
// may spend reaching the certified block.
func GenerateNonhalt(budget int) (*NonhaltPrivate, error) {
	if budget < 1 {
		return nil, fmt.Errorf("budget %d", budget)
	}
	m := MustParse(nonhaltMachine)
	bs, _, ok := solveBounce(m)
	if !ok {
		return nil, fmt.Errorf("no bouncer certificate")
	}
	if _, err := certifyNonhalt(m, bs, budget); err != nil {
		return nil, err
	}
	priv, err := nonhaltKey(bs)
	if err != nil {
		return nil, err
	}
	return &NonhaltPrivate{Machine: nonhaltMachine, Budget: budget, Cert: bs, k: priv}, nil
}

// Public returns the instance and the curve point. The schema is not copied
// into the public value.
func (k *NonhaltPrivate) Public() *NonhaltPublic {
	if k == nil || k.k == nil {
		return nil
	}
	return &NonhaltPublic{Machine: k.Machine, Budget: k.Budget, k: k.k.PublicKey()}
}

// Encrypt seals plaintext for pub. The sender does not receive the schema
// and does not step the machine.
func (pub *NonhaltPublic) Encrypt(plaintext []byte) ([]byte, error) {
	if pub == nil || pub.k == nil {
		return nil, fmt.Errorf("missing public key")
	}
	eph, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	shared, err := eph.ECDH(pub.k)
	if err != nil {
		return nil, err
	}
	defer wipe(shared)
	ephPub := eph.PublicKey().Bytes()
	key, err := nonhaltSealKey(shared, ephPub)
	if err != nil {
		return nil, err
	}
	defer wipe(key)
	aead, err := nonhaltAEAD(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, nonhaltNonce)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	sealed := aead.Seal(nil, nonce, plaintext, ephPub)
	out := make([]byte, 0, 1+len(ephPub)+len(nonce)+len(sealed))
	out = append(out, nonhaltVersion)
	out = append(out, ephPub...)
	out = append(out, nonce...)
	out = append(out, sealed...)
	return out, nil
}

// Decrypt checks the schema inside the step budget and opens the seal.
// A schema that does not certify this machine, or whose first block lies
// past the budget, returns an error and no plaintext.
func (k *NonhaltPrivate) Decrypt(ciphertext []byte) ([]byte, error) {
	if k == nil || k.k == nil {
		return nil, fmt.Errorf("missing private key")
	}
	m := MustParse(k.Machine)
	if _, err := certifyNonhalt(m, k.Cert, k.Budget); err != nil {
		return nil, err
	}
	derived, err := nonhaltKey(k.Cert)
	if err != nil {
		return nil, err
	}
	if !derived.Equal(k.k) {
		return nil, fmt.Errorf("seal check failed")
	}
	if len(ciphertext) < 1+nonhaltPoint+nonhaltNonce+nonhaltTag || ciphertext[0] != nonhaltVersion {
		return nil, fmt.Errorf("seal check failed")
	}
	ephPub := ciphertext[1 : 1+nonhaltPoint]
	nonce := ciphertext[1+nonhaltPoint : 1+nonhaltPoint+nonhaltNonce]
	sealed := ciphertext[1+nonhaltPoint+nonhaltNonce:]
	remote, err := ecdh.X25519().NewPublicKey(ephPub)
	if err != nil {
		return nil, fmt.Errorf("seal check failed")
	}
	shared, err := k.k.ECDH(remote)
	if err != nil {
		return nil, fmt.Errorf("seal check failed")
	}
	defer wipe(shared)
	key, err := nonhaltSealKey(shared, ephPub)
	if err != nil {
		return nil, err
	}
	defer wipe(key)
	aead, err := nonhaltAEAD(key)
	if err != nil {
		return nil, err
	}
	plain, err := aead.Open(nil, nonce, sealed, ephPub)
	if err != nil {
		return nil, fmt.Errorf("seal check failed")
	}
	return plain, nil
}

// certifyNonhalt reports how many concrete steps reach the certified
// block. The schema check itself does not step the open-ended run.
func certifyNonhalt(m Machine, bs bounceSet, budget int) (int, error) {
	if budget < 1 {
		return 0, fmt.Errorf("budget %d", budget)
	}
	steps, err := reachAnchor(m, bs, budget)
	if err != nil {
		return 0, err
	}
	sch, err := proveSchema(m, bs.L0, bs.Q, bs.Side, bs.Prefix, bs.Motif, bs.Suffix, bs.L0, bs.RepsB)
	if err != nil {
		return 0, err
	}
	if sch.modulus != bs.Modulus || sch.growth != bs.Growth || sch.repsA != bs.RepsA || sch.repsB != bs.RepsB || sch.delta != bs.Delta {
		return 0, fmt.Errorf("schema does not match the certificate")
	}
	return steps, nil
}

func reachAnchor(m Machine, bs bounceSet, budget int) (int, error) {
	snap := Snap{}
	for step := 0; step <= budget; step++ {
		if side, L, ok := snapShape(snap); ok && snap.Q == bs.Q && side == bs.Side && L == bs.L0 {
			return step, nil
		}
		if step == budget {
			break
		}
		next, err := m.Step(snap)
		if err != nil || next.Q >= m.N {
			return 0, fmt.Errorf("machine halted inside the budget")
		}
		snap = next
	}
	return 0, fmt.Errorf("certified block is past the budget of %d steps", budget)
}

func nonhaltKey(bs bounceSet) (*ecdh.PrivateKey, error) {
	sum := sha256.Sum256(canonBounce(bs))
	raw, err := hkdf.Key(sha256.New, sum[:], nil, nonhaltInfo, nonhaltKeyLen)
	if err != nil {
		return nil, err
	}
	defer wipe(raw)
	return ecdh.X25519().NewPrivateKey(raw)
}

func nonhaltSealKey(shared, ephPub []byte) ([]byte, error) {
	return hkdf.Key(sha256.New, shared, ephPub, nonhaltInfo, nonhaltKeyLen)
}

func nonhaltAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

func canonBounce(bs bounceSet) []byte {
	var buf []byte
	put := func(v int) {
		var b [8]byte
		binary.LittleEndian.PutUint64(b[:], uint64(int64(v)))
		buf = append(buf, b[:]...)
	}
	putToks := func(toks []bTok) {
		put(len(toks))
		for _, t := range toks {
			sweep := 0
			if t.Sweep {
				sweep = 1
			}
			put(sweep)
			put(t.Q)
			put(t.Sym)
			put(t.W)
			put(t.Dir)
			put(t.Nq)
		}
	}
	put(bs.Q)
	put(bs.Side)
	put(bs.L0)
	put(bs.Growth)
	put(bs.Modulus)
	put(bs.RepsA)
	put(bs.RepsB)
	put(bs.Delta)
	putToks(bs.Prefix)
	putToks(bs.Motif)
	putToks(bs.Suffix)
	return buf
}
