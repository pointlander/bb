// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"crypto/sha256"
	"testing"
)

func TestPublicTapeOpensTheCiphertext(t *testing.T) {
	sk, err := GenerateKey(32)
	if err != nil {
		t.Fatal(err)
	}
	plain := []byte("sha256tm public key")
	ct := sk.Encrypt(plain)
	got, err := sk.Decrypt(ct)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("private open %q", got)
	}
	if !bytes.Equal(sk.Open(ct), plain) {
		t.Fatalf("public open %q", sk.Open(ct))
	}
}

func TestSignatureVerifies(t *testing.T) {
	sk, err := GenerateSig()
	if err != nil {
		t.Fatal(err)
	}
	msg := []byte("one-time")
	sig := sk.Sign(msg)
	if !sk.Pub.Verify(msg, sig) {
		t.Fatal("verify")
	}
	if sk.Pub.Verify([]byte("other"), sig) {
		t.Fatal("other message verified")
	}
	sig.Seeds[0][0] ^= 0xff
	if sk.Pub.Verify(msg, sig) {
		t.Fatal("tampered seed verified")
	}
}

func TestSecondSignatureRevealsTheOtherSeed(t *testing.T) {
	sk, err := GenerateSig()
	if err != nil {
		t.Fatal(err)
	}
	m1 := []byte("alpha")
	m2 := []byte("beta")
	s1 := sk.Sign(m1)
	s2 := sk.Sign(m2)
	d1 := sha256.Sum256(m1)
	d2 := sha256.Sum256(m2)
	leaked := 0
	for i := 0; i < 256; i++ {
		b1 := digestBit(d1, i)
		b2 := digestBit(d2, i)
		if b1 == b2 {
			continue
		}
		leaked++
		h1, t1 := replay(s1.Seeds[i], sk.Pub.Steps)
		h2, t2 := replay(s2.Seeds[i], sk.Pub.Steps)
		if h1 != sk.Pub.Half[i][b1].Head || !sameTape(t1, sk.Pub.Half[i][b1].Tape) {
			t.Fatalf("bit %d seed from the first signature", i)
		}
		if h2 != sk.Pub.Half[i][b2].Head || !sameTape(t2, sk.Pub.Half[i][b2].Tape) {
			t.Fatalf("bit %d seed from the second signature", i)
		}
	}
	if leaked == 0 {
		t.Fatal("message hashes did not differ in any bit")
	}
}

func TestOneStepTapeHasAShortPreimage(t *testing.T) {
	sk, err := GenerateKey(1)
	if err != nil {
		t.Fatal(err)
	}
	forged, err := forgeOneStep(sk.Head, sk.Tape)
	if err != nil {
		t.Fatal(err)
	}
	head, tape := replay(forged, 1)
	if head != sk.Head || !sameTape(tape, sk.Tape) {
		t.Fatal("forged seed does not replay")
	}
	if bytes.Equal(forged, sk.Seed) {
		t.Fatal("search returned the drawn seed")
	}
}
