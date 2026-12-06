// Copyright 2026 The BB Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"fmt"
	"sort"
)

// A Closed certificate is a finite n-gram closed position set.
//
// A local window is a state and Radius cells on each side of the head.
// Left and Right are the n-grams observed on those sides of the head.
// Hist is fixed history 1: cell 0 is a pristine blank, and any other
// cell stores the base symbol together with the transition that wrote
// it. The machine still reads only the base symbol.
//
// Theorem. Suppose the blank window and the blank n-gram are in the
// set. Suppose every window's transition is defined and does not halt,
// the n-gram on the side opposite the move belongs to that side, and
// every alphabet symbol whose pushed n-gram belongs to the move side
// produces a window that is already in the set. Then every local
// window of the blank-tape run is in the set, none of them halts, and
// the machine never halts.
type Closed struct {
	Radius int
	Hist   bool
	Alpha  int
	State  []int
	Cells  [][]byte
	Left   [][]byte
	Right  [][]byte
}

const cpsMaxCell = 21

type cpsKey struct {
	st   uint8
	cell [cpsMaxCell]uint8
}

type gramKey struct {
	cell [cpsMaxCell]uint8
}

// solveClosed searches plain n-gram closures and then fixed-history-1
// closures. The first set that closes is the certificate.
func solveClosed(m Machine) (Witness, bool) {
	for _, hist := range []bool{false, true} {
		limit := 8
		if hist {
			limit = 5
		}
		for radius := 1; radius <= limit; radius++ {
			cs, err := closeNGram(m, radius, hist, 4096)
			if err == nil {
				return Witness{M: m, Kind: KindClosed, Closed: &cs}, true
			}
		}
	}
	return Witness{}, false
}

func closeNGram(m Machine, radius int, hist bool, maxCtx int) (Closed, error) {
	ncell := 2*radius + 1
	if radius < 1 || ncell > cpsMaxCell || m.N < 1 {
		return Closed{}, fmt.Errorf("bad parameters")
	}
	alpha := 2
	if hist {
		alpha = 4*m.N + 1
	}
	seen := map[cpsKey]struct{}{cpsKey{}: {}}
	left := map[gramKey]struct{}{gramKey{}: {}}
	right := map[gramKey]struct{}{gramKey{}: {}}
	for {
		if len(seen) > maxCtx {
			return Closed{}, fmt.Errorf("more than %d windows", maxCtx)
		}
		keys := make([]cpsKey, 0, len(seen))
		for k := range seen {
			keys = append(keys, k)
		}
		progress := false
		for _, c := range keys {
			if int(c.st) >= m.N {
				return Closed{}, fmt.Errorf("state %d", c.st)
			}
			bit := cellBit(int(c.cell[radius]), hist)
			tr := m.T[c.st][bit]
			if !tr.Defined || tr.Next < 0 || tr.Next >= m.N {
				return Closed{}, fmt.Errorf("halt or undefined from %d on %d", c.st, bit)
			}
			moveRight := tr.Dir == 1
			fall := gramOf(c, radius, !moveRight)
			bag := &left
			if moveRight {
				bag = &left
			} else {
				bag = &right
			}
			if _, ok := (*bag)[fall]; !ok {
				(*bag)[fall] = struct{}{}
				progress = true
			}
			wsym := writeSym(tr.Write, int(c.st), bit, hist)
			for e := 0; e < alpha; e++ {
				nxt := pushCtx(c, radius, moveRight, wsym, tr.Next, e)
				lead := gramOf(nxt, radius, moveRight)
				leadBag := &right
				if !moveRight {
					leadBag = &left
				}
				if _, ok := (*leadBag)[lead]; !ok {
					continue
				}
				if _, ok := seen[nxt]; !ok {
					seen[nxt] = struct{}{}
					progress = true
				}
			}
		}
		if !progress {
			cs := exportClosed(radius, hist, alpha, seen, left, right)
			if !cs.closedUnder(m) {
				return Closed{}, fmt.Errorf("verifier rejected a fixpoint of %d windows", len(seen))
			}
			return cs, nil
		}
	}
}

// A block configuration is one window of the closed position set.
// Dir is 0 for left and 1 for right. The head sits on the inner edge
// of the block in front of it.
type blockSet struct {
	Block  int
	Hist   bool
	Alpha  int
	State  []int
	Dir    []int
	Window [][]byte
	Left   [][2][]byte
	Right  [][2][]byte
}

type bkey struct {
	st  uint8
	dir uint8
	win string
}

const (
	blockRun = iota
	blockLoop
	blockHalt
	blockLimit
)

type bout struct {
	kind int
	st   uint8
	dir  uint8
	win  string
}

// solveBlock searches Skelet's closed position set. The window is three
// blocks. Fixed history 1 is tried after the plain symbol alphabet.
func solveBlock(m Machine) (blockSet, bool) {
	for _, hist := range []bool{false, true} {
		for _, blocks := range []int{3, 4, 5} {
			for block := 1; block <= 3; block++ {
				bs, err := closeBlock(m, block, blocks, hist, 4000, 8000)
				if err == nil {
					return bs, true
				}
			}
		}
	}
	return blockSet{}, false
}

