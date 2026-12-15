#!/usr/bin/env bats
# Seam under test: `mi_borrow plan BASE SUB SPEC PROVIDER KNOWN_NAMES OUT` —
# writes the overlay to OUT, prints the applied level (default|provider) on
# stdout, warnings/errors on stderr. Expected values hand-computed from
# SPEC.md §3.3.

setup() {
    load 'test_helper'
    source "$MIHOMO_PROJECT/lib/borrow.sh"
    KNOWN=$'a\nb\nc'
    OUT="$BATS_TEST_TMPDIR/overlay.yaml"
}

borrow_plan() {
    # borrow_plan PROVIDER SPEC [SUB] [OUT]
    mi_borrow plan "$FIXTURES/base.yaml" "${3:-$FIXTURES/provider-a.yaml}" \
        "$2" "$1" "$KNOWN" "${4:-$OUT}"
}

@test "union of lists: subscription entries first, base's appended, duplicates collapse" {
    run borrow_plan a "$FIXTURES/borrow-union.yaml"
    [ "$status" -eq 0 ]
    [ "$output" = "default" ]

    got=$(yq -o=json -I=0 '.dns.nameserver' "$OUT")
    [ "$got" = '["https://airport-a.invalid/api-query","https://doh.pub/dns-query","https://dns.alidns.com/dns-query"]' ]
}

@test "union keeps base's essential fake-ip-filter entries" {
    run borrow_plan a "$FIXTURES/borrow-union.yaml"
    [ "$status" -eq 0 ]

    got=$(yq -o=json -I=0 '.dns.fake-ip-filter' "$OUT")
    [ "$got" = '["*.lan","*.linksys.com","+.lan","+.ts.net"]' ]
}

@test "replace takes the subscription's list and drops base's entirely" {
    run borrow_plan a "$FIXTURES/borrow-replace.yaml"
    [ "$status" -eq 0 ]

    got=$(yq -o=json -I=0 '.dns.nameserver' "$OUT")
    [ "$got" = '["https://airport-a.invalid/api-query","https://doh.pub/dns-query"]' ]
}

@test "replace on a scalar takes the subscription's value" {
    run borrow_plan a "$FIXTURES/borrow-union.yaml"
    [ "$status" -eq 0 ]

    got=$(yq -o=json -I=0 '.dns.use-hosts' "$OUT")
    [ "$got" = 'true' ]
}

@test "union of maps: shallow merge, subscription wins per key, base keys survive" {
    run borrow_plan a "$FIXTURES/borrow-union.yaml"
    [ "$status" -eq 0 ]

    got=$(yq -o=json -I=0 '.hosts' "$OUT")
    [ "$got" = '{"base.example":"10.0.0.1","router-a.example":"192.168.1.1"}' ]
}

@test "a path the subscription lacks is a no-op, not an error" {
    printf 'borrow:\n  default:\n    dns.fake-ip-filter: union\n    dns.nameserver: union\n' \
        >"$BATS_TEST_TMPDIR/borrow.yaml"

    run borrow_plan a "$BATS_TEST_TMPDIR/borrow.yaml" "$FIXTURES/provider-b.yaml"
    [ "$status" -eq 0 ]

    got=$(yq -o=json -I=0 '.dns.fake-ip-filter' "$OUT")
    [ "$got" = "null" ]
}

@test "an empty list in the subscription is a no-op, so base's list survives the merge" {
    printf 'dns:\n  nameserver: []\n' >"$BATS_TEST_TMPDIR/sub.yaml"
    printf 'borrow:\n  default:\n    dns.nameserver: replace\n' >"$BATS_TEST_TMPDIR/borrow.yaml"

    run borrow_plan a "$BATS_TEST_TMPDIR/borrow.yaml" "$BATS_TEST_TMPDIR/sub.yaml"
    [ "$status" -eq 0 ]

    got=$(yq -o=json -I=0 '.dns.nameserver' "$OUT")
    [ "$got" = "null" ]
}

@test "an empty borrow block produces an empty overlay" {
    printf 'borrow:\n  default: {}\n' >"$BATS_TEST_TMPDIR/borrow.yaml"

    run borrow_plan a "$BATS_TEST_TMPDIR/borrow.yaml"
    [ "$status" -eq 0 ]
    [ "$output" = "default" ]
    [ "$(yq -o=json -I=0 '.' "$OUT")" = "{}" ]
}

