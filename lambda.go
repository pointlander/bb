// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"os"
	"unicode"
	"unicode/utf8"
)

// A lambda script is a simply-typed lambda calculus proof. Under the
// Curry-Howard reading, a term is a proof of its type: an arrow is an
// implication, a product is a conjunction, and False is an empty type
// with no introduction form. check accepts the script when every theorem
// term has the type written for it. The checker does not search for a proof.
// Conjunction is written pair(left, right) and eliminated by fst and snd.

type typeKind int

const (
	tyAtom typeKind = iota
	tyArrow
	tyProd
	tyFalse
)

type ltype struct {
	kind        typeKind
	name        string
	left, right *ltype
}

type termKind int

const (
	tmVar termKind = iota
	tmLam
	tmApp
	tmPair
	tmFst
	tmSnd
)

type lterm struct {
	kind        termKind
	name        string
	line        int
	typ         *ltype
	fn, arg     *lterm
	left, right *lterm
	body        *lterm
}

type binding struct {
	name string
	typ  *ltype
}

type lambdaTheorem struct {
	name string
	typ  *ltype
	term *lterm
}

type lambdaScript struct {
	atoms    []string
	assume   []binding
	theorems []lambdaTheorem
}

func loadLambdaProof(path string) (lambdaScript, error) {
	buf, err := os.ReadFile(path)
	if err != nil {
		return lambdaScript{}, err
	}
	return parseLambdaProof(string(buf))
}

func (s lambdaScript) check() error {
	if len(s.theorems) == 0 {
		return fmt.Errorf("proof needs a theorem")
	}
	for _, th := range s.theorems {
		got, err := infer(s.assume, th.term)
		if err != nil {
			return fmt.Errorf("theorem %s: %w", th.name, err)
		}
		if !typeEqual(got, th.typ) {
			return fmt.Errorf("theorem %s has type %s, want %s", th.name, got, th.typ)
		}
	}
	return nil
}

func (t *lterm) mentions(name string) bool {
	if t == nil {
		return false
	}
	switch t.kind {
	case tmVar:
		return t.name == name
	case tmLam:
		return t.body.mentions(name)
	case tmApp, tmFst, tmSnd:
		return t.fn.mentions(name) || t.arg.mentions(name)
	case tmPair:
		return t.left.mentions(name) || t.right.mentions(name)
	default:
		return false
	}
}

func infer(ctx []binding, t *lterm) (*ltype, error) {
	switch t.kind {
	case tmVar:
		typ, ok := lookup(ctx, t.name)
		if !ok {
			return nil, fmt.Errorf("line %d: unbound %s", t.line, t.name)
		}
		return typ, nil
	case tmLam:
		body, err := infer(append(ctx, binding{name: t.name, typ: t.typ}), t.body)
		if err != nil {
			return nil, err
		}
		return &ltype{kind: tyArrow, left: t.typ, right: body}, nil
	case tmApp:
		fn, err := infer(ctx, t.fn)
		if err != nil {
			return nil, err
		}
		if fn.kind != tyArrow {
			return nil, fmt.Errorf("line %d: %s has type %s, which is not an implication", t.line, t.fn, fn)
		}
		arg, err := infer(ctx, t.arg)
		if err != nil {
			return nil, err
		}
		if !typeEqual(arg, fn.left) {
			return nil, fmt.Errorf("line %d: %s has type %s, want %s", t.arg.line, t.arg, arg, fn.left)
		}
		return fn.right, nil
	case tmPair:
		left, err := infer(ctx, t.left)
		if err != nil {
			return nil, err
		}
		right, err := infer(ctx, t.right)
		if err != nil {
			return nil, err
		}
		return &ltype{kind: tyProd, left: left, right: right}, nil
	case tmFst, tmSnd:
		arg, err := infer(ctx, t.arg)
		if err != nil {
			return nil, err
		}
		if arg.kind != tyProd {
			return nil, fmt.Errorf("line %d: %s has type %s, which is not a conjunction", t.line, t.arg, arg)
		}
		if t.kind == tmFst {
			return arg.left, nil
		}
		return arg.right, nil
	default:
		return nil, fmt.Errorf("line %d: unknown term", t.line)
	}
}

