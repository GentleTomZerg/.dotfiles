# Borrow engine is a Go binary behind the existing shell seam

The borrow engine grew out of yq programs embedded in shell; those programs are
unreadable and unextensible, while `config/borrow.yaml` is the readable policy
surface we want to keep and sharpen. We decided to rebuild **only the borrow
engine** — not the rest of `mio` — as a Go binary (repo-local, gitignored
`mihomo/bin/mio`, built per machine) exposing `borrow validate` and
`borrow plan`. `lib/borrow.sh` stays a thin shell wrapper; `mio.sh`,
`build.sh` and `proxy.sh` remain shell because `mio env on|off` must mutate the
current shell and the privileged lifecycle already works and is hand-verified.
The binary is laid out as `mio <subcommand>` so `build`/`switch`/`status` can
migrate later without a second rewrite.

The borrow spec is redesigned as a flat map: each provider block maps a dotted
path to a mode, with an optional long-form entry (`mode` plus `to` for
relocating the value) and standard YAML `<<` merge for reuse. A named-pattern
library and a general expression language were rejected as extra indirection;
`filter`/`only` style transforms wait until a real cache rule needs them.

Considered options: staying with shell + yq (the status quo pain); Python via
`uv`; Deno/TypeScript (an earlier branch was closed for unrelated layout
drift); Rust (toolchain was broken on the development machine). Go gives a
single static binary, straightforward cross-compilation for the Linux configs in
this repo, and built-in YAML anchor/merge support.
