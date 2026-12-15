#!/bin/bash
# lib/borrow.sh — the borrow engine.
#
# Reads a borrow spec (config/borrow.yaml), the machine base, one provider cache
# and the set of known provider names, and evaluates all borrow rules in one
# place. Public seam is one function with two actions:
#
#   mi_borrow validate SPEC KNOWN_NAMES
#   mi_borrow plan BASE SUB SPEC PROVIDER KNOWN_NAMES OUT
#
# `validate` checks the whole spec (structure, duplicates, orphan provider
# blocks, every known provider resolving to a block or `default`); diagnostics
# go to stderr, stdout stays empty, exit 0/1.
#
# `plan` does the same whole-spec validation for one provider, resolves that
# provider's complete rule (`borrow.<provider>`, else `borrow.default`), warns
# about paths in neither document, writes the overlay YAML to OUT, prints the
# applied level (`default` or `provider`) on stdout, and sends warnings/errors to
# stderr. Exit 0/1. Known names arrive as one newline-separated argument; the
# module never reads providers.yaml.
#
# Spec shape (see config/borrow.yaml and config/borrow.yaml.example):
#
#   borrow:
#     default:
#       hosts: union
#       dns.nameserver: replace
#     airport-2:
#       hosts: union
#       dns.nameserver: union
#
# A provider block is a complete rule, not merged with `default`. Modes:
#   union   lists concatenate (subscription first, then base, deduped); maps
#           shallow-merge with the subscription winning per key; scalars behave
#           as replace.
#   replace the subscription's value wholesale.
#
# There is no `keep`: base.yaml is the fallback, because a path the subscription
# does not supply is omitted from the overlay. An absent or empty value is a
# no-op. A path in neither document warns; an unknown/missing mode, duplicate
# path, non-map block, orphan block, or provider with no rule and no default
# stops the build.
#
# Expected values in tests/borrow.bats and tests/validate.bats are hand-computed
# from SPEC.md §3.3.
# shellcheck disable=SC2016  # yq expressions are single-quoted deliberately: $... are yq variables

