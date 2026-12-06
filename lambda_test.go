// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"os"
	"strings"
	"testing"
)

func TestLambdaImplication(t *testing.T) {
	s, err := parseLambdaProof(`
atom A
theorem id : A -> A = \x : A. x;
`)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.check(); err != nil {
		t.Fatal(err)
	}
	if s.theorems[0].typ.String() != "A -> A" {
		t.Fatalf("type %s", s.theorems[0].typ)
	}
}

func TestLambdaConjunction(t *testing.T) {
	s, err := parseLambdaProof(`
atom A
atom B
assume a : A
assume b : B
theorem swap : B * A = pair(b, a);
theorem left : A = fst pair(a, b);
`)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.check(); err != nil {
		t.Fatal(err)
	}
	if s.theorems[0].typ.String() != "B * A" || s.theorems[1].typ.String() != "A" {
		t.Fatalf("types %s, %s", s.theorems[0].typ, s.theorems[1].typ)
	}
}

func TestLambdaRejectsSelfApplication(t *testing.T) {
	s, err := parseLambdaProof(`
atom A
theorem omega : A -> A = \x : A. x x;
`)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.check(); err == nil {
		t.Fatal("self-application was accepted")
	}
}

func TestLambdaProductBindsTighterThanArrow(t *testing.T) {
	s, err := parseLambdaProof(`
atom Auth
atom Forged
theorem shape : Auth * Forged -> False = \both : Auth * Forged. both;
`)
	if err != nil {
		t.Fatal(err)
	}
	// The body is a conjunction, so the declared arrow to False is rejected.
	// The parsed type is still (Auth * Forged) -> False.
	if s.theorems[0].typ.String() != "(Auth * Forged) -> False" {
		t.Fatalf("type %s", s.theorems[0].typ)
	}
	if err := s.check(); err == nil {
		t.Fatal("conjunction was accepted as False")
	}
}

func TestHunterBidenLambdaProof(t *testing.T) {
	m, err := loadStoryModel("testdata/hunter_biden_consistency.m")
	if err != nil {
		t.Fatal(err)
	}
	proof, err := loadLambdaProof("testdata/hunter_biden_consistency.lambda")
	if err != nil {
		t.Fatal(err)
	}
	if err := proof.check(); err != nil {
		t.Fatal(err)
	}
	if len(proof.theorems) != 1 || proof.theorems[0].name != "consistent" {
		t.Fatalf("theorems %d", len(proof.theorems))
	}
	got := proof.theorems[0].typ.String()
	const want = "Auth * ((Auth * Forged) -> False)"
	if got != want {
		t.Fatalf("type %s", got)
	}
	for _, name := range m.milestones {
		if !proof.theorems[0].term.mentions(name) {
			t.Fatalf("proof does not use %s", name)
		}
	}

	buf, err := os.ReadFile("testdata/hunter_biden_consistency.lambda")
	if err != nil {
		t.Fatal(err)
	}
	both, err := parseLambdaProof(string(buf) + `
theorem both_bits : Auth * Forged =
  pair(partial_email_auth_2022_03, letter_no_evidence_2020_10_19);
`)
	if err != nil {
		t.Fatal(err)
	}
	err = both.check()
	if err == nil || !strings.Contains(err.Error(), "both_bits") || !strings.Contains(err.Error(), "Forged") {
		t.Fatalf("both bits: %v", err)
	}
}