func closeBlock(m Machine, block, blocks int, hist bool, maxCfg, maxSteps int) (blockSet, error) {
	if block < 1 || blocks < 2 || m.N < 1 {
		return blockSet{}, fmt.Errorf("bad parameters")
	}
	window := blocks * block
	alpha := 2
	if hist {
		alpha = 4*m.N + 1
	}
	blank := string(bytes.Repeat([]byte{0}, block))
	cont := [2]map[string]map[string]struct{}{
		{blank: {blank: {}}},
		{blank: {blank: {}}},
	}
	start := bkey{st: 0, dir: 1, win: string(bytes.Repeat([]byte{0}, window))}
	todo := map[bkey]struct{}{start: {}}
	done := map[bkey]bout{}
	for iter := 0; iter < maxCfg; iter++ {
		for len(todo) > 0 {
			if len(done)+len(todo) > maxCfg {
				return blockSet{}, fmt.Errorf("more than %d windows", maxCfg)
			}
			wave := make([]bkey, 0, len(todo))
			for k := range todo {
				wave = append(wave, k)
			}
			todo = map[bkey]struct{}{}
			for _, cfg := range wave {
				if _, ok := done[cfg]; ok {
					continue
				}
				out := simOff(m, cfg, block, hist, maxSteps)
				done[cfg] = out
				if out.kind == blockHalt || out.kind == blockLimit {
					return blockSet{}, fmt.Errorf("sim %d from state %d dir %d win %v", out.kind, cfg.st, cfg.dir, []byte(cfg.win))
				}
				if out.kind == blockLoop {
					continue
				}
				blockUpdate(cfg, out, block, cont, todo, done)
			}
		}
		modified := false
		for cfg, out := range done {
			if out.kind != blockRun {
				continue
			}
			if blockUpdate(cfg, out, block, cont, todo, done) {
				modified = true
			}
		}
		if !modified && len(todo) == 0 {
			bs := exportBlock(block, hist, alpha, done, cont)
			if !bs.blockClosed(m, maxSteps) {
				return blockSet{}, fmt.Errorf("verifier rejected")
			}
			return bs, nil
		}
	}
	return blockSet{}, fmt.Errorf("iteration limit")
}

func simOff(m Machine, cfg bkey, block int, hist bool, maxSteps int) bout {
	w := []byte(cfg.win)
	pos := blockHead(int(cfg.dir), block, len(w))
	st := int(cfg.st)
	dir := int(cfg.dir)
	seen := make(map[string]struct{}, 16)
	for step := 0; step < maxSteps; step++ {
		if pos < 0 || pos >= len(w) {
			return bout{kind: blockRun, st: uint8(st), dir: uint8(dir), win: string(w)}
		}
		sig := fmt.Sprintf("%d:%d:%s", st, pos, w)
		if _, ok := seen[sig]; ok {
			return bout{kind: blockLoop}
		}
		seen[sig] = struct{}{}
		bit := cellBit(int(w[pos]), hist)
		if bit != 0 && bit != 1 {
			return bout{kind: blockHalt}
		}
		tr := m.T[st][bit]
		if !tr.Defined || tr.Next < 0 || tr.Next >= m.N {
			return bout{kind: blockHalt}
		}
		sym := writeSym(tr.Write, st, bit, hist)
		if sym < 0 || sym > 255 {
			return bout{kind: blockHalt}
		}
		w[pos] = byte(sym)
		if tr.Dir == 1 {
			pos++
		} else {
			pos--
		}
		st = tr.Next
		dir = tr.Dir
	}
	return bout{kind: blockLimit}
}

func blockHead(dir, block, n int) int {
	if dir == 0 {
		return block - 1
	}
	return n - block
}

func blockSlice(win string, block, dir, index int) string {
	start := index * block
	if dir == 1 {
		start = len(win) - (index+1)*block
	}
	if start < 0 || start+block > len(win) {
		return ""
	}
	return win[start : start+block]
}

func shiftFront(win string, dir int, front string) string {
	block := len(front)
	if dir == 0 {
		return front + win[:len(win)-block]
	}
	return win[block:] + front
}

func blockUpdate(old bkey, out bout, block int, cont [2]map[string]map[string]struct{}, todo map[bkey]struct{}, done map[bkey]bout) bool {
	mod := false
	front := int(out.dir)
	behind := 1 - front
	b0 := blockSlice(out.win, block, behind, 0)
	b1 := blockSlice(out.win, block, behind, 1)
	if b0 == "" || b1 == "" {
		return false
	}
	if addEdge(cont, behind, b1, b0) {
		mod = true
	}
	oldB0 := blockSlice(old.win, block, behind, 0)
	dsts := make([]string, 0, len(cont[behind][oldB0]))
	for dst := range cont[behind][oldB0] {
		dsts = append(dsts, dst)
	}
	for _, dst := range dsts {
		if addEdge(cont, behind, b0, dst) {
			mod = true
		}
	}
	oldFront := blockSlice(old.win, block, front, 0)
	fronts := make([]string, 0, len(cont[front][oldFront]))
	for dst := range cont[front][oldFront] {
		fronts = append(fronts, dst)
	}
	for _, dst := range fronts {
		nxt := bkey{st: out.st, dir: out.dir, win: shiftFront(out.win, front, dst)}
		if _, ok := done[nxt]; ok {
			continue
		}
		if _, ok := todo[nxt]; ok {
			continue
		}
		todo[nxt] = struct{}{}
		mod = true
	}
	return mod
}

func addEdge(cont [2]map[string]map[string]struct{}, dir int, src, dst string) bool {
	if cont[dir][src] == nil {
		cont[dir][src] = map[string]struct{}{}
	}
	if _, ok := cont[dir][src][dst]; ok {
		return false
	}
	cont[dir][src][dst] = struct{}{}
	return true
}

func exportBlock(block int, hist bool, alpha int, done map[bkey]bout, cont [2]map[string]map[string]struct{}) blockSet {
	keys := make([]bkey, 0, len(done))
	for k := range done {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].st != keys[j].st {
			return keys[i].st < keys[j].st
		}
		if keys[i].dir != keys[j].dir {
			return keys[i].dir < keys[j].dir
		}
		return keys[i].win < keys[j].win
	})
	bs := blockSet{Block: block, Hist: hist, Alpha: alpha}
	for _, k := range keys {
		bs.State = append(bs.State, int(k.st))
		bs.Dir = append(bs.Dir, int(k.dir))
		bs.Window = append(bs.Window, []byte(k.win))
	}
	bs.Left = edgeList(cont[0])
	bs.Right = edgeList(cont[1])
	return bs
}

func edgeList(m map[string]map[string]struct{}) [][2][]byte {
	var out [][2][]byte
	for src, dsts := range m {
		for dst := range dsts {
			out = append(out, [2][]byte{[]byte(src), []byte(dst)})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if c := bytes.Compare(out[i][0], out[j][0]); c != 0 {
			return c < 0
		}
		return bytes.Compare(out[i][1], out[j][1]) < 0
	})
	return out
}

