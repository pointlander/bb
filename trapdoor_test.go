// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import "testing"

func TestTrapdoorRoundTrip(t *testing.T) {
	pub, key, err := MintTrapdoor(1)
	if err != nil {
		t.Fatal(err)
	}
	if pub.Times != 2 || pub.Width != 1 || len(key.Frames) != 2 || key.Frames[1].A != 1 {
		t.Fatalf("public times=%d width=%d frames=%v", pub.Times, pub.Width, key.Frames)
	}
	h, err := pub.P.compileHalting(pub.Times, pub.Width)
	if err != nil {
		t.Fatal(err)
	}
	bits := h.assignment(key.Frames)
	if ok, msg := pub.System.Satisfied(Solution{Val: bits}); !ok {
		t.Fatal(msg)
	}
	zeros := make([]int, len(bits))
	if ok, _ := pub.System.Satisfied(Solution{Val: zeros}); ok {
		t.Fatal("zero assignment satisfies the public halt polynomial")
	}

	for _, message := range []int{0, 1} {
		ct, err := pub.Encrypt(message)
		if err != nil {
			t.Fatal(err)
		}
		got, err := key.Decrypt(ct)
		if err != nil {
			t.Fatalf("message %d: %v", message, err)
		}
		if got != message {
			t.Fatalf("message %d decrypted as %d", message, got)
		}
	}

	ct, err := pub.Encrypt(1)
	if err != nil {
		t.Fatal(err)
	}
	got, verdict, err := ct.Search(3, 1)
	if err != nil {
		t.Fatal(err)
	}
	if verdict != VerdictHalt || got != 1 {
		t.Fatalf("fitting box: verdict %s message %d", verdict, got)
	}
}

func TestTrapdoorNarrowBox(t *testing.T) {
	pub, _, err := MintTrapdoor(1)
	if err != nil {
		t.Fatal(err)
	}
	ct, err := pub.Encrypt(1)
	if err != nil {
		t.Fatal(err)
	}
	got, verdict, err := ct.Search(2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if verdict != VerdictUnknown || got != 0 {
		t.Fatalf("narrow box: verdict %s message %d", verdict, got)
	}
}

func TestTrapdoorAboveSpinBound(t *testing.T) {
	pub, key, err := MintTrapdoor(2)
	if err != nil {
		t.Fatal(err)
	}
	ct, err := pub.Encrypt(1)
	if err != nil {
		t.Fatal(err)
	}
	got, err := key.Decrypt(ct)
	if err != nil {
		t.Fatal(err)
	}
	if got != 1 {
		t.Fatalf("decrypted %d", got)
	}
	_, verdict, err := ct.Search(4, 2)
	if err == nil {
		t.Fatalf("search above %d spins returned %s", maxExactSpins, verdict)
	}
}

func TestTrapdoorRejectsForeignWitness(t *testing.T) {
	pub1, key1, err := MintTrapdoor(1)
	if err != nil {
		t.Fatal(err)
	}
	pub2, key2, err := MintTrapdoor(2)
	if err != nil {
		t.Fatal(err)
	}
	ct1, err := pub1.Encrypt(1)
	if err != nil {
		t.Fatal(err)
	}
	ct2, err := pub2.Encrypt(1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := key1.Decrypt(ct2); err == nil {
		t.Fatal("shorter witness opened a longer ciphertext")
	}
	if _, err := key2.Decrypt(ct1); err == nil {
		t.Fatal("longer witness opened a shorter ciphertext")
	}
	bad := key1
	bad.Frames = append([]Frame(nil), key1.Frames...)
	bad.Frames[len(bad.Frames)-1].A = 0
	if _, err := bad.Decrypt(ct1); err == nil {
		t.Fatal("altered junction opened the ciphertext")
	}
}
