# M8 offline BUG-04 check

On macOS with Go, Node.js 20+, Git, and system Expect, build the production CLI and exercise both outcomes:

```sh
build_dir=$(mktemp -d)
go build -o "$build_dir/thras" ./cmd/thras
node evals/m8/run-offline.mjs "$build_dir/thras" yes
node evals/m8/run-offline.mjs "$build_dir/thras" no
```

The runner calibrates the pinned fixture against the independent verifier, then starts a fresh checkout and an isolated CLI configuration pointed at a scripted loopback provider. The Expect driver answers a single ordinary approval prompt. Approved edits must pass the verifier. Denied edits must preserve the baseline and a clean Git status.

Each run prints its owner-only evidence directory. It contains the attempt record, a redacted summary, the CLI events and terminal transcript when available, and the disposable fixture. An interrupted or failed CLI check cannot produce a passing outcome. Delete the evidence directory when you are done retaining it.

This check runs under one macOS account. Grader isolation and live batch authorization are separate M8 acceptance requirements.

Run `node --test evals/m8/schedule.test.mjs` to check the offline signoff schedule arithmetic, matched arms, and case selection validation using synthetic IDs. The schedule tests require no private holdout data.