func (bs blockSet) blockClosed(m Machine, maxSteps int) bool {
	if bs.Block < 1 || len(bs.State) == 0 || len(bs.State) != len(bs.Dir) || len(bs.State) != len(bs.Window) {
		return false
	}
	window := len(bs.Window[0])
	if window < 2*bs.Block || window%bs.Block != 0 {
		return false
	}
	done := make(map[bkey]bout, len(bs.State))
	for i := range bs.State {
		if len(bs.Window[i]) != window {
			return false
		}
		k := bkey{st: uint8(bs.State[i]), dir: uint8(bs.Dir[i]), win: string(bs.Window[i])}
		done[k] = simOff(m, k, bs.Block, bs.Hist, maxSteps)
	}
	cont := [2]map[string]map[string]struct{}{
		edgeMap(bs.Left),
		edgeMap(bs.Right),
	}
	blank := string(bytes.Repeat([]byte{0}, bs.Block))
	if _, ok := cont[0][blank][blank]; !ok {
		return false
	}
	if _, ok := cont[1][blank][blank]; !ok {
		return false
	}
	start := bkey{st: 0, dir: 1, win: string(bytes.Repeat([]byte{0}, window))}
	if _, ok := done[start]; !ok {
		return false
	}
	todo := map[bkey]struct{}{}
	for cfg, out := range done {
		if out.kind == blockHalt || out.kind == blockLimit {
			return false
		}
		if out.kind == blockLoop {
			continue
		}
		if blockUpdate(cfg, out, bs.Block, cont, todo, done) {
			return false
		}
		if len(todo) != 0 {
			return false
		}
	}
	return true
}

func edgeMap(edges [][2][]byte) map[string]map[string]struct{} {
	m := map[string]map[string]struct{}{}
	for _, e := range edges {
		src, dst := string(e[0]), string(e[1])
		if m[src] == nil {
			m[src] = map[string]struct{}{}
		}
		m[src][dst] = struct{}{}
	}
	return m
}

// solveSkelet is Skelet's closed position set: a window of T cells and
// atoms of N cells, with the adjacency graph keyed by a prefix of P
// cells. Fixed history 1 is tried when the plain alphabet does not close.
func solveSkelet(m Machine) (bool, int, int, int, bool) {
	for _, hist := range []bool{false, true} {
		for T := 2; T <= 12; T++ {
			for N := 1; N < T; N++ {
				for P := 1; P <= N && N+P <= T; P++ {
					if skelet(m, N, T, P, hist, 5000) {
						return true, N, T, P, hist
					}
				}
			}
		}
	}
	return false, 0, 0, 0, false
}

// A skelet certificate is one closed window of T cells. The adjacency
// graphs are keyed by a P-cell prefix and point at N-cell atoms.
// Left exits extend the right graph, and right exits extend the left
// graph, matching Skelet's prefix rule.
type skeletSet struct {
	N, T, P int
	Hist    bool
	Alpha   int
	Left    [][2]string
	Right   [][2]string
	// Configs are the windows that were simulated: state, head, tape
	// on entry. Exit is blockLoop when the head never leaves, otherwise
	// blockRun. Exit tape and state are the configuration at exit.
	State    []int
	Pos      []int
	Tape     []string
	ExitKind []int
	ExitPos  []int
	ExitTape []string
	ExitSt   []int
}

type skeletItem struct {
	pos int
	tap string
	st  int
}

type skeletFin struct {
	tn string
	sn int
}

func skelet(m Machine, N, T, P int, hist bool, maxCfg int) bool {
	ss, ok := closeSkelet(m, N, T, P, hist, maxCfg)
	return ok && ss.N == N
}

