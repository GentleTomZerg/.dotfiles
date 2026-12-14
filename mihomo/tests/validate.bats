#!/usr/bin/env bats
# Seam under test: `mi_take_validate BASE SUB TAKE` — exit status plus one line
# per problem on stderr. A path in neither document is a warning (provider data
# drifts; the build proceeds); a bad mode still stops `mio build`.

setup() {
    load 'test_helper'
    source "$MIHOMO_PROJECT/lib/take.sh"
}

@test "a valid spec passes silently" {
    run mi_take_validate "$FIXTURES/base.yaml" "$FIXTURES/provider-a.yaml" "$FIXTURES/take-union.yaml"
    [ "$status" -eq 0 ]
    [ -z "$output" ]
}

@test "a path absent from the subscription but present in base is fine: the merge still yields base's value" {
    printf 'take:\n  - path: dns.fake-ip-filter\n    mode: union\n' >"$BATS_TEST_TMPDIR/take.yaml"

    run mi_take_validate "$FIXTURES/base.yaml" "$FIXTURES/provider-b.yaml" "$BATS_TEST_TMPDIR/take.yaml"
    [ "$status" -eq 0 ]
}

@test "an unknown mode stops the build and names the mode and the path" {
    printf 'take:\n  - path: dns.nameserver\n    mode: unoin\n' >"$BATS_TEST_TMPDIR/take.yaml"

    run mi_take_validate "$FIXTURES/base.yaml" "$FIXTURES/provider-a.yaml" "$BATS_TEST_TMPDIR/take.yaml"
    [ "$status" -ne 0 ]
    [[ "$output" == *"unknown mode unoin for path dns.nameserver"* ]]
}

@test "a path in neither document is a warning, not a failure: the build proceeds" {
    printf 'take:\n  - path: dns.nameserverr\n    mode: union\n' >"$BATS_TEST_TMPDIR/take.yaml"

    run mi_take_validate "$FIXTURES/base.yaml" "$FIXTURES/provider-a.yaml" "$BATS_TEST_TMPDIR/take.yaml"
    [ "$status" -eq 0 ]
    [[ "$output" == *"unknown path dns.nameserverr"* ]]
}

@test "a mode that is missing entirely is rejected, not treated as replace" {
    printf 'take:\n  - path: dns.nameserver\n' >"$BATS_TEST_TMPDIR/take.yaml"

    run mi_take_validate "$FIXTURES/base.yaml" "$FIXTURES/provider-a.yaml" "$BATS_TEST_TMPDIR/take.yaml"
    [ "$status" -ne 0 ]
    [[ "$output" == *"unknown mode"* ]]
}

@test "an entry with no path is rejected" {
    printf 'take:\n  - mode: union\n' >"$BATS_TEST_TMPDIR/take.yaml"

    run mi_take_validate "$FIXTURES/base.yaml" "$FIXTURES/provider-a.yaml" "$BATS_TEST_TMPDIR/take.yaml"
    [ "$status" -ne 0 ]
    [[ "$output" == *"no path"* ]]
}

@test "warnings survive a hard failure in the same spec" {
    printf 'take:\n  - path: dns.nameserver\n    mode: unoin\n  - path: dns.nope\n    mode: union\n' >"$BATS_TEST_TMPDIR/take.yaml"

    run mi_take_validate "$FIXTURES/base.yaml" "$FIXTURES/provider-a.yaml" "$BATS_TEST_TMPDIR/take.yaml"
    [ "$status" -ne 0 ]
    [[ "$output" == *"unknown mode unoin"* ]]
    [[ "$output" == *"unknown path dns.nope"* ]]
}

@test "an empty spec is valid: take is optional" {
    printf 'take: []\n' >"$BATS_TEST_TMPDIR/take.yaml"

    run mi_take_validate "$FIXTURES/base.yaml" "$FIXTURES/provider-a.yaml" "$BATS_TEST_TMPDIR/take.yaml"
    [ "$status" -eq 0 ]
}
