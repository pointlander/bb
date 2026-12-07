// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"math/bits"
)

// A TrapdoorPublic is a register machine that halts with the secret in A,
// together with the halt polynomial of that run. The solution vector is
// not part of the public value.
//
// The machine is straight-line: one increment of A per unit of the secret,
// then halt. Its text therefore lists the secret. Counting those
// instructions, or stepping the program, recovers it whenever the run is
// short. Decrypt does not read the secret that way. It substitutes the
// stored trace into the halt polynomial. Search asks SolveIsing.
type TrapdoorPublic struct {
	P      Program
	Times  int
	Width  int
	System System
}

// A TrapdoorKey is the halting trace of the public machine, from blank
// registers. The last frame sits on the halt instruction with A = Secret.
type TrapdoorKey struct {
	Secret int
	Frames []Frame
}

// A TrapdoorCipher is the public machine with its halt instruction replaced
// by one increment of B per unit of the message, then a new halt. The final
// B of a halting run is the message. Those increments are visible in the
// program text.
type TrapdoorCipher struct {
	P Program
}

// MintTrapdoor publishes the straight-line machine for secret and keeps
// the halting trace. secret is a natural number.
func MintTrapdoor(secret int) (TrapdoorPublic, TrapdoorKey, error) {
	if secret < 0 {
		return TrapdoorPublic{}, TrapdoorKey{}, fmt.Errorf("secret %d", secret)
	}
	p := make(Program, secret+1)
	for i := 0; i < secret; i++ {
		p[i] = Instr{Op: OpInc, Reg: 0, Next: i + 1}
	}
	p[secret] = Instr{Op: OpHalt}
	if err := p.validate(); err != nil {
		return TrapdoorPublic{}, TrapdoorKey{}, err
	}
	frames, halted := p.Run(0, 0, secret+1)
	if !halted || len(frames) != secret+1 {
		return TrapdoorPublic{}, TrapdoorKey{}, fmt.Errorf("secret %d did not halt in %d steps", secret, secret+1)
	}
	owned := append([]Frame(nil), frames...)
	width := regWidth(owned)
	sys, sol, err := p.BoundedSystem(len(owned), width)
	if err != nil {
		return TrapdoorPublic{}, TrapdoorKey{}, err
	}
	if ok, msg := sys.Satisfied(sol); !ok {
		return TrapdoorPublic{}, TrapdoorKey{}, fmt.Errorf("public halt polynomial: %s", msg)
	}
	pub := TrapdoorPublic{P: p, Times: len(owned), Width: width, System: sys}
	key := TrapdoorKey{Secret: secret, Frames: owned}
	return pub, key, nil
}

// Encrypt appends message increments of B. message is a natural number.
// The sender does not run the machine.
func (pub TrapdoorPublic) Encrypt(message int) (TrapdoorCipher, error) {
	if message < 0 {
		return TrapdoorCipher{}, fmt.Errorf("message %d", message)
	}
	halt := -1
	for i, ins := range pub.P {
		if ins.Op == OpHalt {
			if halt >= 0 {
				return TrapdoorCipher{}, fmt.Errorf("more than one halt instruction")
			}
			halt = i
		}
	}
	if halt < 0 || halt != len(pub.P)-1 {
		return TrapdoorCipher{}, fmt.Errorf("halt is not the last instruction")
	}
	out := make(Program, 0, halt+message+1)
	out = append(out, pub.P[:halt]...)
	for j := 0; j < message; j++ {
		out = append(out, Instr{Op: OpInc, Reg: 1, Next: halt + j + 1})
	}
	out = append(out, Instr{Op: OpHalt})
	if err := out.validate(); err != nil {
		return TrapdoorCipher{}, err
	}
	return TrapdoorCipher{P: out}, nil
}

// Decrypt extends the stored trace through the ciphertext suffix and
// substitutes those frames into the halt polynomial. The final B is the
// message when that vector is a zero and the final A is the secret.
func (key TrapdoorKey) Decrypt(c TrapdoorCipher) (int, error) {
	frames, err := key.extend(c)
	if err != nil {
		return 0, err
	}
	if err := c.certify(frames); err != nil {
		return 0, err
	}
	last := frames[len(frames)-1]
	if last.A != key.Secret {
		return 0, fmt.Errorf("halt register A = %d, secret %d", last.A, key.Secret)
	}
	return last.B, nil
}

