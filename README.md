# bb

`bb` decides BB(2) and BB(3) by turning every 2-symbol Turing machine into a Diophantine system and checking a concrete natural-number witness.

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

## BB(3)

`Prove(3, 64)` visits all 16^6 = 16777216 machines. Halt, cycler, translated cycler, and no-halt-transition certificates are the same ones used for BB(2). With step bound 64 the census is BB(3) = 21 and Σ(3) = 6.

One step champion is `1RB1RZ_1LB0RC_1LC1LA`. It halts in 21 steps and leaves 5 ones. Five standard ones champions leave 6 ones:

- `1RB1RZ_0RC1RB_1LC1LA`
- `1RB1RC_1LC1RZ_1RA0LB`
- `1RB1LC_1LA1RB_1LB1RZ`
- `1RB1RA_1LC1RZ_1RA1LB`
- `1RB1LC_1RC1RZ_1LA0LB`

A machine still running at step 64 is decided by a closed position set or by a bouncer schema. A closed position set is an n-gram window or a block window. It contains the blank tape and is closed under the transition, so the head never reaches a halt or an undefined instruction. A bouncer reaches one block of ones with the head on the adjacent blank, and every later phase returns to that shape with a longer block. The census has 4016 closed position sets and 48 bouncers.

The finite step bound, the closed position sets, and the bouncer schema decide every 3-state 2-symbol machine in this census. This is not a general halting algorithm. A machine with no certificate inside the step bound is undecided. That is a property of the bound. It is not a proof that the machine runs forever.

## Register machines

`Program` is a 2-register Minsky machine. Instruction 0 runs first, from the registers you pass. `PellExponent(b, n, c)` is the Matiyasevich bridge: `b^n = c` becomes Pell equations, and the witness is checked by substitution. Those witnesses are far too large for the spin glass below.

`SolveIsing(times, width)` searches one finite box with an Ising glass:

- a zero of the halting polynomial is **halt**
- otherwise a zero of the loop polynomial is **loop**
- neither zero is **unknown**

A loop is a legal run from blank registers in which a non-halting configuration occurs twice. The step relation then repeats that interval forever. Unknown means this box has neither certificate. An increment that never repeats is unknown in every finite box. Exact search stops at 20 logical spins. Past that bound the search returns an error rather than a verdict.

`MintTrapdoor(secret)` publishes a straight-line program that increments register A once per unit of the secret and then halts. The trapdoor is that halting trace. The public value also carries the halt polynomial, without the solution vector. `Encrypt(message)` replaces the halt with one increment of register B per unit of the message, then a new halt. The sender does not run the machine. The final B of a halting run is the message.

`Decrypt` replays the stored trace and steps only the added suffix, then substitutes those frames into the halt polynomial. A zero is halt, and the message is the final B when the final A is still the secret. `Search(times, width)` asks `SolveIsing` and does not step the program. A box that ends before the halt returns unknown and no message. A witness above 20 logical spins still satisfies the polynomial by substitution, and the search returns an error.

The program text lists every increment. Counting them, or stepping the program, recovers the secret and the message whenever the run is short. The trapdoor is the substitution witness for that bounded search. A matching or wider box finds the same witness. Unknown is not a decryption.

`GenerateNonhalt(budget)` publishes the bouncer `1RB0LB_1LC1RB_0LZ1LA`, an X25519 point, and a step budget. The private key is the bouncer schema. Decryption replays the tape only until the first certified block, checks the schema, and opens an AES-256-GCM seal under the scalar derived from that schema. The replay has to finish inside the budget. Stepping the machine for every step of the budget does not halt and does not produce the schema.

`solveBounce` recomputes the schema from the public machine, and therefore recomputes the scalar. The budget hides the certificate from an adversary who may only step the machine. It does not hide the certificate from the bouncer decider.

`Glass.DiQA(steps, tau)` is a second solver for the same Ising Hamiltonian. It runs discretized quantum annealing with the linear schedule A(s)=1-s, B(s)=s and second-order Trotter angles. It returns the penalty of the most likely basis state, which is an upper bound on the ground penalty. The statevector stops at 16 spins.

`testdata/hunter_biden.m` is one Minsky program: an audit that records five public milestones of the Hunter Biden laptop news story and never reaches its halt instruction. `bruteOracle` classifies that program as a loop. The verdict is about the program.

`testdata/hunter_biden_consistency.m` checks one constraint on that story: an email is not both cryptographically authenticated and a forgery. The recorded assignment sets authentication and leaves forgery unset, because the 19 October 2020 letter says its signers have no evidence. The program halts on that assignment. The branch where both bits are set loops.

`testdata/hunter_biden_consistency.lambda` is a simply-typed lambda proof of that constraint. A term is a proof of its type. The March 2022 authentication report is an assumption of type Auth. The 19 October 2020 letter is two assumptions, earmarks and no evidence, and this encoding does not turn those into the forged bit. The proof inhabits `Auth * ((Auth * Forged) -> False)`. A term of type `Auth * Forged` is rejected. The check is about this proof.

## License

BSD 3-clause. See [LICENSE](LICENSE).