_MI_BORROW_YQ='
    . as $doc |
    (($doc.borrow // {}) | if type == "!!map" then . else {} end) as $blocks |
    ($blocks | keys) as $bkeys |
    (strenv(MI_BORROW_KNOWN) | split("\n") | map(select(length > 0))) as $known |
    (strenv(MI_BORROW_PROVIDER) // "") as $prov |
    (if $prov == "" then {} else load(strenv(MI_BORROW_BASE)) end) as $base |
    (if $prov == "" then {} else load(strenv(MI_BORROW_SUB)) end) as $sub |
    ($blocks | to_entries | map({
      "name": .key,
      "is_map": ((.value | type) == "!!map"),
      "entries": (if (.value | type) == "!!map" then (.value | to_entries | map({"path": .key, "mode": .value})) else [] end)
    })) as $blist |
    (($blist | map(.name as $n | .entries | map(. + {"block": $n}))) | flatten) as $all |
    ($all | group_by(.block + "|" + .path) | map(select(length > 1) | .[0])) as $dups |
    ($blist | map(select((.is_map | not)) |
      "borrow: borrow block for " + .name + " is not a map of path: mode")) as $nonmap_errs |
    ($all | map(select((.path | length) == 0) |
      "borrow: an entry has no path (borrow " + .block + ")")) as $emptypath_errs |
    ($all | map(select((.mode != "replace") and (.mode != "union")) |
      "borrow: unknown mode " + ((.mode // "<missing>") | to_string) + " for path " + .path + " (borrow " + .block + ")")) as $mode_errs |
    ($dups | map("borrow: duplicate path " + .path + " (borrow " + .block + ")")) as $dup_errs |
    ($bkeys | map(select(. != "default") |
      select(. as $k | ($known | any_c(. == $k)) | not) |
      "borrow: block " + . + " names no known provider (known: " + ($known | join(", ")) + ")")) as $orph_errs |
    ($known | map(select(. as $k | (($bkeys | any_c(. == $k)) or ($bkeys | any_c(. == "default"))) | not) |
      "borrow: no borrow block for provider " + . + " and no default")) as $miss_errs |
    (if $prov != "" and ([ $known[] | select(. == $prov) ] | length) == 0
     then ["borrow: provider " + $prov + " is not a known provider (known: " + ($known | join(", ")) + ")"]
     else [] end) as $prov_errs |
    ($nonmap_errs + $emptypath_errs + $mode_errs + $dup_errs + $orph_errs + $miss_errs + $prov_errs) as $errors |
    if ($errors | length) > 0 then
      {"errors": $errors, "warnings": [], "level": null, "overlay": {}}
    elif $prov == "" then
      {"errors": [], "warnings": [], "level": null, "overlay": {}}
    else
      (if ($bkeys | any_c(. == $prov)) then {"block": $prov, "level": "provider"}
       else {"block": "default", "level": "default"} end) as $pick |
      (($blist | map(select(.name == $pick.block)) | .[0].entries // [])) as $entries |
      ([ $entries[] as $e |
         $e.path as $raw |
         ($raw | split(".")) as $p |
         ($p | .[] as $seg ireduce ($sub; .[$seg])) as $sv |
         ($p | .[] as $seg ireduce ($base; .[$seg])) as $bv |
         if ($sv == null and $bv == null) then
           "borrow: unknown path " + $raw + " (in neither base.yaml nor the provider cache)"
         else "" end
       ] | map(select(. != ""))) as $warnings |
      ($entries[] as $e ireduce ({};
         $e.path as $raw | ($raw | split(".")) as $p |
         ($p | .[] as $seg ireduce ($sub; .[$seg])) as $sv |
         ($p | .[] as $seg ireduce ($base; .[$seg])) as $bv |
         if $sv == null then .
         elif (($sv | type) == "!!seq") and (($sv | length) == 0) then .
         elif (($sv | type) == "!!map") and (($sv | length) == 0) then .
         elif $e.mode == "replace" then setpath($p; $sv)
         elif ($e.mode == "union") and (($sv | type) == "!!seq") then
           setpath($p; (($sv + ($bv // [])) | unique))
         elif ($e.mode == "union") and (($sv | type) == "!!map") then
           setpath($p; (($bv // {}) + $sv))
         elif $e.mode == "union" then setpath($p; $sv)
         else error("borrow: unknown mode " + ($e.mode | to_string)) end
      )) as $overlay |
      {"errors": [], "warnings": $warnings, "level": $pick.level, "overlay": $overlay}
    end
'

# _mi_borrow_eval BASE SUB SPEC PROVIDER KNOWN — evaluate the one yq program
# once; prints the structured result JSON to stdout. yq's own failures (e.g.
# malformed YAML) go to stderr and return 1.
function _mi_borrow_eval() {
    local base=$1 sub=$2 spec=$3 provider=$4 known=$5
    MI_BORROW_BASE="$base" MI_BORROW_SUB="$sub" \
        MI_BORROW_PROVIDER="$provider" MI_BORROW_KNOWN="$known" \
        yq -o=json -I=0 "$_MI_BORROW_YQ" "$spec"
}

# _mi_borrow_field RESULT EXPR — read one field out of a structured result.
function _mi_borrow_field() {
    printf '%s' "$1" | yq -r "$2"
}

# _mi_borrow_diagnostics RESULT — print errors (return 1) and warnings (return
# 0) from a structured result to stderr. Errors suppress warnings because the
# program returns none alongside an error.
function _mi_borrow_diagnostics() {
    local result=$1 errs warns
    errs=$(_mi_borrow_field "$result" '.errors[]')
    if [[ -n "$errs" ]]; then
        printf '%s\n' "$errs" >&2
        return 1
    fi
    warns=$(_mi_borrow_field "$result" '.warnings[]')
    if [[ -n "$warns" ]]; then
        printf '%s\n' "$warns" >&2
    fi
    return 0
}

# mi_borrow validate SPEC KNOWN_NAMES
function _mi_borrow_validate() {
    local spec=${1:-} known=${2:-} result
    if [[ $# -ne 2 ]]; then
        printf 'borrow: usage: mi_borrow validate SPEC KNOWN_NAMES\n' >&2
        return 1
    fi
    result=$(_mi_borrow_eval "" "" "$spec" "" "$known") || return 1
    _mi_borrow_diagnostics "$result" || return 1
    return 0
}

# mi_borrow plan BASE SUB SPEC PROVIDER KNOWN_NAMES OUT
function _mi_borrow_plan() {
    local base=${1:-} sub=${2:-} spec=${3:-} provider=${4:-} known=${5:-} out=${6:-} result level
    if [[ $# -ne 6 ]]; then
        printf 'borrow: usage: mi_borrow plan BASE SUB SPEC PROVIDER KNOWN_NAMES OUT\n' >&2
        return 1
    fi
    result=$(_mi_borrow_eval "$base" "$sub" "$spec" "$provider" "$known") || return 1
    _mi_borrow_diagnostics "$result" || return 1
    level=$(_mi_borrow_field "$result" '.level')
    printf '%s' "$result" | yq -o=yaml '.overlay' >"$out" || return 1
    printf '%s\n' "$level"
    return 0
}

# mi_borrow ACTION ... — the one interface callers and tests cross.
function mi_borrow() {
    local action=${1:-}
    if [[ $# -gt 0 ]]; then shift; fi
    case "$action" in
        validate) _mi_borrow_validate "$@" ;;
        plan) _mi_borrow_plan "$@" ;;
        *)
            printf 'borrow: unknown action %s\n' "${action:-<missing>}" >&2
            return 1
            ;;
    esac
}
