#!/usr/bin/env bats
# Seam under test: provider selection and the build it feeds, SPEC.md §3.4/§5.
#   mi_active_providers, mi_provider_names, mi_providers_filtered,
#   mi_provider_cache, mi_build, mi_switch
# `mihomo` is stubbed (MIHOMO_BIN), because `mihomo -t` is an external tool.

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
    source "$MIHOMO_PROJECT/lib/common.sh"
    source "$MIHOMO_PROJECT/lib/borrow.sh"
    source "$MIHOMO_PROJECT/lib/build.sh"
}

@test "active providers are read from the active: key, in file order" {
    run mi_active_providers
    [ "$status" -eq 0 ]
    [ "$output" = "a" ]

    yq -i '.active = ["b", "a"]' "$MIHOMO_PROVIDERS"
    run mi_active_providers
    [ "$output" = "b
a" ]
}

@test "every block is a known provider, whether active or not" {
    run mi_provider_names
    [ "$output" = "a
b" ]
}

@test "a providers file with no active: key falls back to every block, as the old build did" {
    yq -i 'del(.active)' "$MIHOMO_PROVIDERS"

    run mi_build
    [ "$status" -eq 0 ]
    [[ "$output" == *"active: (unset) - emitting all providers"* ]]

    got=$(yq -o=json -I=0 '.proxy-providers | keys' "$MIHOMO_STATE/runtime.yaml")
    [ "$got" = '["a","b"]' ]
}

@test "the emitted config carries only the active provider, and never the active: key" {
    run mi_build
    [ "$status" -eq 0 ]

    [ "$(yq -o=json -I=0 '.proxy-providers | keys' "$MIHOMO_STATE/runtime.yaml")" = '["a"]' ]
    [ "$(yq -o=json -I=0 'has("active")' "$MIHOMO_STATE/runtime.yaml")" = "false" ]
}

@test "an active name with no block stops the build and names the provider" {
    yq -i '.active = ["nope"]' "$MIHOMO_PROVIDERS"

    run mi_build
    [ "$status" -ne 0 ]
    [[ "$output" == *"active provider 'nope' has no proxy-providers block"* ]]
}

@test "a provider that is not active never influences the runtime, even with a fresh cache on disk" {
    run mi_build
    [ "$status" -eq 0 ]

    ns=$(yq -o=json -I=0 '.dns.nameserver' "$MIHOMO_STATE/runtime.yaml")
    [[ "$ns" != *"airport-b.invalid"* ]]
    [ ! -f "$MIHOMO_STATE/overlay.b.yaml" ]
}

@test "no provider cache yet: nothing is lifted, base's dns survives, the build still succeeds" {
    rm "$MIHOMO_HOME/proxy_providers/a.yaml"

    run mi_build
    [ "$status" -eq 0 ]
    [[ "$output" == *"borrow: a: nothing - no provider cache yet"* ]]
    [ "$(yq -o=json -I=0 '.dns.nameserver' "$MIHOMO_STATE/runtime.yaml")" = '["https://doh.pub/dns-query","https://dns.alidns.com/dns-query"]' ]
}

@test "two active providers merge in list order and the later one wins a conflicting borrow path wholesale" {
    # Lists replace rather than append (README §Where a setting goes), so a
    # conflicting path comes from the last provider in active:, not from both.
    yq -i '.active = ["a", "b"]' "$MIHOMO_PROVIDERS"

    run mi_build
    [ "$status" -eq 0 ]
    [[ "$output" == *"borrow: a: "* ]]
    [[ "$output" == *"borrow: b: "* ]]

    ns=$(yq -o=json -I=0 '.dns.nameserver' "$MIHOMO_STATE/runtime.yaml")
    [[ "$ns" == *"airport-b.invalid"* ]]
    [[ "$ns" != *"airport-a.invalid"* ]]
}

@test "switch rewrites the active key and leaves the tokens alone" {
    run mi_switch b
    [ "$status" -eq 0 ]

    [ "$(yq -o=json -I=0 '.active' "$MIHOMO_PROVIDERS")" = '["b"]' ]
    [ "$(yq -r '.proxy-providers.a.url' "$MIHOMO_PROVIDERS")" = "https://token-a.invalid/subscribe" ]
    [ "$(yq -o=json -I=0 '.proxy-providers | keys' "$MIHOMO_STATE/runtime.yaml")" = '["b"]' ]
}

@test "switching to an unknown provider changes nothing and fails" {
    before=$(cat "$MIHOMO_PROVIDERS")

    run mi_switch nope
    [ "$status" -ne 0 ]
    [[ "$output" == *"no provider block named 'nope'"* ]]
    [ "$(cat "$MIHOMO_PROVIDERS")" = "$before" ]
}

@test "a rewrite that cannot preserve the providers leaves the file untouched" {
    # The file holds a token, so a half-written providers.yaml is unrecoverable.
    before=$(cat "$MIHOMO_PROVIDERS")
    chmod 444 "$MIHOMO_PROVIDERS"

    run mi_switch b
    chmod 644 "$MIHOMO_PROVIDERS"
    [ "$status" -ne 0 ]
    [ "$(cat "$MIHOMO_PROVIDERS")" = "$before" ]
    [ "$(yq -o=json -I=0 '.active' "$MIHOMO_PROVIDERS")" = '["a"]' ]
}

@test "bare switch lists the providers and stars the active one" {
    run mi_switch
    [ "$status" -eq 0 ]
    [[ "$output" == *"* a"* ]]
    [[ "$output" == *"  b"* ]]
}

@test "bare switch says which providers have no cache yet" {
    rm "$MIHOMO_HOME/proxy_providers/b.yaml"

    run mi_switch
    [ "$status" -eq 0 ]
    [[ "$output" == *"no cache"* ]]
}

@test "a provider still holding the placeholder url is called out, but the build proceeds on the cache" {
    yq -i '.proxy-providers.a.url = "<PASTE_SUBSCRIPTION_URL>"' "$MIHOMO_PROVIDERS"

    run mi_build
    [ "$status" -eq 0 ]
    [[ "$output" == *"provider 'a' has no real url yet"* ]]
}

@test "a rejected config leaves no runtime behind: the validator gates the write" {
    printf '#!/bin/sh\necho "level=error msg=bang" >&2\nexit 1\n' >"$BATS_TEST_TMPDIR/stub-bad.sh"
    chmod +x "$BATS_TEST_TMPDIR/stub-bad.sh"
    export MIHOMO_BIN="$BATS_TEST_TMPDIR/stub-bad.sh"

    run mi_build
    [ "$status" -ne 0 ]
    [ ! -f "$MIHOMO_STATE/runtime.yaml" ]
    [[ "$output" == *"level=error msg=bang"* ]]
}

@test "the validator is called with mihomo's home dir and a runtime.yaml it may reject" {
    run mi_build
    [ "$status" -eq 0 ]
    [[ "$(cat "$STUB_LOG")" == "-t -d $MIHOMO_HOME -f "*"runtime.yaml" ]]
}

@test "a missing providers file points at the seed to copy" {
    rm "$MIHOMO_PROVIDERS"

    run mi_build
    [ "$status" -ne 0 ]
    [[ "$output" == *"cp $MIHOMO_PROJECT/config/providers.example.yaml"* ]]
}

@test "an invalid borrow spec stops the build before mihomo is asked anything" {
    # A hard failure is what gates the write now: a path in neither document only
    # warns (see validate.bats), an unknown mode is still fatal.
    printf 'borrow:\n  default:\n    dns.nameserver: unoin\n' >"$BATS_TEST_TMPDIR/borrow-bad.yaml"
    export MIHOMO_BORROW="$BATS_TEST_TMPDIR/borrow-bad.yaml"

    run mi_build
    [ "$status" -ne 0 ]
    [[ "$output" == *"unknown mode unoin"* ]]
    [ ! -f "$STUB_LOG" ]
}

@test "the build never prompts when zsh has aliased mv and rm to -i (the sourced-from-.zshrc case)" {
    # `source mio.sh` in an interactive zsh happens AFTER OMZ's common-aliases
    # set mv='mv -i', and zsh expands aliases while parsing the sourced function
    # bodies. A bare `mv` then asks "overwrite …? (y/n [n])"; answered no (or
    # EOF), $overlay stays `{}` and the borrow is dropped while the build reports
    # success. Hence `command mv` / `command rm` in lib/.
    command -v zsh >/dev/null 2>&1 || skip "zsh not installed"
    printf '{}\n' >"$MIHOMO_STATE/runtime.yaml"

    run zsh -c '
        alias mv="mv -i"
        alias rm="rm -i"
        source "$MIHOMO_PROJECT/lib/common.sh"
        source "$MIHOMO_PROJECT/lib/borrow.sh"
        source "$MIHOMO_PROJECT/lib/build.sh"
        mi_build
    '</dev/null

    [ "$status" -eq 0 ]
    [[ "$output" != *"overwrite"* ]]
    [[ "$(yq -o=json -I=0 '.dns.nameserver' "$MIHOMO_STATE/runtime.yaml")" == *"airport-a.invalid"* ]]
}

# --- the borrow spec's own guards, which are ours and not provider drift ---

@test "a borrow block naming no provider stops the build and names it" {
    printf 'borrow:\n  default:\n    hosts: union\n  typo-name:\n    hosts: union\n' \
        >"$BATS_TEST_TMPDIR/borrow.yaml"
    export MIHOMO_BORROW="$BATS_TEST_TMPDIR/borrow.yaml"

    run mi_build
    [ "$status" -ne 0 ]
    [[ "$output" == *"block typo-name names no known provider"* ]]
    [[ "$output" == *"known: a, b"* ]]
    [ ! -f "$MIHOMO_STATE/runtime.yaml" ]
}

@test "a malformed entry in the borrow of an inactive provider still stops the build" {
    printf 'borrow:\n  default:\n    hosts: union\n  b:\n    hosts: unoin\n' \
        >"$BATS_TEST_TMPDIR/borrow.yaml"
    export MIHOMO_BORROW="$BATS_TEST_TMPDIR/borrow.yaml"

    run mi_build
    [ "$status" -ne 0 ]
    [[ "$output" == *"unknown mode unoin for path hosts (borrow b)"* ]]
    [ ! -f "$MIHOMO_STATE/runtime.yaml" ]
}

@test "the build uses the provider's complete borrow rule and says where it came from" {
    printf 'borrow:\n  default:\n    dns.nameserver: union\n    hosts: union\n  a:\n    dns.nameserver: replace\n' \
        >"$BATS_TEST_TMPDIR/borrow.yaml"
    export MIHOMO_BORROW="$BATS_TEST_TMPDIR/borrow.yaml"

    run mi_build
    [ "$status" -eq 0 ]
    [[ "$output" == *"borrow: a: dns.nameserver (provider borrow)"* ]]
    [ "$(yq -o=json -I=0 '.dns.nameserver' "$MIHOMO_STATE/overlay.a.yaml")" = \
      '["https://airport-a.invalid/api-query","https://doh.pub/dns-query"]' ]
    # complete replacement: default's hosts is not borrowed for a
    [ "$(yq -o=json -I=0 '.hosts' "$MIHOMO_STATE/overlay.a.yaml")" = "null" ]
}

@test "the default fallback line carries no provider borrow marker" {
    run mi_build
    [ "$status" -eq 0 ]
    [[ "$output" == *"borrow: a: "* ]]
    [[ "$output" != *"(provider borrow)"* ]]
}

@test "a missing borrow spec points at the example to copy" {
    export MIHOMO_BORROW="$BATS_TEST_TMPDIR/no-such-borrow.yaml"

    run mi_build
    [ "$status" -ne 0 ]
    [[ "$output" == *"cp $MIHOMO_PROJECT/config/borrow.yaml.example"* ]]
}
