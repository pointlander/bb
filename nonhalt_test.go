// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"testing"
)

func TestNonhaltRoundTrip(t *testing.T) {
	priv, err := GenerateNonhalt(64)
	if err != nil {
		t.Fatal(err)
	}
	pub := priv.Public()
	if pub.Machine != nonhaltMachine || pub.Budget != 64 {
		t.Fatalf("public instance %s budget %d", pub.Machine, pub.Budget)
	}
	msg := []byte("hidden by the schema, not by the tape")
	ct, err := pub.Encrypt(msg)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(ct, msg) {
		t.Fatal("ciphertext contains the plaintext")
	}
	got, err := priv.Decrypt(ct)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, msg) {
		t.Fatalf("got %q", got)
	}
	other, err := pub.Encrypt(msg)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(ct, other) {
		t.Fatal("two encryptions were identical")
	}
	steps, err := certifyNonhalt(MustParse(priv.Machine), priv.Cert, priv.Budget)
	if err != nil {
		t.Fatal(err)
	}
	if steps > priv.Budget {
		t.Fatalf("certificate used %d steps, budget %d", steps, priv.Budget)
	}
	tight := *priv
	tight.Budget = steps - 1
	if _, err := tight.Decrypt(ct); err == nil {
		t.Fatal("budget below the certified block opened the ciphertext")
	}
}

func TestNonhaltStepBudgetDoesNotOpen(t *testing.T) {
	priv, err := GenerateNonhalt(64)
	if err != nil {
		t.Fatal(err)
	}
	m := MustParse(priv.Machine)
	snap := Snap{}
	for i := 0; i < priv.Budget; i++ {
		next, err := m.Step(snap)
		if err != nil || next.Q >= m.N {
			t.Fatalf("machine halted at step %d", i)
		}
		snap = next
	}
	pub := priv.Public()
	msg := []byte("not on the tape")
	ct, err := pub.Encrypt(msg)
	if err != nil {
		t.Fatal(err)
	}
	bad := priv.Cert
	bad.Delta = -bad.Delta
	broken := *priv
	broken.Cert = bad
	if _, err := broken.Decrypt(ct); err == nil {
		t.Fatal("altered schema opened the ciphertext")
	}
	for i := range ct {
		tampered := bytes.Clone(ct)
		tampered[i] ^= 1
		if _, err := priv.Decrypt(tampered); err == nil {
			t.Fatalf("changed byte %d opened", i)
		}
	}
}

func TestNonhaltDeciderRecomputesKey(t *testing.T) {
	priv, err := GenerateNonhalt(64)
	if err != nil {
		t.Fatal(err)
	}
	msg := []byte("recomputed")
	ct, err := priv.Public().Encrypt(msg)
	if err != nil {
		t.Fatal(err)
	}
	bs, _, ok := solveBounce(MustParse(priv.Machine))
	if !ok {
		t.Fatal("solveBounce missed the public machine")
	}
	derived, err := nonhaltKey(bs)
	if err != nil {
		t.Fatal(err)
	}
	recomputed := *priv
	recomputed.Cert = bs
	recomputed.k = derived
	got, err := recomputed.Decrypt(ct)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, msg) {
		t.Fatalf("decider-derived key produced %q", got)
	}
}
