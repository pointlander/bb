# bb

`bb` decides BB(2) by turning every 2-state 2-symbol Turing machine into a Diophantine system and checking a concrete natural-number witness.

The module is `github.com/pointlander/bb`. It builds with the Go version in `go.mod`.

```
go test ./...
go run .
```

## BB(2)

`Prove` visits all 12^4 = 20736 machines, one at a time. `Solve` looks for a certificate inside a step bound:

- **halt** — the run reaches the halt state. Its step count and ones count enter the census.
- **cycler** — a full configuration repeats, so the run is periodic and never halts.
- **translated cycler** — a record configuration repeats after a shift to the right or the left.
- **no halt transition** — every transition is defined and none of them enters the halt state.

Each equation is evaluated as it is built and then discarded. The trace for a certificate is kept only while that machine is checked.

With step bound 64 the census is BB(2) = 6 and Σ(2) = 4. One step champion is `1RB1LB_1LA1RZ`: it halts in 6 steps and leaves 4 ones. `main` prints the census and that machine's system. Every equation evaluates to 0 at the printed solution.

A machine with no certificate inside the step bound is undecided. That is a property of the bound. It is not a proof that the machine runs forever.

## Register machines

`Program` is a 2-register Minsky machine. Instruction 0 runs first, from the registers you pass. `PellExponent(b, n, c)` is the Matiyasevich bridge: `b^n = c` becomes Pell equations, and the witness is checked by substitution. Those witnesses are far too large for the spin glass below.

`SolveIsing(times, width)` searches one finite box with an Ising glass:

- a zero of the halting polynomial is **halt**
- otherwise a zero of the loop polynomial is **loop**
- neither zero is **unknown**

A loop is a legal run from blank registers in which a non-halting configuration occurs twice. The step relation then repeats that interval forever. Unknown means this box has neither certificate. An increment that never repeats is unknown in every finite box. Exact search stops at 20 logical spins. Past that bound the search returns an error rather than a verdict.

`Glass.DiQA(steps, tau)` is a second solver for the same Ising Hamiltonian. It runs discretized quantum annealing with the linear schedule A(s)=1-s, B(s)=s and second-order Trotter angles. It returns the penalty of the most likely basis state, which is an upper bound on the ground penalty. The statevector stops at 16 spins.

`testdata/hunter_biden.m` is one Minsky program: an audit that records five public milestones of the Hunter Biden laptop news story and never reaches its halt instruction. `bruteOracle` classifies that program as a loop. The verdict is about the program.

`testdata/hunter_biden_consistency.m` checks one constraint on that story: an email is not both cryptographically authenticated and a forgery. The recorded assignment sets authentication and leaves forgery unset, because the 19 October 2020 letter says its signers have no evidence. The program halts on that assignment. The branch where both bits are set loops.

`testdata/hunter_biden_consistency.lambda` is a simply-typed lambda proof of that constraint. A term is a proof of its type. The March 2022 authentication report is an assumption of type Auth. The 19 October 2020 letter is two assumptions, earmarks and no evidence, and this encoding does not turn those into the forged bit. The proof inhabits `Auth * ((Auth * Forged) -> False)`. A term of type `Auth * Forged` is rejected. The check is about this proof.

## License

BSD 3-clause. See [LICENSE](LICENSE).