@test "the overlay holds borrowed paths only, never the spec itself" {
    run borrow_plan a "$FIXTURES/borrow-union.yaml"
    [ "$status" -eq 0 ]

    got=$(yq -r 'keys | join(",")' "$OUT")
    [ "$got" = "dns,hosts" ]
}

@test "deep paths index by segment, not by yq arithmetic (dns.fake-ip-filter)" {
    printf 'borrow:\n  default:\n    dns.fake-ip-filter: replace\n' >"$BATS_TEST_TMPDIR/borrow.yaml"

    run borrow_plan a "$BATS_TEST_TMPDIR/borrow.yaml"
    [ "$status" -eq 0 ]

    got=$(yq -o=json -I=0 '.dns.fake-ip-filter' "$OUT")
    [ "$got" = '["*.lan","*.linksys.com"]' ]
}

# --- per-provider rule: complete replacement, default fallback ---

@test "a provider block is a complete rule: it replaces default wholesale" {
    run borrow_plan a "$FIXTURES/borrow-per-provider.yaml"
    [ "$status" -eq 0 ]
    [ "$output" = "provider" ]

    # a only names nameserver; default's hosts/fake-ip-filter do not leak in
    [ "$(yq -o=json -I=0 '.dns.nameserver' "$OUT")" = \
      '["https://airport-a.invalid/api-query","https://doh.pub/dns-query"]' ]
    [ "$(yq -o=json -I=0 '.hosts' "$OUT")" = "null" ]
    [ "$(yq -o=json -I=0 '.dns.fake-ip-filter' "$OUT")" = "null" ]
}

@test "a provider with no block falls back to default" {
    run borrow_plan c "$FIXTURES/borrow-per-provider.yaml"
    [ "$status" -eq 0 ]
    [ "$output" = "default" ]

    [ "$(yq -o=json -I=0 '.dns.nameserver' "$OUT")" = \
      '["https://airport-a.invalid/api-query","https://doh.pub/dns-query","https://dns.alidns.com/dns-query"]' ]
    [ "$(yq -o=json -I=0 '.hosts' "$OUT")" = \
      '{"base.example":"10.0.0.1","router-a.example":"192.168.1.1"}' ]
}

@test "an empty provider block is legal and borrows nothing" {
    run borrow_plan b "$FIXTURES/borrow-per-provider.yaml"
    [ "$status" -eq 0 ]
    [ "$output" = "provider" ]
    [ "$(yq -o=json -I=0 '.' "$OUT")" = "{}" ]
}

@test "long form relocates a borrowed value to its to path" {
    printf 'borrow:\n  default:\n    dns.nameserver:\n      mode: replace\n      to: dns.proxy-server-nameserver\n' \
        >"$BATS_TEST_TMPDIR/borrow.yaml"

    run borrow_plan a "$BATS_TEST_TMPDIR/borrow.yaml"
    [ "$status" -eq 0 ]
    [ "$output" = "default" ]
    [ "$(yq -o=json -I=0 '.dns.proxy-server-nameserver' "$OUT")" = \
      '["https://airport-a.invalid/api-query","https://doh.pub/dns-query"]' ]
    [ "$(yq -o=json -I=0 '.dns.nameserver' "$OUT")" = "null" ]
}

@test "YAML merge builds a provider rule and explicit entries override it" {
    printf 'borrow:\n  default: &default\n    hosts: union\n    dns.nameserver: replace\n  a:\n    <<: *default\n    dns.nameserver: union\n' \
        >"$BATS_TEST_TMPDIR/borrow.yaml"

    run borrow_plan a "$BATS_TEST_TMPDIR/borrow.yaml"
    [ "$status" -eq 0 ]
    [ "$output" = "provider" ]
    [ "$(yq -o=json -I=0 '.hosts' "$OUT")" = \
      '{"base.example":"10.0.0.1","router-a.example":"192.168.1.1"}' ]
    [ "$(yq -o=json -I=0 '.dns.nameserver' "$OUT")" = \
      '["https://airport-a.invalid/api-query","https://doh.pub/dns-query","https://dns.alidns.com/dns-query"]' ]
}