// closeSkelet runs one parameter set. ok is false when the set meets a
// halt, an undefined transition, the step cap, or the configuration cap.
func closeSkelet(m Machine, N, T, P int, hist bool, maxCfg int) (skeletSet, bool) {
	var none skeletSet
	if N < 1 || P < 1 || P > N || T < N+P {
		return none, false
	}
	zeroP := string(bytes.Repeat([]byte{0}, P))
	zeroN := string(bytes.Repeat([]byte{0}, N))
	leftg := map[string]map[string]struct{}{zeroP: {zeroN: {}}}
	rightg := map[string]map[string]struct{}{zeroP: {zeroN: {}}}
	finL := map[string][]skeletFin{}
	finR := map[string][]skeletFin{}
	copyL := map[string]map[string]struct{}{}
	copyR := map[string]map[string]struct{}{}
	blank := string(bytes.Repeat([]byte{0}, T))
	queue := []skeletItem{{pos: T - N, tap: blank, st: 0}}
	seen := map[skeletItem]struct{}{}
	queued := map[skeletItem]struct{}{queue[0]: {}}
	var rec []skeletItem
	exitKind := map[skeletItem]int{}
	exitPos := map[skeletItem]int{}
	exitTape := map[skeletItem]string{}
	exitSt := map[skeletItem]int{}

	push := func(it skeletItem) {
		if _, ok := seen[it]; ok {
			return
		}
		if _, ok := queued[it]; ok {
			return
		}
		queued[it] = struct{}{}
		queue = append(queue, it)
	}
	// addAtom inserts the edge src → dst and copies it onto every
	// prefix that inherits src's edges. Finished simulations whose
	// prefix is src are queued with that atom shifted in.
	var addAtom func(g, copies map[string]map[string]struct{}, fin map[string][]skeletFin, src, dst string, right bool)
	addAtom = func(g, copies map[string]map[string]struct{}, fin map[string][]skeletFin, src, dst string, right bool) {
		type pair struct{ a, b string }
		toadd := []pair{{src, dst}}
		for len(toadd) > 0 {
			a, b := toadd[len(toadd)-1].a, toadd[len(toadd)-1].b
			toadd = toadd[:len(toadd)-1]
			if g[a] == nil {
				g[a] = map[string]struct{}{}
			}
			if _, ok := g[a][b]; ok {
				continue
			}
			g[a][b] = struct{}{}
			for ia := range copies[a] {
				toadd = append(toadd, pair{ia, b})
			}
			for _, f := range fin[a] {
				if right {
					push(skeletItem{pos: T - N, tap: (f.tn + b)[N:], st: f.sn})
				} else {
					push(skeletItem{pos: N - 1, tap: (b + f.tn)[:T], st: f.sn})
				}
			}
		}
	}

	for len(queue) > 0 {
		if len(seen) >= maxCfg {
			return none, false
		}
		it := queue[0]
		queue = queue[1:]
		delete(queued, it)
		if _, ok := seen[it]; ok {
			continue
		}
		seen[it] = struct{}{}
		rec = append(rec, it)
		pos, tap, st, kind := segRun(m, it.tap, it.pos, it.st, hist, 4000)
		exitKind[it] = kind
		exitPos[it] = pos
		exitTape[it] = tap
		exitSt[it] = st
		if kind == blockHalt || kind == blockLimit {
			return none, false
		}
		if kind == blockLoop {
			continue
		}
		tn := tap
		if pos < 0 {
			orig := it.tap[:P]
			finL[orig] = append(finL[orig], skeletFin{tn: tn, sn: st})
			if leftg[orig] == nil {
				return none, false
			}
			for a := range leftg[orig] {
				push(skeletItem{pos: N - 1, tap: (a + tn)[:T], st: st})
			}
			mid := tn[T-N-P : T-N]
			newAtom := tn[T-N:]
			if _, ok := rightg[mid][newAtom]; !ok {
				addAtom(rightg, copyR, finR, mid, newAtom, true)
			}
			newPfx := tn[T-P:]
			origPfx := it.tap[T-P:]
			if origPfx != newPfx {
				if copyR[origPfx] == nil {
					copyR[origPfx] = map[string]struct{}{}
				}
				copyR[origPfx][newPfx] = struct{}{}
				if rightg[newPfx] == nil {
					rightg[newPfx] = map[string]struct{}{}
				}
				for a := range rightg[origPfx] {
					if _, ok := rightg[newPfx][a]; !ok {
						addAtom(rightg, copyR, finR, newPfx, a, true)
					}
				}
			}
			continue
		}
		if pos < T {
			return none, false
		}
		orig := it.tap[T-P:]
		finR[orig] = append(finR[orig], skeletFin{tn: tn, sn: st})
		if rightg[orig] == nil {
			return none, false
		}
		for a := range rightg[orig] {
			push(skeletItem{pos: T - N, tap: (tn + a)[N:], st: st})
		}
		mid := tn[N : N+P]
		newAtom := tn[:N]
		if _, ok := leftg[mid][newAtom]; !ok {
			addAtom(leftg, copyL, finL, mid, newAtom, false)
		}
		newPfx := tn[:P]
		origPfx := it.tap[:P]
		if origPfx != newPfx {
			if copyL[origPfx] == nil {
				copyL[origPfx] = map[string]struct{}{}
			}
			copyL[origPfx][newPfx] = struct{}{}
			if leftg[newPfx] == nil {
				leftg[newPfx] = map[string]struct{}{}
			}
			for a := range leftg[origPfx] {
				if _, ok := leftg[newPfx][a]; !ok {
					addAtom(leftg, copyL, finL, newPfx, a, false)
				}
			}
		}
	}
	alpha := 2
	if hist {
		alpha = 4*m.N + 1
	}
	ss := skeletSet{N: N, T: T, P: P, Hist: hist, Alpha: alpha}
	ss.Left = graphEdges(leftg)
	ss.Right = graphEdges(rightg)
	sort.Slice(rec, func(i, j int) bool {
		if rec[i].st != rec[j].st {
			return rec[i].st < rec[j].st
		}
		if rec[i].pos != rec[j].pos {
			return rec[i].pos < rec[j].pos
		}
		return rec[i].tap < rec[j].tap
	})
	for _, it := range rec {
		ss.State = append(ss.State, it.st)
		ss.Pos = append(ss.Pos, it.pos)
		ss.Tape = append(ss.Tape, it.tap)
		ss.ExitKind = append(ss.ExitKind, exitKind[it])
		ss.ExitPos = append(ss.ExitPos, exitPos[it])
		ss.ExitTape = append(ss.ExitTape, exitTape[it])
		ss.ExitSt = append(ss.ExitSt, exitSt[it])
	}
	if !skeletClosedUnder(m, ss) {
		return none, false
	}
	return ss, true
}

