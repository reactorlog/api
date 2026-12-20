---
name: verify-cli-startup
description: Verify reactorlog cli-startup state transitions when modifying main, exitCode, run. Run the bounded model and review its correspondence to the Go implementation.
---

# verify cli-startup

The property is that command failure yields a nonzero exit status. A violation means automation can report a failed command as successful.

## run

From the api repository root, run:

```sh
python3 .cursor/skills/verify-cli-startup/scripts/check_go_mutation.py
```

Verified with CPython 3.9.6 and Go 1.27.1. Models use the Python standard library. Go checks use the dependencies pinned in go.mod and go.sum. The command runs the model, then baseline, mutated, and restored Go checks in a temporary copy. Go dependencies must be available locally or downloadable.
A nonzero exit indicates a violated property, a surviving mutation, or source that needs correspondence review. Read the printed trace in order.

## coverage and model

Read `references/coverage.json` and `scripts/verify.py` before interpreting a result. Covered functions are main, exitCode, loadDotEnv, and run. Covered source paths and exact SHA-256 fingerprints are in the coverage record.

Bounds are a missing env file, a blocking dotenv load error, and a successful load, each crossed with command success and command failure. A missing file continues to the command. A blocking load error exits 1 before the command. `.env` and `.env.local` share that guard, so the checker keeps one blocking outcome and one continue outcome. The checker exhaustively enumerates that finite abstraction. External operations are represented by outcomes. Model transitions are explained at the corresponding statements in the script. Database atomicity and transaction-scoped advisory locking are assumptions supplied by PostgreSQL. A commit error may represent either durable outcome.

The fingerprints in `references/coverage.json` identify the reviewed `cmd/reactorlog/main.go`. The finite abstraction passed and `check_go_mutation.py` caught a command-failure exit mutation, then passed again after restoration on 2026-11-28. The mutation and test selection are recorded in coverage.json. SQL mock checks establish the expected calls and ordering, while PostgreSQL semantics remain assumptions. Use `scripts/verify.py --mutation-test` for the faster model-only mutation check. The source-to-model correspondence remains manually reviewed.

Reviewed again at `82fd088` on 2026-11-29. `loadDotEnv` loads `.env`, then `.env.local`. A missing file still continues. Any other load error still returns before `run`, and `exitCode` still returns 1. Added commands still return their errors through `run`. The exit model is unchanged and the fingerprint now matches that file.

Reviewed again on 2026-12-20. `run` still returns `runCommand` errors unchanged. `runCommand` still dispatches `server` and `migrate` directly and sends the remaining commands through `runNamedCommand`, which returns the same ingest, storage-check, and unknown-command errors. `exitCode` still returns 1 when `run` fails. The exit model is unchanged and the fingerprint now matches that file.

## maintain

When source fingerprints differ, inspect the actual diff, remap every affected transition, guard, and atomic boundary, then update the model and fingerprint. Never refresh fingerprints merely to obtain a pass. Advance the sync commit only after confirming correspondence at the new commit. Preserve failures in intended properties and report their shortest available trace. Distinguish implementation counterexamples from incorrect abstraction assumptions. Use `/maintain-formal-verification-skill` after changes that skipped this review.

The checker does not verify arbitrary Go execution, SQL semantics, liveness, crashes, networking, or unbounded input sizes. The source fingerprint gate detects drift but does not prove correspondence. Review these assumptions before relying on a pass.
