// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// A storyModel is the Minsky program in a .m file plus the milestone names
// that program records.
type storyModel struct {
	question   string
	milestones []string
	program    Program
}

// loadStoryModel reads a Minsky program. Instruction lines are
// "inc REG NEXT", "dec REG POS ZERO", and "halt". Other recognized
// lines name the question, the registers, and the milestones.
func loadStoryModel(path string) (storyModel, error) {
	f, err := os.Open(path)
	if err != nil {
		return storyModel{}, err
	}
	defer f.Close()
	var out storyModel
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		switch fields[0] {
		case "question":
			if len(fields) != 2 {
				return storyModel{}, fmt.Errorf("question: %q", line)
			}
			out.question = fields[1]
		case "register":
			if len(fields) != 3 {
				return storyModel{}, fmt.Errorf("register: %q", line)
			}
		case "milestone":
			if len(fields) != 2 {
				return storyModel{}, fmt.Errorf("milestone: %q", line)
			}
			out.milestones = append(out.milestones, fields[1])
		case "halt":
			if len(fields) != 1 {
				return storyModel{}, fmt.Errorf("halt: %q", line)
			}
			out.program = append(out.program, Instr{Op: OpHalt})
		case "inc":
			if len(fields) != 3 {
				return storyModel{}, fmt.Errorf("inc: %q", line)
			}
			reg, err := storyReg(fields[1])
			if err != nil {
				return storyModel{}, err
			}
			next, err := strconv.Atoi(fields[2])
			if err != nil {
				return storyModel{}, fmt.Errorf("inc: %q", line)
			}
			out.program = append(out.program, Instr{Op: OpInc, Reg: reg, Next: next})
		case "dec":
			if len(fields) != 4 {
				return storyModel{}, fmt.Errorf("dec: %q", line)
			}
			reg, err := storyReg(fields[1])
			if err != nil {
				return storyModel{}, err
			}
			pos, err := strconv.Atoi(fields[2])
			if err != nil {
				return storyModel{}, fmt.Errorf("dec: %q", line)
			}
			zero, err := strconv.Atoi(fields[3])
			if err != nil {
				return storyModel{}, fmt.Errorf("dec: %q", line)
			}
			out.program = append(out.program, Instr{Op: OpDec, Reg: reg, Pos: pos, Zero: zero})
		default:
			return storyModel{}, fmt.Errorf("unknown line %q", line)
		}
	}
	if err := sc.Err(); err != nil {
		return storyModel{}, err
	}
	if out.question == "" || len(out.milestones) == 0 {
		return storyModel{}, fmt.Errorf("model needs a question and a milestone")
	}
	if err := out.program.validate(); err != nil {
		return storyModel{}, err
	}
	return out, nil
}

func storyReg(s string) (int, error) {
	switch s {
	case "a":
		return 0, nil
	case "b":
		return 1, nil
	default:
		return 0, fmt.Errorf("register %q", s)
	}
}

// bruteOracle enumerates the run from blank registers. Halt is an executed
// halt instruction. Loop is a repeated configuration. Unknown means neither
// appeared within limit steps. Unknown is not a proof that the machine is
// undecidable.
func bruteOracle(p Program, limit int) (Verdict, []Frame, error) {
	if err := p.validate(); err != nil {
		return VerdictUnknown, nil, err
	}
	if limit < 0 {
		return VerdictUnknown, nil, fmt.Errorf("limit %d", limit)
	}
	seen := make(map[Frame]int, limit+1)
	pc, a, b := 0, 0, 0
	frames := make([]Frame, 0, limit+1)
	for step := 0; step <= limit; step++ {
		if pc < 0 || pc >= len(p) {
			return VerdictUnknown, frames, fmt.Errorf("pc %d", pc)
		}
		frame := Frame{PC: pc, A: a, B: b}
		ins := p[pc]
		if ins.Op == OpHalt {
			frames = append(frames, frame)
			return VerdictHalt, frames, nil
		}
		if _, ok := seen[frame]; ok {
			frames = append(frames, frame)
			return VerdictLoop, frames, nil
		}
		seen[frame] = step
		frames = append(frames, frame)
		if step == limit {
			break
		}
		switch ins.Op {
		case OpInc:
			if ins.Reg == 0 {
				a++
			} else {
				b++
			}
			pc = ins.Next
		case OpDec:
			if ins.Reg == 0 {
				if a == 0 {
					pc = ins.Zero
				} else {
					a--
					pc = ins.Pos
				}
			} else if b == 0 {
				pc = ins.Zero
			} else {
				b--
				pc = ins.Pos
			}
		default:
			return VerdictUnknown, frames, fmt.Errorf("opcode %s", ins.Op)
		}
	}
	return VerdictUnknown, frames, nil
}
