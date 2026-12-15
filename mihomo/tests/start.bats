#!/usr/bin/env bats
# Seam under test: mi_start's build step (lib/proxy.sh §7). Privilege, the
# launch, the status battery and the macOS DNS write are stubs; the build that
# writes $MIHOMO_RUNTIME is the only thing real. `--no-build` exists so that
# `mio switch NAME` — which has already built the config — starts it instead of
# building the same thing a second time.

setup() {
    load 'test_helper'
    export MIHOMO_HOME="$BATS_TEST_TMPDIR/home"
    export MIHOMO_STATE="$BATS_TEST_TMPDIR/state"
    export MIHOMO_BASE="$FIXTURES/base.yaml"
    export MIHOMO_BORROW="$FIXTURES/borrow-union.yaml"
    export MIHOMO_PROVIDERS="$BATS_TEST_TMPDIR/providers.yaml"
    export MIHOMO_BIN="$FIXTURES/stub-mihomo.sh"
    export STUB_LOG="$BATS_TEST_TMPDIR/mihomo-calls.log"
    mkdir -p "$MIHOMO_HOME/proxy_providers" "$MIHOMO_STATE"
    cp "$FIXTURES/providers.yaml" "$MIHOMO_PROVIDERS"
    cp "$FIXTURES/provider-a.yaml" "$MIHOMO_HOME/proxy_providers/a.yaml"

    source "$MIHOMO_PROJECT/lib/common.sh"
    source "$MIHOMO_PROJECT/lib/borrow.sh"
    source "$MIHOMO_PROJECT/lib/build.sh"
    source "$MIHOMO_PROJECT/lib/proxy.sh"

    mi_running() { return 1; }
    mi_is_macos() { return 1; }
    mi_require_sudo() { return 0; }
    mi_status() { printf 'STUB status\n'; }
    sudo() { printf '%s\n' "$*" >>"$BATS_TEST_TMPDIR/sudo.log"; }
}

@test "plain start builds the config it is about to launch" {
    run mi_start
    [ "$status" -eq 0 ]
    [ "$(grep -c '^-t' "$STUB_LOG")" -eq 1 ]
    [ -f "$MIHOMO_STATE/runtime.yaml" ]
}

@test "start --no-build launches the config already on disk and does not rebuild it" {
    printf '{}\n' >"$MIHOMO_STATE/runtime.yaml"

    run mi_start --no-build
    [ "$status" -eq 0 ]
    # No build means no `mihomo -t`, and the runtime keeps whatever switch wrote.
    [ ! -f "$STUB_LOG" ]
    [ "$(yq -o=json -I=0 'keys' "$MIHOMO_STATE/runtime.yaml")" = '[]' ]

    # The launch is backgrounded, so give the sudo stub a moment to log the argv.
    for _ in $(seq 1 40); do
        [ -s "$BATS_TEST_TMPDIR/sudo.log" ] && break
        sleep 0.05
    done
    grep -q -- "-f $MIHOMO_STATE/runtime.yaml" "$BATS_TEST_TMPDIR/sudo.log"
}
