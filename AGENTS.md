# AI AGENT INSTRUCTIONS - primebrick-v3-core (Go)

## Documentation is the contract — code is the proof

- Docs (`AGENTS.md`, `docs/ai/`) are the source of truth for HOW work happens
  here. Source code is never documentation.
- Doc and code disagree? Report the discrepancy — propose the fix, never
  silently correct.

## Commit cadence — every change turn commits

A turn that modifies files ENDS with a commit, immediately pushed.

- Before every commit: the chain green (`scripts/chain.sh` in the dev container).
- A green compile alone is NEVER "verified" — run the chain and look at the output.

## Repository overview

`primebrick-v3-core-go` is the pure-logic core of the Go lane — the port of
`@primebrick/core`: the contractual value model (ordered objects,
arbitrary-precision bigint, exact decimal) and the ext-json wire codec.
Zero I/O, zero framework: everything here is pure computation over values.

**Governing plan** (workspace):
`primebrick-workspace/ai-plans/arch-polyglot-go-microservices.md` — read it
before any governed work. Conformance claims fill surface-per-surface from
real harness executions only — the first (`ext-json`) is measured through
the central fabric-spec harness.

**Hard invariants:**

- **The ratified dependency graph (D-GO2)** — the ONLY admitted require is
  `github.com/michaelsogos/primebrick-decimal-go/v3` (the exact decimal
  leaf — the codec serializes its wire form). Nothing else, direct or
  transitive — arch-lint enforces it physically against `go list -m all`.
- **The chain is the gate** — fmt → vet → staticcheck → build → test -race →
  gosec → govulncheck → go-licenses → cyclonedx-gomod → arch-lint, first
  failure stops. Compile MUST precede gosec: gosec scans non-compilable
  trees without failing on its own (measured).
- **snake_case wire/persistent properties** — the wire format is written by
  hand; `encoding/json` never enters the non-test tree (arch-lint, D-GO6).
- **Module path physics** — the path carries `/v3` because Go semantic
  import versioning requires the major in the path for vN≥2, and the first
  release is train-aligned 3.0.0. Go publication equally REQUIRES
  v-prefixed semver git tags (`v3.0.0`) — physical law of the ecosystem,
  differing from the npm-ecosystem no-prefix convention of the sibling TS
  repos; the governed tooling accommodation is ledgered in the lane plan.

**The ext-json contract (byte-level, the frozen corpus is the law):**

- DES — strict single-pass parse: full grammar validation, duplicate-key
  rejection on the RAW key bytes, trailing-comma rejection, contractual
  error positions. ALL integer-valued numbers materialize as `*big.Int` —
  including e-notation/decimal-point forms whose double value is a safe
  integer (`1e3` → 1000, `1.0` → 1); non-integral floats stay float64.
  ONE exception, by shape never by key: inside an RFC7807 problem-details
  object (type+title+detail strings present) an integer `status` stays
  float64 — the error model is HTTP-native.
- SER — bigint serializes as bare JSON digits at arbitrary precision;
  floats print ECMAScript-exact (shortest roundtrip digits, ECMA notation
  policy — measured digit-identical to Go strconv over 250k doubles, the
  notation layer is ours); object key order is insertion order, always.
- errors are `*SyntaxError` values whose text is `ext-json: <msg> @<pos>`
  — positions are contractual, the corpus measures them.

**Documentation language:** English.

## Commands

The canonical execution is the pinned dev container — the host toolchain
never counts:

| action | command |
|---|---|
| image build (once) | `MSYS_NO_PATHCONV=1 docker build -t primebrick-v3-core-go:dev --target dev -f Dockerfile .` |
| chain (all rings) | `bash scripts/chain-container.sh` |
| gitflow audit | `bun ../primebrick-v3-sdk/tools/gitflow.ts audit` |

`chain-container.sh` is self-locating: it mounts `D:/git/primebrick` at `/ws`
and works identically from the machine checkout and any lane clone. The
shared linux-native volumes `primebrick-go-modcache`/`primebrick-go-buildcache`
carry the caches — concurrency-safe in Go (measured), zero artifacts in the
checkout. No database oracle exists in this repo: the codec is pure wire
logic (unlike decimal-go, nothing here needs a live PostgreSQL).

## GitFlow

This repository follows GitFlow — canonical text in
`primebrick-v3-sdk/docs/gitflow.md`. Bases are merge-only; work lands on
`feature/*` branches; closing only via `gitflow finish`.

## Module versioning — FIXED versions only (MANDATORY)

The require pins are exact (`vX.Y.Z`, never ranges); `go.sum` is committed:
transitive pins are contract.