// Search asks SolveIsing for a halting run inside the box. A halt verdict
// yields the final B. Unknown yields no message: this box has neither a
// halting zero nor a loop zero. A witness wider than maxExactSpins returns
// the search error. The program is not stepped.
func (c TrapdoorCipher) Search(times, width int) (int, Verdict, error) {
	verdict, frames, err := c.P.SolveIsing(times, width)
	if err != nil {
		return 0, VerdictUnknown, err
	}
	if verdict != VerdictHalt {
		return 0, verdict, nil
	}
	return frames[len(frames)-1].B, verdict, nil
}

// extend replays the stored frames on the ciphertext, then steps from the
// junction until halt. The junction is the old halt instruction, which the
// ciphertext replaced with the first instruction of the suffix.
func (key TrapdoorKey) extend(c TrapdoorCipher) ([]Frame, error) {
	if len(key.Frames) == 0 {
		return nil, fmt.Errorf("empty witness")
	}
	frames := append([]Frame(nil), key.Frames...)
	for t := 0; t < len(frames)-1; t++ {
		next, err := stepConfig(c.P, frames[t])
		if err != nil || next != frames[t+1] {
			return nil, fmt.Errorf("witness disagrees with the ciphertext at step %d", t)
		}
	}
	cur := frames[len(frames)-1]
	if cur.A != key.Secret || cur.B != 0 {
		return nil, fmt.Errorf("junction A=%d B=%d", cur.A, cur.B)
	}
	for guard := 0; guard <= len(c.P); guard++ {
		if cur.PC < 0 || cur.PC >= len(c.P) {
			return nil, fmt.Errorf("pc %d", cur.PC)
		}
		if c.P[cur.PC].Op == OpHalt {
			return frames, nil
		}
		next, err := stepConfig(c.P, cur)
		if err != nil {
			return nil, err
		}
		frames = append(frames, next)
		cur = next
	}
	return nil, fmt.Errorf("suffix did not halt")
}

// certify reports whether frames are a zero of the ciphertext's halt
// polynomial. The solution checked is frames, not a run rediscovered
// from blank registers.
func (c TrapdoorCipher) certify(frames []Frame) error {
	if len(frames) == 0 {
		return fmt.Errorf("empty witness")
	}
	width := regWidth(frames)
	h, err := c.P.compileHalting(len(frames), width)
	if err != nil {
		return err
	}
	bits := h.assignment(frames)
	sys, sol := bitSystem(h.names, h.pen, bits, "halting run")
	if ok, msg := sys.Satisfied(sol); !ok {
		return fmt.Errorf("%s", msg)
	}
	last := frames[len(frames)-1]
	if last.PC < 0 || last.PC >= len(c.P) || c.P[last.PC].Op != OpHalt {
		return fmt.Errorf("witness does not end on halt")
	}
	return nil
}

func regWidth(frames []Frame) int {
	hi := 0
	for _, f := range frames {
		if f.A > hi {
			hi = f.A
		}
		if f.B > hi {
			hi = f.B
		}
	}
	w := bits.Len(uint(hi))
	if w == 0 {
		return 1
	}
	return w
}

func stepConfig(p Program, f Frame) (Frame, error) {
	if f.PC < 0 || f.PC >= len(p) {
		return Frame{}, fmt.Errorf("pc %d", f.PC)
	}
	ins := p[f.PC]
	switch ins.Op {
	case OpInc:
		if ins.Reg == 0 {
			f.A++
		} else if ins.Reg == 1 {
			f.B++
		} else {
			return Frame{}, fmt.Errorf("register %d", ins.Reg)
		}
		f.PC = ins.Next
		return f, nil
	case OpDec:
		if ins.Reg == 0 {
			if f.A == 0 {
				f.PC = ins.Zero
			} else {
				f.A--
				f.PC = ins.Pos
			}
		} else if ins.Reg == 1 {
			if f.B == 0 {
				f.PC = ins.Zero
			} else {
				f.B--
				f.PC = ins.Pos
			}
		} else {
			return Frame{}, fmt.Errorf("register %d", ins.Reg)
		}
		return f, nil
	case OpHalt:
		return Frame{}, fmt.Errorf("halt")
	default:
		return Frame{}, fmt.Errorf("opcode %s", ins.Op)
	}
}
