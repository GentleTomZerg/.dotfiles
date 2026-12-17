# Mio is a Go CLI with one provider per runtime

Status: accepted. Supersedes ADR 0001.

## Context

`mio` began as a shell library that called a small Go borrow engine. ADR 0001
kept the shell command surface and moved only the borrow engine to Go. The
split left the lifecycle in shell, where commands are hard to reason about and
test offline. Failure modes lacked a lock, durable intent, verified rollback and
a DNS ownership record. The multi-provider borrow model also let a runtime
contain providers and references the user did not choose.

## Decision

Rewrite the whole `mio` command surface as one short-lived Go executable. The
independent Go module is `github.com/GentleTomZerg/.dotfiles/mio`, rooted at
`mio/`. The old shell implementation stays in `mihomo/` until the release
cutover.

- A runtime contains exactly one selected provider. Each native provider
  definition in the private `providers.yaml` owns its complete import policy
  under `x-mio.import`. The policy maps dotted paths to `merge` or `replace`.
- The CLI builds a runtime, controls one owned mihomo process and checks that
  traffic passes through it. It exits after each command and keeps no daemon.
- Activation is journaled. It uses an OS lock, immutable generations, a health
  gate, a DNS ownership record, rollback and explicit recovery.
- Inspection commands support stable JSON. Exit 0 means success, 1 operational
  failure and 2 a usage error.

The design specification lives in `mio/astra-design/`.

## Why

Maintainability, reliable failure handling and fewer shell dependencies drive
the rewrite. Go gives one static binary, cross-compilation and tests that
exercise the real lifecycle without loading repository shell code.

Considered options:

- Keep the shell and only the borrow engine in Go, as in ADR 0001. The lifecycle
  failure modes and the multi-provider runtime remain.
- Keep shell and yq. This is the status quo pain that prompted ADR 0001.
- Use Python via `uv`, Deno or TypeScript, or Rust. Each adds a runtime or a
  toolchain the repo does not need. Go builds one binary for macOS and Linux.

## Consequences

The new Go code lives under `mio/` and builds to `mio/bin/mio-go` during
development. No new code goes into `mihomo/`. Migration from the old shell and
borrow-policy files is manual and documented in
`mio/astra-design/migration.md`. Old verbs are deleted rather than aliased.
Phase 0 experiments recorded in `mio/astra-design/migration.md` gate the
upstream-dependent adapters and workflows.