func graphEdges(g map[string]map[string]struct{}) [][2]string {
	var keys []string
	for k := range g {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var edges [][2]string
	for _, k := range keys {
		var dsts []string
		for d := range g[k] {
			dsts = append(dsts, d)
		}
		sort.Strings(dsts)
		for _, d := range dsts {
			edges = append(edges, [2]string{k, d})
		}
	}
	return edges
}

// skeletClosedUnder resimulates every stored window and requires that
// the graphs already contain every edge and continuation the run uses.
func skeletClosedUnder(m Machine, ss skeletSet) bool {
	if len(ss.Tape) == 0 || len(ss.Left) == 0 || len(ss.Right) == 0 {
		return false
	}
	left := map[string]map[string]struct{}{}
	right := map[string]map[string]struct{}{}
	for _, e := range ss.Left {
		if left[e[0]] == nil {
			left[e[0]] = map[string]struct{}{}
		}
		left[e[0]][e[1]] = struct{}{}
	}
	for _, e := range ss.Right {
		if right[e[0]] == nil {
			right[e[0]] = map[string]struct{}{}
		}
		right[e[0]][e[1]] = struct{}{}
	}
	zeroP := string(bytes.Repeat([]byte{0}, ss.P))
	zeroN := string(bytes.Repeat([]byte{0}, ss.N))
	if _, ok := left[zeroP][zeroN]; !ok {
		return false
	}
	if _, ok := right[zeroP][zeroN]; !ok {
		return false
	}
	have := map[skeletItem]int{}
	for i, tap := range ss.Tape {
		have[skeletItem{pos: ss.Pos[i], tap: tap, st: ss.State[i]}] = i
	}
	blank := string(bytes.Repeat([]byte{0}, ss.T))
	if _, ok := have[skeletItem{pos: ss.T - ss.N, tap: blank, st: 0}]; !ok {
		return false
	}
	for i, tap := range ss.Tape {
		pos, etn, st, kind := segRun(m, tap, ss.Pos[i], ss.State[i], ss.Hist, 4000)
		if kind != ss.ExitKind[i] || pos != ss.ExitPos[i] || etn != ss.ExitTape[i] || st != ss.ExitSt[i] {
			return false
		}
		if kind == blockLoop {
			continue
		}
		if kind != blockRun || (pos >= 0 && pos < ss.T) {
			return false
		}
		if pos < 0 {
			orig := tap[:ss.P]
			if len(left[orig]) == 0 {
				return false
			}
			for a := range left[orig] {
				next := skeletItem{pos: ss.N - 1, tap: (a + etn)[:ss.T], st: st}
				if _, ok := have[next]; !ok {
					return false
				}
			}
			mid := etn[ss.T-ss.N-ss.P : ss.T-ss.N]
			newAtom := etn[ss.T-ss.N:]
			if _, ok := right[mid][newAtom]; !ok {
				return false
			}
			origPfx := tap[ss.T-ss.P:]
			newPfx := etn[ss.T-ss.P:]
			if origPfx != newPfx && !graphCovers(right, origPfx, newPfx) {
				return false
			}
			continue
		}
		orig := tap[ss.T-ss.P:]
		if len(right[orig]) == 0 {
			return false
		}
		for a := range right[orig] {
			next := skeletItem{pos: ss.T - ss.N, tap: (etn + a)[ss.N:], st: st}
			if _, ok := have[next]; !ok {
				return false
			}
		}
		mid := etn[ss.N : ss.N+ss.P]
		newAtom := etn[:ss.N]
		if _, ok := left[mid][newAtom]; !ok {
			return false
		}
		origPfx := tap[:ss.P]
		newPfx := etn[:ss.P]
		if origPfx != newPfx && !graphCovers(left, origPfx, newPfx) {
			return false
		}
	}
	return true
}

func graphCovers(g map[string]map[string]struct{}, src, dst string) bool {
	for a := range g[src] {
		if _, ok := g[dst][a]; !ok {
			return false
		}
	}
	return true
}

func segRun(m Machine, tape string, pos, st int, hist bool, maxSteps int) (int, string, int, int) {
	w := []byte(tape)
	seen := map[string]struct{}{}
	for step := 0; step < maxSteps; step++ {
		if pos < 0 || pos >= len(w) {
			return pos, string(w), st, blockRun
		}
		sig := fmt.Sprintf("%d:%d:%s", st, pos, w)
		if _, ok := seen[sig]; ok {
			return pos, string(w), st, blockLoop
		}
		seen[sig] = struct{}{}
		bit := cellBit(int(w[pos]), hist)
		tr := m.T[st][bit]
		if !tr.Defined || tr.Next < 0 || tr.Next >= m.N {
			return pos, string(w), st, blockHalt
		}
		w[pos] = byte(writeSym(tr.Write, st, bit, hist))
		if tr.Dir == 1 {
			pos++
		} else {
			pos--
		}
		st = tr.Next
	}
	return pos, string(w), st, blockLimit
}

func cellBit(sym int, hist bool) int {
	if !hist || sym == 0 {
		return sym & 1
	}
	return (sym - 1) & 1
}

func writeSym(write, state, read int, hist bool) int {
	if !hist {
		return write
	}
	return 1 + (state*2+read)*2 + write
}

func gramOf(c cpsKey, radius int, right bool) gramKey {
	var g gramKey
	if right {
		for i := 0; i < radius; i++ {
			g.cell[i] = c.cell[radius+1+i]
		}
		return g
	}
	for i := 0; i < radius; i++ {
		g.cell[i] = c.cell[i]
	}
	return g
}

func pushCtx(c cpsKey, radius int, moveRight bool, wsym, next, ext int) cpsKey {
	ncell := 2*radius + 1
	var written cpsKey
	for i := 0; i < ncell; i++ {
		written.cell[i] = c.cell[i]
	}
	written.cell[radius] = uint8(wsym)
	var out cpsKey
	out.st = uint8(next)
	if moveRight {
		for i := 0; i < ncell-1; i++ {
			out.cell[i] = written.cell[i+1]
		}
		out.cell[ncell-1] = uint8(ext)
		return out
	}
	for i := 1; i < ncell; i++ {
		out.cell[i] = written.cell[i-1]
	}
	out.cell[0] = uint8(ext)
	return out
}

func exportClosed(radius int, hist bool, alpha int, seen map[cpsKey]struct{}, left, right map[gramKey]struct{}) Closed {
	ncell := 2*radius + 1
	keys := make([]cpsKey, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].st != keys[j].st {
			return keys[i].st < keys[j].st
		}
		return bytes.Compare(keys[i].cell[:ncell], keys[j].cell[:ncell]) < 0
	})
	cs := Closed{
		Radius: radius,
		Hist:   hist,
		Alpha:  alpha,
		State:  make([]int, len(keys)),
		Cells:  make([][]byte, len(keys)),
		Left:   gramsOf(radius, left),
		Right:  gramsOf(radius, right),
	}
	for i, k := range keys {
		cs.State[i] = int(k.st)
		cs.Cells[i] = append([]byte(nil), k.cell[:ncell]...)
	}
	return cs
}

func gramsOf(radius int, set map[gramKey]struct{}) [][]byte {
	out := make([][]byte, 0, len(set))
	for g := range set {
		out = append(out, append([]byte(nil), g.cell[:radius]...))
	}
	sort.Slice(out, func(i, j int) bool { return bytes.Compare(out[i], out[j]) < 0 })
	return out
}

