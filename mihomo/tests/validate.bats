#!/usr/bin/env bats
# Seam under test: `mi_borrow validate SPEC KNOWN_NAMES` and the diagnostics of
# `mi_borrow plan`. A path in neither document is a warning (provider data
# drifts; the build proceeds); a spec mistake is a hard failure.

setup() {
    load 'test_helper'
    source "$MIHOMO_PROJECT/lib/borrow.sh"
    KNOWN=$'a\nb\nc'
    OUT="$BATS_TEST_TMPDIR/overlay.yaml"
}

borrow_plan() {
    # borrow_plan BASE SUB SPEC PROVIDER
    mi_borrow plan "$1" "$2" "$3" "$4" "$KNOWN" "$OUT"
}

@test "a valid spec passes silently through validate" {
    run mi_borrow validate "$FIXTURES/borrow-union.yaml" "$KNOWN"
    [ "$status" -eq 0 ]
    [ -z "$output" ]
}

@test "a spec with a complete provider block passes silently" {
    run mi_borrow validate "$FIXTURES/borrow-per-provider.yaml" "$KNOWN"
    [ "$status" -eq 0 ]
    [ -z "$output" ]
}

@test "an unknown mode stops the build and names the mode, path and block" {
    printf 'borrow:\n  default:\n    dns.nameserver: unoin\n' >"$BATS_TEST_TMPDIR/borrow.yaml"

    run mi_borrow validate "$BATS_TEST_TMPDIR/borrow.yaml" "$KNOWN"
    [ "$status" -ne 0 ]
    [[ "$output" == *"unknown mode unoin for path dns.nameserver (borrow default)"* ]]
}

@test "a mode that is missing entirely is rejected, not treated as replace" {
    printf 'borrow:\n  default:\n    dns.nameserver:\n' >"$BATS_TEST_TMPDIR/borrow.yaml"

    run mi_borrow validate "$BATS_TEST_TMPDIR/borrow.yaml" "$KNOWN"
    [ "$status" -ne 0 ]
    [[ "$output" == *"unknown mode"* ]]
}

@test "an entry with no path is rejected" {
    printf 'borrow:\n  default:\n    "": union\n' >"$BATS_TEST_TMPDIR/borrow.yaml"

    run mi_borrow validate "$BATS_TEST_TMPDIR/borrow.yaml" "$KNOWN"
    [ "$status" -ne 0 ]
    [[ "$output" == *"an entry has no path (borrow default)"* ]]
}

@test "a non-map block is rejected and names the block" {
    printf 'borrow:\n  default:\n    - hosts\n' >"$BATS_TEST_TMPDIR/borrow.yaml"

    run mi_borrow validate "$BATS_TEST_TMPDIR/borrow.yaml" "$KNOWN"
    [ "$status" -ne 0 ]
    [[ "$output" == *"borrow block for default is not a map of path: mode"* ]]
}

@test "a malformed entry in an inactive provider block still stops the build" {
    printf 'borrow:\n  default:\n    dns.nameserver: union\n  b:\n    hosts: unoin\n' \
        >"$BATS_TEST_TMPDIR/borrow.yaml"

    run mi_borrow validate "$BATS_TEST_TMPDIR/borrow.yaml" "$KNOWN"
    [ "$status" -ne 0 ]
    [[ "$output" == *"unknown mode unoin for path hosts (borrow b)"* ]]
}

@test "a path listed twice in the same block stops the build" {
    printf 'borrow:\n  default:\n    hosts: union\n    hosts: replace\n' \
        >"$BATS_TEST_TMPDIR/borrow.yaml"

    run mi_borrow validate "$BATS_TEST_TMPDIR/borrow.yaml" "$KNOWN"
    [ "$status" -ne 0 ]
    [[ "$output" == *"duplicate path hosts (borrow default)"* ]]
}

@test "an empty provider block is legal and silent" {
    printf 'borrow:\n  default:\n    hosts: union\n  a: {}\n' >"$BATS_TEST_TMPDIR/borrow.yaml"

    run mi_borrow validate "$BATS_TEST_TMPDIR/borrow.yaml" "$KNOWN"
    [ "$status" -eq 0 ]
    [ -z "$output" ]
}

@test "a block naming no known provider stops the build and lists known providers" {
    printf 'borrow:\n  default:\n    hosts: union\n  typo-name:\n    hosts: union\n' \
        >"$BATS_TEST_TMPDIR/borrow.yaml"

    run mi_borrow validate "$BATS_TEST_TMPDIR/borrow.yaml" "$KNOWN"
    [ "$status" -ne 0 ]
    [[ "$output" == *"block typo-name names no known provider"* ]]
    [[ "$output" == *"known: a, b, c"* ]]
}

@test "a known provider with no block and no default stops the build" {
    printf 'borrow:\n  a:\n    hosts: union\n' >"$BATS_TEST_TMPDIR/borrow.yaml"

    run mi_borrow validate "$BATS_TEST_TMPDIR/borrow.yaml" "$KNOWN"
    [ "$status" -ne 0 ]
    [[ "$output" == *"no borrow block for provider b and no default"* ]]
    [[ "$output" == *"no borrow block for provider c and no default"* ]]
}

@test "a provider with no block resolves through default" {
    printf 'borrow:\n  default:\n    hosts: union\n' >"$BATS_TEST_TMPDIR/borrow.yaml"

    run mi_borrow validate "$BATS_TEST_TMPDIR/borrow.yaml" "$KNOWN"
    [ "$status" -eq 0 ]
    [ -z "$output" ]
}

@test "plan rejects a provider not in the known set" {
    run borrow_plan "$FIXTURES/base.yaml" "$FIXTURES/provider-a.yaml" \
        "$FIXTURES/borrow-union.yaml" nope
    [ "$status" -ne 0 ]
    [[ "$output" == *"provider nope is not a known provider"* ]]
}

@test "a path in neither document is a warning, not a failure: the build proceeds" {
    printf 'borrow:\n  default:\n    dns.nameserverr: union\n' >"$BATS_TEST_TMPDIR/borrow.yaml"

    run borrow_plan "$FIXTURES/base.yaml" "$FIXTURES/provider-a.yaml" \
        "$BATS_TEST_TMPDIR/borrow.yaml" a
    [ "$status" -eq 0 ]
    [[ "$output" == *"unknown path dns.nameserverr (in neither base.yaml nor the provider cache)"* ]]
}

@test "a path absent from the subscription but present in base is fine: base's value stands" {
    printf 'borrow:\n  default:\n    dns.fake-ip-filter: union\n' >"$BATS_TEST_TMPDIR/borrow.yaml"

    run borrow_plan "$FIXTURES/base.yaml" "$FIXTURES/provider-b.yaml" \
        "$BATS_TEST_TMPDIR/borrow.yaml" a
    [ "$status" -eq 0 ]
    [[ "$output" != *"unknown path"* ]]
}
