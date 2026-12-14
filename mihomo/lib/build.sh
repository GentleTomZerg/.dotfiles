#!/bin/bash
# lib/build.sh — provider selection and the runtime config build.
#
#   active: [e-ix]        which proxy-providers blocks are emitted (SPEC.md §3.4)
#
# No provider block is ever read from a glob: names come from providers.yaml, so
# a cache left behind by a subscription you removed cannot leak in. No process
# control lives here either — start/stop/restart belong to lib/proxy.sh, which
# keeps every function below unit-testable.
#
# Every `mv` and `rm` is written `command mv` / `command rm` on purpose. This
# file is sourced from an interactive zsh, where OMZ's common-aliases has set
# `mv='mv -i'`; zsh expands aliases when it parses a function body, so a bare
# `mv` would prompt "overwrite …? (y/n [n])" and a declined answer would leave
# $overlay as `{}` — the take silently dropped, with the build still succeeding.

# mi_names_in FILE — every proxy-providers block name in FILE, one per line.
# shellcheck disable=SC2016  # yq expressions are single-quoted deliberately: $base etc. are yq variables

function mi_names_in() {
    [[ -f "$1" ]] || return 0
    yq -r '(.proxy-providers // {}) | keys | .[]' "$1" 2>/dev/null
}

# mi_provider_names — every block in providers.yaml, one per line.
function mi_provider_names() {
    mi_names_in "$MIHOMO_PROVIDERS"
}

# mi_active_line — the active set on one line, for status and help output.
function mi_active_line() {
    mi_active_providers | tr '\n' ' ' | sed 's/ $//'
}

# mi_cache_age FILE — "3h old", or "no cache". `date -r` reads a file's mtime on
# both BSD and GNU.
function mi_cache_age() {
    local secs
    if [[ ! -f "$1" ]]; then
        printf 'no cache\n'
        return 0
    fi
    secs=$(( $(date +%s) - $(date -r "$1" +%s) ))
    if (( secs < 3600 )); then
        printf '%dm old\n' $(( secs / 60 ))
    elif (( secs < 86400 )); then
        printf '%dh old\n' $(( secs / 3600 ))
    else
        printf '%dd old\n' $(( secs / 86400 ))
    fi
}

# mi_paths_in FILE — the lifted paths of an overlay, one per line.
function mi_paths_in() {
    yq -r '(.dns // {}) as $d
           | [$d | keys[] | "dns." + .] + [(keys[] | select(. != "dns"))]
           | .[]' "$1" 2>/dev/null
}

# mi_active_providers — the emitted set: `active:`, or every block when unset.
function mi_active_providers() {
    local explicit
    explicit=$(yq -r '(.active // []) | .[]' "$MIHOMO_PROVIDERS" 2>/dev/null)
    if [[ -n "$explicit" ]]; then
        printf '%s\n' "$explicit"
    else
        mi_provider_names
    fi
}