func (cs Closed) closedUnder(m Machine) bool {
	ncell := 2*cs.Radius + 1
	if cs.Radius < 1 || ncell > cpsMaxCell || len(cs.State) != len(cs.Cells) || len(cs.State) == 0 {
		return false
	}
	alpha := 2
	if cs.Hist {
		alpha = 4*m.N + 1
	}
	if cs.Alpha != alpha {
		return false
	}
	seen := make(map[cpsKey]struct{}, len(cs.State))
	for i, st := range cs.State {
		if st < 0 || st >= m.N || len(cs.Cells[i]) != ncell {
			return false
		}
		var k cpsKey
		k.st = uint8(st)
		for j := 0; j < ncell; j++ {
			if int(cs.Cells[i][j]) >= alpha {
				return false
			}
			k.cell[j] = cs.Cells[i][j]
		}
		seen[k] = struct{}{}
	}
	if _, ok := seen[cpsKey{}]; !ok {
		return false
	}
	left := gramSet(cs.Radius, alpha, cs.Left)
	right := gramSet(cs.Radius, alpha, cs.Right)
	if left == nil || right == nil {
		return false
	}
	if _, ok := left[gramKey{}]; !ok {
		return false
	}
	if _, ok := right[gramKey{}]; !ok {
		return false
	}
	for c := range seen {
		bit := cellBit(int(c.cell[cs.Radius]), cs.Hist)
		tr := m.T[c.st][bit]
		if !tr.Defined || tr.Next < 0 || tr.Next >= m.N {
			return false
		}
		moveRight := tr.Dir == 1
		bag := left
		if !moveRight {
			bag = right
		}
		if _, ok := bag[gramOf(c, cs.Radius, !moveRight)]; !ok {
			return false
		}
		wsym := writeSym(tr.Write, int(c.st), bit, cs.Hist)
		leadBag := right
		if !moveRight {
			leadBag = left
		}
		for e := 0; e < alpha; e++ {
			nxt := pushCtx(c, cs.Radius, moveRight, wsym, tr.Next, e)
			if _, ok := leadBag[gramOf(nxt, cs.Radius, moveRight)]; !ok {
				continue
			}
			if _, ok := seen[nxt]; !ok {
				return false
			}
		}
	}
	return true
}

func gramSet(radius, alpha int, grams [][]byte) map[gramKey]struct{} {
	set := make(map[gramKey]struct{}, len(grams))
	for _, g := range grams {
		if len(g) != radius {
			return nil
		}
		var k gramKey
		for i := 0; i < radius; i++ {
			if int(g[i]) >= alpha {
				return nil
			}
			k.cell[i] = g[i]
		}
		set[k] = struct{}{}
	}
	return set
}

func lookupCtx(cs Closed, k cpsKey) int {
	ncell := 2*cs.Radius + 1
	for i, st := range cs.State {
		if st != int(k.st) || len(cs.Cells[i]) != ncell {
			continue
		}
		if bytes.Equal(cs.Cells[i], k.cell[:ncell]) {
			return i
		}
	}
	return -1
}

func lookupGram(grams [][]byte, g gramKey, radius int) int {
	for i, row := range grams {
		if bytes.Equal(row, g.cell[:radius]) {
			return i
		}
	}
	return -1
}

// emitClosed writes the Diophantine certificate of a closed position set.
// Each window steps by the transition table. A pushed symbol is kept
// only when its n-gram is one of the stored n-grams, and the resulting
// window is one of the stored windows. A symbol outside every stored
// n-gram differs from each of them in some cell.
func emitClosed(b *builder, w Witness) {
	cs := w.Closed
	if cs == nil || !cs.closedUnder(w.M) {
		b.eq("closed set", con(1))
		return
	}
	r := cs.Radius
	ncell := 2*r + 1
	for i := range cs.State {
		emitClosedCtx(b, w.M, *cs, i, ncell)
	}
}

func emitClosedCtx(b *builder, m Machine, cs Closed, i, ncell int) {
	r := cs.Radius
	q := b.fresh(fmt.Sprintf("c%d_q", i), cs.State[i])
	cells := make([]Var, ncell)
	for k := 0; k < ncell; k++ {
		cells[k] = b.fresh(fmt.Sprintf("c%d_a%d", i, k), int(cs.Cells[i][k]))
	}
	b.eq(fmt.Sprintf("c%d running", i), inStates(q, m.N-1))
	bit := cellBit(int(cs.Cells[i][r]), cs.Hist)
	s := b.fresh(fmt.Sprintf("c%d_s", i), bit)
	b.eq(fmt.Sprintf("c%d symbol bit", i), mul(variable(s), sub(variable(s), con(1))))
	if cs.Hist {
		b.eq(fmt.Sprintf("c%d base bit", i), sub(variable(s), con(bit)))
	} else {
		b.eq(fmt.Sprintf("c%d base bit", i), sub(variable(s), variable(cells[r])))
	}
	tr := m.T[cs.State[i]][bit]
	wv := b.fresh(fmt.Sprintf("c%d_w", i), tr.Write)
	dv := b.fresh(fmt.Sprintf("c%d_d", i), tr.Dir)
	nv := b.fresh(fmt.Sprintf("c%d_n", i), tr.Next)
	b.eq(fmt.Sprintf("c%d write bit", i), mul(variable(wv), sub(variable(wv), con(1))))
	b.eq(fmt.Sprintf("c%d direction bit", i), mul(variable(dv), sub(variable(dv), con(1))))
	b.eq(fmt.Sprintf("c%d next runs", i), inStates(nv, m.N-1))
	scale, wPoly, dPoly, nPoly := transitionPolys(m, q, s)
	b.eq(fmt.Sprintf("c%d write from table", i), sub(mul(con(scale), variable(wv)), wPoly))
	b.eq(fmt.Sprintf("c%d direction from table", i), sub(mul(con(scale), variable(dv)), dPoly))
	b.eq(fmt.Sprintf("c%d next from table", i), sub(mul(con(scale), variable(nv)), nPoly))

	cKey := ctxKey(cs, i)
	moveRight := tr.Dir == 1
	fall := gramOf(cKey, r, !moveRight)
	grams := cs.Left
	pos0 := 0
	if !moveRight {
		grams = cs.Right
		pos0 = r + 1
	}
	gi := lookupGram(grams, fall, r)
	if gi < 0 {
		b.eq(fmt.Sprintf("c%d falling gram", i), con(1))
		return
	}
	for t := 0; t < r; t++ {
		b.eq(fmt.Sprintf("c%d falling %d", i, t), sub(variable(cells[pos0+t]), con(int(grams[gi][t]))))
	}

	wsym := writeSym(tr.Write, cs.State[i], bit, cs.Hist)
	for e := 0; e < cs.Alpha; e++ {
		ev := b.fresh(fmt.Sprintf("c%d_e%d", i, e), e)
		nxt := pushCtx(cKey, r, moveRight, wsym, tr.Next, e)
		lead := gramOf(nxt, r, moveRight)
		newP := shiftedCells(cs.Hist, q, s, wv, dv, ev, cells, r, ncell)
		if lookupGram(sideGrams(cs, moveRight), lead, r) >= 0 {
			j := lookupCtx(cs, nxt)
			if j < 0 {
				b.eq(fmt.Sprintf("c%d ext %d", i, e), con(1))
				return
			}
			b.eq(fmt.Sprintf("c%d ext %d state", i, e), sub(variable(nv), con(cs.State[j])))
			for k := 0; k < ncell; k++ {
				b.eq(fmt.Sprintf("c%d ext %d cell %d", i, e, k), sub(newP[k], con(int(cs.Cells[j][k]))))
			}
			continue
		}
		bag := sideGrams(cs, moveRight)
		leadAt := r + 1
		if !moveRight {
			leadAt = 0
		}
		for gi, g := range bag {
			pos := -1
			for t := 0; t < r; t++ {
				if int(nxt.cell[leadAt+t]) != int(g[t]) {
					pos = t
					break
				}
			}
			if pos < 0 {
				b.eq(fmt.Sprintf("c%d ext %d outside", i, e), con(1))
				return
			}
			diff := int(nxt.cell[leadAt+pos]) - int(g[pos])
			slack := diff*diff - 1
			sv := b.fresh(fmt.Sprintf("c%d_e%d_g%d", i, e, gi), slack)
			delta := sub(newP[leadAt+pos], con(int(g[pos])))
			b.eq(fmt.Sprintf("c%d ext %d misses gram %d", i, e, gi), sub(sub(mul(delta, delta), con(1)), variable(sv)))
		}
	}
}

