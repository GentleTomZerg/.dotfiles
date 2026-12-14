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

# --- mi_take_validate_spec: the whole file, including providers not active ---

@test "a spec with a provider take passes silently" {
    printf 'take:\n  - path: dns.nameserver\n    mode: union\nper-provider:\n  a:\n    - path: hosts\n      mode: union\n' \
        >"$BATS_TEST_TMPDIR/take.yaml"

    run mi_take_validate_spec "$BATS_TEST_TMPDIR/take.yaml"
    [ "$status" -eq 0 ]
    [ -z "$output" ]
}

@test "an empty provider take warns and is otherwise a no-op" {
    run mi_take_validate_spec "$FIXTURES/take-per-provider.yaml"
    [ "$status" -eq 0 ]
    [[ "$output" == *"per-provider block for b is empty; it lifts nothing extra"* ]]
}

@test "a malformed entry in a provider take fails, naming the block" {
    printf 'take:\n  - path: dns.nameserver\n    mode: union\nper-provider:\n  a:\n    - path: hosts\n      mode: unoin\n' \
        >"$BATS_TEST_TMPDIR/take.yaml"

    run mi_take_validate_spec "$BATS_TEST_TMPDIR/take.yaml"
    [ "$status" -ne 0 ]
    [[ "$output" == *"unknown mode unoin for path hosts (per-provider a)"* ]]
}

@test "an entry with no path inside a provider take fails" {
    printf 'per-provider:\n  a:\n    - mode: union\n' >"$BATS_TEST_TMPDIR/take.yaml"

    run mi_take_validate_spec "$BATS_TEST_TMPDIR/take.yaml"
    [ "$status" -ne 0 ]
    [[ "$output" == *"an entry has no path (per-provider a)"* ]]
}

@test "a spec with no per-provider key at all is valid" {
    run mi_take_validate_spec "$FIXTURES/take-union.yaml"
    [ "$status" -eq 0 ]
    [ -z "$output" ]
}

@test "a path listed twice in the same block stops the build" {
    printf 'take:\n  - path: hosts\n    mode: union\n  - path: hosts\n    mode: replace\n' \
        >"$BATS_TEST_TMPDIR/take.yaml"

    run mi_take_validate_spec "$BATS_TEST_TMPDIR/take.yaml"
    [ "$status" -ne 0 ]
    [[ "$output" == *"duplicate path hosts"* ]]
}

@test "the same path in the default take and in a provider take is the override, not a duplicate" {
    run mi_take_validate_spec "$FIXTURES/take-per-provider.yaml"
    [ "$status" -eq 0 ]
}
