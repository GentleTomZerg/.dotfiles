#!/bin/bash
# lib/borrow.sh — thin shell seam over the Go borrow engine in engine/.
#
# The engine exposes one action pair (SPEC.md §3.3):
#
#   mi_borrow validate SPEC KNOWN_NAMES
#   mi_borrow plan BASE SUB SPEC PROVIDER KNOWN_NAMES OUT
#
# All parsing, validation, rule resolution, warnings and overlay rendering live
# in the `mio borrow` subcommand. This file only locates the built binary and
# preserves the shell function seam `build.sh` and the bats suite call.
#
# The binary is repo-local and gitignored; build it once per machine with:
#   (cd "$MIHOMO_PROJECT/engine" && go build -o ../bin/mio .)

function mi_borrow() {
    local project="${MIHOMO_PROJECT:-$HOME/stow/mihomo}" bin
    bin="$project/bin/mio"
    if [[ ! -x "$bin" ]]; then
        printf 'borrow: engine binary not found at %s\n' "$bin" >&2
        printf 'borrow: build it with: (cd %s/engine && go build -o ../bin/mio .)\n' "$project" >&2
        return 1
    fi
    "$bin" borrow "$@"
}