func ctxKey(cs Closed, i int) cpsKey {
	var k cpsKey
	k.st = uint8(cs.State[i])
	for j := 0; j < len(cs.Cells[i]) && j < cpsMaxCell; j++ {
		k.cell[j] = cs.Cells[i][j]
	}
	return k
}

func sideGrams(cs Closed, right bool) [][]byte {
	if right {
		return cs.Right
	}
	return cs.Left
}

// shiftedCells is the window after writing the center and moving one
// cell. d = 1 moves right, which shifts the window contents down and
// inserts the extension at the right end.
func shiftedCells(hist bool, q, s, w, d, ext Var, cells []Var, radius, ncell int) []Poly {
	wc := make([]Poly, ncell)
	for k := 0; k < ncell; k++ {
		if k == radius {
			wc[k] = writtenPoly(hist, q, s, w)
			continue
		}
		wc[k] = variable(cells[k])
	}
	out := make([]Poly, ncell)
	dP := variable(d)
	oneD := sub(con(1), dP)
	extP := variable(ext)
	for k := 0; k < ncell; k++ {
		var fromR, fromL Poly
		if k == ncell-1 {
			fromR = extP
		} else {
			fromR = wc[k+1]
		}
		if k == 0 {
			fromL = extP
		} else {
			fromL = wc[k-1]
		}
		out[k] = add(mul(dP, fromR), mul(oneD, fromL))
	}
	return out
}

func writtenPoly(hist bool, q, s, w Var) Poly {
	if !hist {
		return variable(w)
	}
	return add(add(add(con(1), mul(con(4), variable(q))), mul(con(2), variable(s))), variable(w))
}

// emitBlock writes the Diophantine certificate of a block closed set.
// Each window is simulated until the head leaves it. The blocks that
// fall off are edges of the adjacency graph, and every legal front
// block from that graph lands on another window in the set.
func emitBlock(b *builder, w Witness) {
	bs := w.Blocks
	if bs == nil || !bs.blockClosed(w.M, 4000) {
		b.eq("block set", con(1))
		return
	}
	for i := range bs.State {
		emitBlockCfg(b, w.M, *bs, i)
	}
}

