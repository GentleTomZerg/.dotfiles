#!/usr/bin/env bats
# Seam under test: the `mio` dispatcher. Process control is stubbed — mi_status,
# mi_start, mi_stop, mi_restart and mi_running are substituted so this file never
# touches the machine's real mihomo or asks for sudo.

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
    cp "$FIXTURES/provider-b.yaml" "$MIHOMO_HOME/proxy_providers/b.yaml"

    source "$MIHOMO_PROJECT/mio.sh"

    # Process state and privileged verbs are stubs from here on.
    mi_running() { return 1; }
    mi_status() { printf 'STUB status\n'; }
    mi_start() { printf 'STUB start\n'; }
    mi_stop() { printf 'STUB stop\n'; }
    mi_restart() { printf 'STUB restart\n' >>"$BATS_TEST_TMPDIR/restarts.log"; }
}

@test "bare mio prints the verb list" {
    run mio
    [ "$status" -eq 0 ]
    [[ "$output" == *"mio start"* ]]
    [[ "$output" == *"mio switch"* ]]
    [[ "$output" == *"mio env on|off"* ]]
}

@test "mio help is the same text" {
    run mio help
    [ "$status" -eq 0 ]
    [[ "$output" == *"mio build [PROVIDER]"* ]]
}

@test "an unknown verb fails with status 2 and names the verb" {
    run mio frobnicate
    [ "$status" -eq 2 ]
    [[ "$output" == *"unknown verb 'frobnicate'"* ]]
}

@test "mio build reaches the build pipeline" {
    run mio build
    [ "$status" -eq 0 ]
    [ -f "$MIHOMO_STATE/runtime.yaml" ]
    [[ "$(cat "$STUB_LOG")" == "-t -d $MIHOMO_HOME -f "* ]]
}

@test "mio start and mio stop dispatch to their verbs" {
    run mio start
    [ "$output" = "STUB start" ]

    run mio stop
    [ "$output" = "STUB stop" ]

    run mio status
    [ "$output" = "STUB status" ]
}

@test "mio env prints shell-ready exports" {
    run mio env
    [ "$status" -eq 0 ]
    [ "$(printf '%s\n' "$output" | grep -c '^export ')" -eq 8 ]
    [[ "$output" == *"export https_proxy=$MIHOMO_PROXY_URL"* ]]
}

@test "mio env on exports into the calling shell, mio env off removes it" {
    mi_env on
    [ "$https_proxy" = "$MIHOMO_PROXY_URL" ]
    [ "$HTTPS_PROXY" = "$MIHOMO_PROXY_URL" ]

    mi_env off
    [ -z "${https_proxy:-}" ]
    [ -z "${HTTPS_PROXY:-}" ]
}

@test "setproxy and unsetproxy still work, as aliases of the same thing" {
    setproxy
    [ "$http_proxy" = "$MIHOMO_PROXY_URL" ]

    unsetproxy
    [ -z "${http_proxy:-}" ]
}

@test "mio switch NAME with mihomo down rewrites the active provider and does not restart" {
    run mio switch b
    [ "$status" -eq 0 ]
    [ "$(yq -o=json -I=0 '.active' "$MIHOMO_PROVIDERS")" = '["b"]' ]
    [ ! -f "$BATS_TEST_TMPDIR/restarts.log" ]
}

@test "mio switch NAME with mihomo up restarts onto the new config" {
    mi_running() { return 0; }

    run mio switch b
    [ "$status" -eq 0 ]
    [[ "$output" == *"restarting with provider b"* ]]
    [ -f "$BATS_TEST_TMPDIR/restarts.log" ]
}

@test "bare mio switch lists providers and never restarts" {
    mi_running() { return 0; }

    run mio switch
    [ "$status" -eq 0 ]
    [[ "$output" == *"* a"* ]]
    [ ! -f "$BATS_TEST_TMPDIR/restarts.log" ]
}

@test "the switch restart is told not to rebuild the config switch just wrote" {
    mi_running() { return 0; }
    mi_restart() { printf '%s\n' "$*" >>"$BATS_TEST_TMPDIR/restarts.log"; }

    run mio switch b
    [ "$status" -eq 0 ]
    [ "$(cat "$BATS_TEST_TMPDIR/restarts.log")" = "--no-build" ]
}

@test "a failed switch does not restart onto a stale config" {
    mi_running() { return 0; }

    run mio switch nope
    [ "$status" -ne 0 ]
    [ ! -f "$BATS_TEST_TMPDIR/restarts.log" ]
}