func lookup(ctx []binding, name string) (*ltype, bool) {
	for i := len(ctx) - 1; i >= 0; i-- {
		if ctx[i].name == name {
			return ctx[i].typ, true
		}
	}
	return nil, false
}

func typeEqual(a, b *ltype) bool {
	if a.kind != b.kind {
		return false
	}
	switch a.kind {
	case tyAtom:
		return a.name == b.name
	case tyFalse:
		return true
	case tyArrow, tyProd:
		return typeEqual(a.left, b.left) && typeEqual(a.right, b.right)
	default:
		return false
	}
}

const (
	precLow   = 0
	precArrow = 1
	precProd  = 2
)

func (t *ltype) String() string {
	return t.str(precLow)
}

func (t *ltype) str(prec int) string {
	switch t.kind {
	case tyAtom:
		return t.name
	case tyFalse:
		return "False"
	case tyArrow:
		s := t.left.str(precProd+1) + " -> " + t.right.str(precArrow)
		if prec > precArrow {
			return "(" + s + ")"
		}
		return s
	case tyProd:
		s := t.left.str(precProd+1) + " * " + t.right.str(precProd)
		if prec > precProd {
			return "(" + s + ")"
		}
		return s
	default:
		return "?"
	}
}

func (t *lterm) String() string {
	switch t.kind {
	case tmVar:
		return t.name
	case tmLam:
		return "\\" + t.name + " : " + t.typ.String() + ". " + t.body.String()
	case tmApp:
		return t.fn.String() + " " + t.arg.String()
	case tmPair:
		return "pair(" + t.left.String() + ", " + t.right.String() + ")"
	case tmFst:
		return "fst " + t.arg.String()
	case tmSnd:
		return "snd " + t.arg.String()
	default:
		return "?"
	}
}

type tokKind int

const (
	tokEOF tokKind = iota
	tokIdent
	tokAtom
	tokAssume
	tokTheorem
	tokFalse
	tokPair
	tokFst
	tokSnd
	tokLambda
	tokArrow
	tokColon
	tokDot
	tokStar
	tokEq
	tokSemi
	tokComma
	tokLParen
	tokRParen
	tokBad
)

type token struct {
	kind tokKind
	text string
	line int
}

type parser struct {
	src   string
	i     int
	line  int
	tok   token
	atoms map[string]bool
}

func parseLambdaProof(src string) (lambdaScript, error) {
	p := &parser{src: src, line: 1, atoms: map[string]bool{}}
	p.next()
	var s lambdaScript
	assumed := map[string]bool{}
	for p.tok.kind != tokEOF {
		switch p.tok.kind {
		case tokAtom:
			p.next()
			line := p.tok.line
			name, err := p.ident()
			if err != nil {
				return lambdaScript{}, err
			}
			if p.atoms[name] {
				return lambdaScript{}, fmt.Errorf("line %d: duplicate atom %s", line, name)
			}
			p.atoms[name] = true
			s.atoms = append(s.atoms, name)
		case tokAssume:
			line := p.tok.line
			p.next()
			name, err := p.ident()
			if err != nil {
				return lambdaScript{}, err
			}
			if assumed[name] {
				return lambdaScript{}, fmt.Errorf("line %d: duplicate assumption %s", line, name)
			}
			if err := p.expect(tokColon, ":"); err != nil {
				return lambdaScript{}, err
			}
			typ, err := p.parseType()
			if err != nil {
				return lambdaScript{}, err
			}
			assumed[name] = true
			s.assume = append(s.assume, binding{name: name, typ: typ})
		case tokTheorem:
			line := p.tok.line
			p.next()
			name, err := p.ident()
			if err != nil {
				return lambdaScript{}, err
			}
			if err := p.expect(tokColon, ":"); err != nil {
				return lambdaScript{}, err
			}
			typ, err := p.parseType()
			if err != nil {
				return lambdaScript{}, err
			}
			if err := p.expect(tokEq, "="); err != nil {
				return lambdaScript{}, err
			}
			term, err := p.parseTerm()
			if err != nil {
				return lambdaScript{}, err
			}
			if err := p.expect(tokSemi, ";"); err != nil {
				return lambdaScript{}, fmt.Errorf("line %d: theorem %s: %w", line, name, err)
			}
			s.theorems = append(s.theorems, lambdaTheorem{name: name, typ: typ, term: term})
		default:
			return lambdaScript{}, fmt.Errorf("line %d: unexpected %s", p.tok.line, p.tok.text)
		}
	}
	if len(s.theorems) == 0 {
		return lambdaScript{}, fmt.Errorf("proof needs a theorem")
	}
	return s, nil
}

