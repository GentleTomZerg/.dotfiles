#!/usr/bin/env bats
# Seam under test: `mi_take_overlay BASE SUB TAKE` — prints the overlay document
# and nothing else. Expected values are hand-computed from SPEC.md §3.3.

setup() {
    load 'test_helper'
    source "$MIHOMO_PROJECT/lib/take.sh"
}

@test "union of lists: subscription entries first, base's appended, duplicates collapse" {
    run mi_take_overlay "$FIXTURES/base.yaml" "$FIXTURES/provider-a.yaml" "$FIXTURES/take-union.yaml"
    [ "$status" -eq 0 ]

    got=$(printf '%s\n' "$output" | yq -o=json -I=0 '.dns.nameserver')
    [ "$got" = '["https://airport-a.invalid/api-query","https://doh.pub/dns-query","https://dns.alidns.com/dns-query"]' ]
}

@test "union keeps base's essential fake-ip-filter entries the old yq program mirrored by hand" {
    run mi_take_overlay "$FIXTURES/base.yaml" "$FIXTURES/provider-a.yaml" "$FIXTURES/take-union.yaml"
    [ "$status" -eq 0 ]

    got=$(printf '%s\n' "$output" | yq -o=json -I=0 '.dns.fake-ip-filter')
    [ "$got" = '["*.lan","*.linksys.com","+.lan","+.ts.net"]' ]
}

@test "replace takes the subscription's list and drops base's entirely" {
    run mi_take_overlay "$FIXTURES/base.yaml" "$FIXTURES/provider-a.yaml" "$FIXTURES/take-replace.yaml"
    [ "$status" -eq 0 ]

    got=$(printf '%s\n' "$output" | yq -o=json -I=0 '.dns.nameserver')
    [ "$got" = '["https://airport-a.invalid/api-query","https://doh.pub/dns-query"]' ]
}

@test "replace on a scalar takes the subscription's value" {
    run mi_take_overlay "$FIXTURES/base.yaml" "$FIXTURES/provider-a.yaml" "$FIXTURES/take-union.yaml"
    [ "$status" -eq 0 ]

    got=$(printf '%s\n' "$output" | yq -o=json -I=0 '.dns.use-hosts')
    [ "$got" = 'true' ]
}

@test "union of maps: shallow merge, subscription wins per key, base keys survive" {
    run mi_take_overlay "$FIXTURES/base.yaml" "$FIXTURES/provider-a.yaml" "$FIXTURES/take-union.yaml"
    [ "$status" -eq 0 ]

    got=$(printf '%s\n' "$output" | yq -o=json -I=0 '.hosts')
    [ "$got" = '{"base.example":"10.0.0.1","router-a.example":"192.168.1.1"}' ]
}

@test "a path the subscription lacks is a no-op, not an error" {
    printf 'take:\n  - path: dns.fake-ip-filter\n    mode: union\n  - path: dns.nameserver\n    mode: union\n' >"$BATS_TEST_TMPDIR/take.yaml"

    run mi_take_overlay "$FIXTURES/base.yaml" "$FIXTURES/provider-b.yaml" "$BATS_TEST_TMPDIR/take.yaml"
    [ "$status" -eq 0 ]

    got=$(printf '%s\n' "$output" | yq -o=json -I=0 '.dns.fake-ip-filter')
    [ "$got" = "null" ]
}

@test "an empty list in the subscription is a no-op, so base's list survives the merge" {
    printf 'dns:\n  nameserver: []\n' >"$BATS_TEST_TMPDIR/sub.yaml"
    printf 'take:\n  - path: dns.nameserver\n    mode: replace\n' >"$BATS_TEST_TMPDIR/take.yaml"

    run mi_take_overlay "$FIXTURES/base.yaml" "$BATS_TEST_TMPDIR/sub.yaml" "$BATS_TEST_TMPDIR/take.yaml"
    [ "$status" -eq 0 ]

    got=$(printf '%s\n' "$output" | yq -o=json -I=0 '.dns.nameserver')
    [ "$got" = "null" ]
}

@test "an empty take list produces an empty overlay" {
    printf 'take: []\n' >"$BATS_TEST_TMPDIR/take.yaml"

    run mi_take_overlay "$FIXTURES/base.yaml" "$FIXTURES/provider-a.yaml" "$BATS_TEST_TMPDIR/take.yaml"
    [ "$status" -eq 0 ]
    [ "$(printf '%s\n' "$output" | yq -o=json -I=0 '.')" = "{}" ]
}

@test "the overlay holds lifted paths only, never the spec itself" {
    run mi_take_overlay "$FIXTURES/base.yaml" "$FIXTURES/provider-a.yaml" "$FIXTURES/take-union.yaml"
    [ "$status" -eq 0 ]

    got=$(printf '%s\n' "$output" | yq -r 'keys | join(",")')
    [ "$got" = "dns,hosts" ]
}

@test "deep paths index by segment, not by yq arithmetic (dns.fake-ip-filter)" {
    printf 'take:\n  - path: dns.fake-ip-filter\n    mode: replace\n' >"$BATS_TEST_TMPDIR/take.yaml"

    run mi_take_overlay "$FIXTURES/base.yaml" "$FIXTURES/provider-a.yaml" "$BATS_TEST_TMPDIR/take.yaml"
    [ "$status" -eq 0 ]

    got=$(printf '%s\n' "$output" | yq -o=json -I=0 '.dns.fake-ip-filter')
    [ "$got" = '["*.lan","*.linksys.com"]' ]
}