# mi_provider_cache NAME — absolute path of that provider's fetched cache.
# A relative `path:` is relative to MIHOMO_HOME, the way mihomo resolves it.
function mi_provider_cache() {
    # NOT `path`: in zsh that is a special parameter tied to $PATH, so assigning
    # it would rewrite the search path for the rest of the function.
    local name=$1 ppath
    ppath=$(NAME="$name" yq -r '.proxy-providers[strenv(NAME)].path // ""' "$MIHOMO_PROVIDERS" 2>/dev/null)
    if [[ -z "$ppath" ]]; then
        printf '%s\n' "$MIHOMO_HOME/proxy_providers/$name.yaml"
    elif [[ "$ppath" == /* ]]; then
        printf '%s\n' "$ppath"
    else
        printf '%s\n' "$MIHOMO_HOME/${ppath#./}"
    fi
}

# mi_overlay_summary FILE — the lifted paths on one comma-separated line.
function mi_overlay_summary() {
    mi_paths_in "$1" | paste -sd, - | sed 's/,/, /g'
}

# mi_build [PROVIDER...] — lift, merge, validate, atomically replace the runtime.
# With no argument, builds the active set.
# shellcheck disable=SC2120  # optional PROVIDER args; `mio build NAME` passes them
function mi_build() {
    local providers json sep tmpdir overlay empty p cache names diag orphans

    if [[ ! -f "$MIHOMO_PROVIDERS" ]]; then
        mi_warn "no providers file at $MIHOMO_PROVIDERS"
        mi_warn "  cp $MIHOMO_PROVIDERS_SEED $MIHOMO_PROVIDERS   # then fill in the URL"
        return 1
    fi
    if [[ ! -f "$MIHOMO_BASE" ]]; then
        mi_warn "no base config at $MIHOMO_BASE"
        return 1
    fi

    # take.yaml is ours, not the provider's: a malformed entry, or a block naming
    # no provider, is a mistake that would otherwise lift nothing and say nothing
    # — so both stop the build before anything is merged. Provider *data*
    # drifting stays a warning (mi_take_warnings); this is the other direction.
    if ! mi_take_validate_spec "$MIHOMO_TAKE"; then
        return 1
    fi
    orphans=$(yq -r '."per-provider" // {} | keys | .[]' "$MIHOMO_TAKE" 2>/dev/null \
        | grep -vxF -f <(mi_provider_names) || true)
    if [[ -n "$orphans" ]]; then
        mi_warn "take: per-provider block(s) name no provider: $(printf '%s\n' "$orphans" | paste -sd, -)"
        mi_warn "  known providers: $(mi_provider_names | paste -sd, -)"
        return 1
    fi

    if [[ $# -gt 0 ]]; then
        providers=$(printf '%s\n' "$@")
    else
        if [[ "$(yq -r '(.active // []) | length' "$MIHOMO_PROVIDERS")" == "0" ]]; then
            mi_info "active: (unset) - emitting all providers"
        fi
        providers=$(mi_active_providers)
    fi
    if [[ -z "$providers" ]]; then
        mi_warn "no providers to build: set active: [name] in $MIHOMO_PROVIDERS"
        return 1
    fi

    names=$(mi_provider_names)
    while IFS= read -r p; do
        if ! printf '%s\n' "$names" | grep -qx "$p"; then
            mi_warn "active provider '$p' has no proxy-providers block in $MIHOMO_PROVIDERS"
            return 1
        fi
        case "$(NAME="$p" yq -r '.proxy-providers[strenv(NAME)].url // ""' "$MIHOMO_PROVIDERS" 2>/dev/null)" in
            *"<"* | "")
                mi_warn "provider '$p' has no real url yet; mihomo cannot refresh it"
                mi_warn "  paste your subscription url into $MIHOMO_PROVIDERS"
                ;;
        esac
    done <<<"$providers"

    tmpdir=$(mktemp -d "${TMPDIR:-/tmp}/mio.XXXXXX") || return 1
    mkdir -p "$MIHOMO_STATE"

    # An empty document stands in for a provider never fetched, so the take spec
    # is still validated against base.yaml on a fresh machine.
    empty="$tmpdir/empty.yaml"
    printf '{}\n' >"$empty"

    overlay="$tmpdir/overlay.yaml"
    printf '{}\n' >"$overlay"

    while IFS= read -r p; do
        cache=$(mi_provider_cache "$p")
        local sub="$empty"
        [[ -f "$cache" ]] && sub="$cache"

        if ! MI_TAKE_PROVIDER="$p" mi_take_validate "$MIHOMO_BASE" "$sub" "$MIHOMO_TAKE"; then
            command rm -rf "$tmpdir"
            return 1
        fi

        if [[ -f "$cache" ]]; then
            if ! MI_TAKE_PROVIDER="$p" mi_take_overlay "$MIHOMO_BASE" "$cache" "$MIHOMO_TAKE" >"$MIHOMO_STATE/overlay.$p.yaml"; then
                command rm -rf "$tmpdir"
                return 1
            fi
            mi_info "take: $p: $(mi_overlay_summary "$MIHOMO_STATE/overlay.$p.yaml")"
        else
            printf '{}\n' >"$MIHOMO_STATE/overlay.$p.yaml"
            mi_info "take: $p: nothing - no provider cache yet"
        fi

        # Later providers win a conflicting path, so merge in list order.
        if ! yq eval-all 'select(fileIndex == 0) * select(fileIndex == 1)' \
            "$overlay" "$MIHOMO_STATE/overlay.$p.yaml" >"$tmpdir/overlay.next.yaml"; then
            command rm -rf "$tmpdir"
            return 1
        fi
        command mv "$tmpdir/overlay.next.yaml" "$overlay"
    done <<<"$providers"

    # The active set, and nothing else; `active:` is ours, never mihomo's.
    json="["
    sep=""
    while IFS= read -r p; do
        json="$json$sep\"$p\""
        sep=","
    done <<<"$providers"
    json="$json]"

    if ! MI_ACTIVE="$json" yq 'del(.active) | .proxy-providers |= with_entries(select(.key as $k | (strenv(MI_ACTIVE) | from_json) | any_c(. == $k)))' \
        "$MIHOMO_PROVIDERS" >"$tmpdir/providers.yaml"; then
        command rm -rf "$tmpdir"
        return 1
    fi

    if ! yq eval-all 'select(fileIndex == 0) * select(fileIndex == 1) * select(fileIndex == 2)' \
        "$MIHOMO_BASE" "$tmpdir/providers.yaml" "$overlay" >"$tmpdir/runtime.yaml"; then
        mi_warn "failed to merge base, providers and overlay"
        command rm -rf "$tmpdir"
        return 1
    fi

    # `mihomo -t` parses the whole config, so a malformed lifted dns: dies here.
    # The validator reads the temp file; the runtime is only replaced once it passes.
    if ! diag=$("$MIHOMO_BIN" -t -d "$MIHOMO_HOME" -f "$tmpdir/runtime.yaml" 2>&1); then
        mi_warn "runtime config failed '$MIHOMO_BIN -t'; not written"
        printf '%s\n' "$diag" >&2
        command rm -rf "$tmpdir"
        return 1
    fi

    # With more than one active provider, say who won each path: lists replace,
    # so the last provider in `active:` supplies the whole list.
    if [[ "$(printf '%s\n' "$providers" | wc -l | tr -d ' ')" -gt 1 ]]; then
        : >"$tmpdir/winners"
        while IFS= read -r p; do
            while IFS= read -r lifted; do
                [[ -n "$lifted" ]] && printf '%s %s\n' "$lifted" "$p" >>"$tmpdir/winners"
            done <<<"$(mi_paths_in "$MIHOMO_STATE/overlay.$p.yaml")"
        done <<<"$providers"
        awk '{winner[$1] = $2} END {for (k in winner) printf "take: %s <- %s (later active wins)\n", k, winner[k]}' \
            "$tmpdir/winners" | sort
    fi

    command mv "$tmpdir/runtime.yaml" "$MIHOMO_RUNTIME"
    command rm -rf "$tmpdir"

    mi_info "runtime: $MIHOMO_RUNTIME"
    return 0
}

# mi_switch [NAME] — rewrite `active:` (or list the providers when bare).
# Deliberately does not restart: that is the caller's job, so this stays free of
# process control and privilege.
function mi_switch() {
    local name=${1:-} tmp

    if [[ -z "$name" ]]; then
        mi_list_providers
        return 0
    fi

    if ! mi_provider_names | grep -qx "$name"; then
        mi_warn "no provider block named '$name' in $MIHOMO_PROVIDERS"
        return 1
    fi

    # Never `yq -i` this file: it holds a token, and yq writes partial output as
    # it evaluates, so a failing expression truncates it. Write aside, prove the
    # proxy-providers survived, and only then replace.
    tmp=$(mktemp "${TMPDIR:-/tmp}/mio.providers.XXXXXX") || return 1
    if ! NAME="$name" yq '.active = [strenv(NAME)]' "$MIHOMO_PROVIDERS" >"$tmp"; then
        command rm -f "$tmp"
        mi_warn "could not rewrite $MIHOMO_PROVIDERS; it is untouched"
        return 1
    fi
    if [[ -z "$(mi_names_in "$tmp")" ]]; then
        command rm -f "$tmp"
        mi_warn "refusing to write $MIHOMO_PROVIDERS: the rewrite lost every proxy-providers block"
        return 1
    fi
    if ! cat "$tmp" >"$MIHOMO_PROVIDERS"; then
        command rm -f "$tmp"
        mi_warn "could not write $MIHOMO_PROVIDERS; it is untouched"
        return 1
    fi
    command rm -f "$tmp"

    mi_info "active: $name"
    # shellcheck disable=SC2119  # switch always rebuilds the whole active set
    mi_build || return 1
}

# mi_list_providers — one line per block: `*` for active, name, cache age.
function mi_list_providers() {
    local p active mark cache age names
    active=$(mi_active_providers)
    names=$(mi_provider_names)

    while IFS= read -r p; do
        [[ -n "$p" ]] || continue
        mark=" "
        printf '%s\n' "$active" | grep -qx "$p" && mark="*"
        cache=$(mi_provider_cache "$p")
        age=$(mi_cache_age "$cache")
        printf '%s %-12s %s\n' "$mark" "$p" "$age"
    done <<<"$names"
}