func (p *parser) parseType() (*ltype, error) {
	left, err := p.parseProd()
	if err != nil {
		return nil, err
	}
	if p.tok.kind == tokArrow {
		p.next()
		right, err := p.parseType()
		if err != nil {
			return nil, err
		}
		return &ltype{kind: tyArrow, left: left, right: right}, nil
	}
	return left, nil
}

func (p *parser) parseProd() (*ltype, error) {
	left, err := p.parseBaseType()
	if err != nil {
		return nil, err
	}
	if p.tok.kind == tokStar {
		p.next()
		right, err := p.parseProd()
		if err != nil {
			return nil, err
		}
		return &ltype{kind: tyProd, left: left, right: right}, nil
	}
	return left, nil
}

func (p *parser) parseBaseType() (*ltype, error) {
	switch p.tok.kind {
	case tokFalse:
		p.next()
		return &ltype{kind: tyFalse}, nil
	case tokIdent:
		name := p.tok.text
		line := p.tok.line
		if !p.atoms[name] {
			return nil, fmt.Errorf("line %d: unknown atom %s", line, name)
		}
		p.next()
		return &ltype{kind: tyAtom, name: name}, nil
	case tokLParen:
		p.next()
		typ, err := p.parseType()
		if err != nil {
			return nil, err
		}
		if err := p.expect(tokRParen, ")"); err != nil {
			return nil, err
		}
		return typ, nil
	default:
		return nil, fmt.Errorf("line %d: expected a type, got %s", p.tok.line, p.tok.text)
	}
}

func (p *parser) parseTerm() (*lterm, error) {
	if p.tok.kind == tokLambda {
		return p.parseLam()
	}
	return p.parseApp()
}

func (p *parser) parseLam() (*lterm, error) {
	line := p.tok.line
	p.next()
	name, err := p.ident()
	if err != nil {
		return nil, err
	}
	if err := p.expect(tokColon, ":"); err != nil {
		return nil, err
	}
	typ, err := p.parseType()
	if err != nil {
		return nil, err
	}
	if err := p.expect(tokDot, "."); err != nil {
		return nil, err
	}
	body, err := p.parseTerm()
	if err != nil {
		return nil, err
	}
	return &lterm{kind: tmLam, name: name, line: line, typ: typ, body: body}, nil
}

func (p *parser) parseApp() (*lterm, error) {
	fn, err := p.parsePrefix()
	if err != nil {
		return nil, err
	}
	for p.startsPrefix() {
		arg, err := p.parsePrefix()
		if err != nil {
			return nil, err
		}
		fn = &lterm{kind: tmApp, line: fn.line, fn: fn, arg: arg}
	}
	return fn, nil
}

func (p *parser) startsPrefix() bool {
	switch p.tok.kind {
	case tokIdent, tokLParen, tokFst, tokSnd, tokPair:
		return true
	default:
		return false
	}
}