func emitBlockCfg(b *builder, m Machine, bs blockSet, i int) {
	win := bs.Window[i]
	n := len(win)
	cellV := make([]Var, n)
	for k, sym := range win {
		cellV[k] = b.fresh(fmt.Sprintf("b%d_a%d", i, k), int(sym))
	}
	orig := append([]Var(nil), cellV...)
	cur := append([]byte(nil), win...)
	pos := blockHead(bs.Dir[i], bs.Block, n)
	st := bs.State[i]
	dir := bs.Dir[i]
	q := b.fresh(fmt.Sprintf("b%d_q", i), st)
	b.eq(fmt.Sprintf("b%d running", i), inStates(q, m.N-1))
	var lastD Var
	steps := 0
	for steps = 0; steps < 4000; steps++ {
		if pos < 0 || pos >= n {
			break
		}
		bit := cellBit(int(cur[pos]), bs.Hist)
		s := b.fresh(fmt.Sprintf("b%d_s%d", i, steps), bit)
		b.eq(fmt.Sprintf("b%d symbol %d", i, steps), mul(variable(s), sub(variable(s), con(1))))
		if bs.Hist {
			b.eq(fmt.Sprintf("b%d base %d", i, steps), sub(variable(s), con(bit)))
		} else {
			b.eq(fmt.Sprintf("b%d base %d", i, steps), sub(variable(s), variable(cellV[pos])))
		}
		tr := m.T[st][bit]
		if !tr.Defined || tr.Next < 0 || tr.Next >= m.N {
			b.eq(fmt.Sprintf("b%d halt %d", i, steps), con(1))
			return
		}
		wv := b.fresh(fmt.Sprintf("b%d_w%d", i, steps), tr.Write)
		dv := b.fresh(fmt.Sprintf("b%d_d%d", i, steps), tr.Dir)
		nv := b.fresh(fmt.Sprintf("b%d_n%d", i, steps), tr.Next)
		b.eq(fmt.Sprintf("b%d write bit %d", i, steps), mul(variable(wv), sub(variable(wv), con(1))))
		b.eq(fmt.Sprintf("b%d direction bit %d", i, steps), mul(variable(dv), sub(variable(dv), con(1))))
		b.eq(fmt.Sprintf("b%d next runs %d", i, steps), inStates(nv, m.N-1))
		scale, wPoly, dPoly, nPoly := transitionPolys(m, q, s)
		b.eq(fmt.Sprintf("b%d write %d", i, steps), sub(mul(con(scale), variable(wv)), wPoly))
		b.eq(fmt.Sprintf("b%d direction %d", i, steps), sub(mul(con(scale), variable(dv)), dPoly))
		b.eq(fmt.Sprintf("b%d next %d", i, steps), sub(mul(con(scale), variable(nv)), nPoly))
		wrote := b.fresh(fmt.Sprintf("b%d_c%d_%d", i, steps, pos), writeSym(tr.Write, st, bit, bs.Hist))
		b.eq(fmt.Sprintf("b%d cell write %d", i, steps), sub(variable(wrote), writtenPoly(bs.Hist, q, s, wv)))
		cellV[pos] = wrote
		cur[pos] = byte(writeSym(tr.Write, st, bit, bs.Hist))
		if tr.Dir == 1 {
			pos++
		} else {
			pos--
		}
		q = nv
		lastD = dv
		st = tr.Next
		dir = tr.Dir
	}
	if pos >= 0 && pos < n {
		// The head never left the window. An internal loop is not a
		// block-exit certificate.
		b.eq(fmt.Sprintf("b%d left the window", i), con(1))
		return
	}
	front := dir
	behind := 1 - front
	exitSrc := blockVars(cellV, bs.Block, behind, 1)
	exitDst := blockVars(cellV, bs.Block, behind, 0)
	srcBytes := blockSlice(string(cur), bs.Block, behind, 1)
	dstBytes := blockSlice(string(cur), bs.Block, behind, 0)
	edges := bs.Left
	if behind == 1 {
		edges = bs.Right
	}
	if !emitEdge(b, fmt.Sprintf("b%d behind", i), exitSrc, exitDst, edges, srcBytes, dstBytes) {
		return
	}
	oldBehind := blockSlice(string(win), bs.Block, behind, 0)
	oldVars := blockVars(orig, bs.Block, behind, 0)
	for ei, e := range edges {
		if string(e[0]) != oldBehind {
			continue
		}
		if !hasEdge(edges, dstBytes, string(e[1])) {
			b.eq(fmt.Sprintf("b%d copy %d", i, ei), con(1))
			return
		}
		// oldBehind → e[1] forces newBehind → e[1]. newBehind is the
		// block that just fell off the exit window.
		for t := 0; t < bs.Block; t++ {
			b.eq(fmt.Sprintf("b%d copy %d src %d", i, ei, t), sub(variable(oldVars[t]), con(int(e[0][t]))))
			b.eq(fmt.Sprintf("b%d copy %d new %d", i, ei, t), sub(variable(exitDst[t]), con(int(dstBytes[t]))))
		}
	}
	oldFront := blockSlice(string(win), bs.Block, front, 0)
	frontEdges := bs.Right
	if front == 0 {
		frontEdges = bs.Left
	}
	for ei, e := range frontEdges {
		if string(e[0]) != oldFront {
			continue
		}
		nextWin := shiftFront(string(cur), front, string(e[1]))
		j := findBlock(bs, st, dir, nextWin)
		if j < 0 {
			b.eq(fmt.Sprintf("b%d front %d", i, ei), con(1))
			return
		}
		b.eq(fmt.Sprintf("b%d front %d state", i, ei), sub(variable(q), con(bs.State[j])))
		b.eq(fmt.Sprintf("b%d front %d dir", i, ei), sub(variable(lastD), con(bs.Dir[j])))
		if front == 1 {
			for k := 0; k < n-bs.Block; k++ {
				b.eq(fmt.Sprintf("b%d front %d keep %d", i, ei, k), sub(variable(cellV[k+bs.Block]), con(int(bs.Window[j][k]))))
			}
			for t := 0; t < bs.Block; t++ {
				b.eq(fmt.Sprintf("b%d front %d new %d", i, ei, t), sub(con(int(e[1][t])), con(int(bs.Window[j][n-bs.Block+t]))))
			}
		} else {
			for t := 0; t < bs.Block; t++ {
				b.eq(fmt.Sprintf("b%d front %d new %d", i, ei, t), sub(con(int(e[1][t])), con(int(bs.Window[j][t]))))
			}
			for k := 0; k < n-bs.Block; k++ {
				b.eq(fmt.Sprintf("b%d front %d keep %d", i, ei, k), sub(variable(cellV[k]), con(int(bs.Window[j][bs.Block+k]))))
			}
		}
	}
}

func blockVars(cellV []Var, block, dir, index int) []Var {
	start := index * block
	if dir == 1 {
		start = len(cellV) - (index+1)*block
	}
	return cellV[start : start+block]
}

func emitEdge(b *builder, what string, src, dst []Var, edges [][2][]byte, srcBytes, dstBytes string) bool {
	for ei, e := range edges {
		if string(e[0]) != srcBytes || string(e[1]) != dstBytes {
			continue
		}
		for t := 0; t < len(src); t++ {
			b.eq(fmt.Sprintf("%s src %d", what, t), sub(variable(src[t]), con(int(e[0][t]))))
			b.eq(fmt.Sprintf("%s dst %d.%d", what, ei, t), sub(variable(dst[t]), con(int(e[1][t]))))
		}
		return true
	}
	b.eq(what, con(1))
	return false
}

func hasEdge(edges [][2][]byte, src, dst string) bool {
	for _, e := range edges {
		if string(e[0]) == src && string(e[1]) == dst {
			return true
		}
	}
	return false
}

func findBlock(bs blockSet, st, dir int, win string) int {
	for i := range bs.State {
		if bs.State[i] == st && bs.Dir[i] == dir && string(bs.Window[i]) == win {
			return i
		}
	}
	return -1
}