func (p *parser) parsePrefix() (*lterm, error) {
	switch p.tok.kind {
	case tokIdent:
		term := &lterm{kind: tmVar, name: p.tok.text, line: p.tok.line}
		p.next()
		return term, nil
	case tokLParen:
		p.next()
		term, err := p.parseTerm()
		if err != nil {
			return nil, err
		}
		if err := p.expect(tokRParen, ")"); err != nil {
			return nil, err
		}
		return term, nil
	case tokFst, tokSnd:
		kind := tmFst
		if p.tok.kind == tokSnd {
			kind = tmSnd
		}
		line := p.tok.line
		p.next()
		arg, err := p.parsePrefix()
		if err != nil {
			return nil, err
		}
		return &lterm{kind: kind, line: line, arg: arg}, nil
	case tokPair:
		line := p.tok.line
		p.next()
		if err := p.expect(tokLParen, "("); err != nil {
			return nil, err
		}
		left, err := p.parseTerm()
		if err != nil {
			return nil, err
		}
		if err := p.expect(tokComma, ","); err != nil {
			return nil, err
		}
		right, err := p.parseTerm()
		if err != nil {
			return nil, err
		}
		if err := p.expect(tokRParen, ")"); err != nil {
			return nil, err
		}
		return &lterm{kind: tmPair, line: line, left: left, right: right}, nil
	default:
		return nil, fmt.Errorf("line %d: expected a term, got %s", p.tok.line, p.tok.text)
	}
}

func (p *parser) ident() (string, error) {
	if p.tok.kind != tokIdent {
		return "", fmt.Errorf("line %d: expected a name, got %s", p.tok.line, p.tok.text)
	}
	name := p.tok.text
	p.next()
	return name, nil
}

func (p *parser) expect(kind tokKind, what string) error {
	if p.tok.kind != kind {
		return fmt.Errorf("line %d: expected %s, got %s", p.tok.line, what, p.tok.text)
	}
	p.next()
	return nil
}

func (p *parser) next() {
	p.skip()
	if p.i >= len(p.src) {
		p.tok = token{kind: tokEOF, text: "eof", line: p.line}
		return
	}
	line := p.line
	r, w := utf8.DecodeRuneInString(p.src[p.i:])
	switch r {
	case '\\':
		p.i += w
		p.tok = token{kind: tokLambda, text: "\\", line: line}
	case ':':
		p.i += w
		p.tok = token{kind: tokColon, text: ":", line: line}
	case '.':
		p.i += w
		p.tok = token{kind: tokDot, text: ".", line: line}
	case '*':
		p.i += w
		p.tok = token{kind: tokStar, text: "*", line: line}
	case '=':
		p.i += w
		p.tok = token{kind: tokEq, text: "=", line: line}
	case ';':
		p.i += w
		p.tok = token{kind: tokSemi, text: ";", line: line}
	case ',':
		p.i += w
		p.tok = token{kind: tokComma, text: ",", line: line}
	case '(':
		p.i += w
		p.tok = token{kind: tokLParen, text: "(", line: line}
	case ')':
		p.i += w
		p.tok = token{kind: tokRParen, text: ")", line: line}
	case '-':
		if p.i+1 < len(p.src) && p.src[p.i+1] == '>' {
			p.i += 2
			p.tok = token{kind: tokArrow, text: "->", line: line}
			return
		}
		p.i += w
		p.tok = token{kind: tokBad, text: string(r), line: line}
	default:
		if isNameStart(r) {
			start := p.i
			p.i += w
			for p.i < len(p.src) {
				r, w = utf8.DecodeRuneInString(p.src[p.i:])
				if !isNameCont(r) {
					break
				}
				p.i += w
			}
			text := p.src[start:p.i]
			p.tok = token{kind: classify(text), text: text, line: line}
			return
		}
		p.i += w
		p.tok = token{kind: tokBad, text: string(r), line: line}
	}
}

func classify(text string) tokKind {
	switch text {
	case "atom":
		return tokAtom
	case "assume":
		return tokAssume
	case "theorem":
		return tokTheorem
	case "False":
		return tokFalse
	case "pair":
		return tokPair
	case "fst":
		return tokFst
	case "snd":
		return tokSnd
	default:
		return tokIdent
	}
}

func (p *parser) skip() {
	for p.i < len(p.src) {
		r, w := utf8.DecodeRuneInString(p.src[p.i:])
		if r == '#' {
			for p.i < len(p.src) && p.src[p.i] != '\n' {
				p.i++
			}
			continue
		}
		if r == '\n' {
			p.line++
			p.i += w
			continue
		}
		if unicode.IsSpace(r) {
			p.i += w
			continue
		}
		return
	}
}

func isNameStart(r rune) bool {
	return unicode.IsLetter(r) || r == '_'
}

func isNameCont(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}
