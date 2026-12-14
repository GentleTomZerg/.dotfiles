#!/bin/bash
# lib/take.sh — the `take:` engine.
#
# Reads a take spec (config/take.yaml), a base document and one provider cache,
# and prints the overlay document that build.sh merges last.
#
#   take:
#     - path: dns.nameserver     # dotted; each segment is a literal key, so
#       mode: union              #   dns.fake-ip-filter is not arithmetic
#
# Modes, and nothing else:
#   union   lists concatenate (subscription entries first, then base's, deduped,
#           first occurrence wins) and maps shallow-merge with the subscription
#           winning per key; scalars behave as replace.
#   replace the subscription's value wholesale.
#
# There is no `keep`: base.yaml is already the fallback, because a path the
# subscription does not supply is omitted from the overlay and base's value
# stands. An absent or empty value is a no-op, never an error. A path that
# exists in neither document is a warning on every build — provider data drifts,
# and the subscription's schema is not ours to gate a launch on — but an unknown
# or missing mode is still a hard failure.
#
# Expected values in tests/take.bats are hand-computed from SPEC.md §3.3.

# Both programs bind $base, $sub and $spec identically; each entry then resolves
# to $raw (dotted path), $p (segments), $sv (subscription value) and $bv (base
# value). Shared, so validation and lifting can never disagree about a path.
#
# The spec has two levels:
#
#   take:            the default take — applied to every provider
#   per-provider:    a provider take — applied on top of it, for one provider
#
# MI_TAKE_PROVIDER names the provider being lifted; unset means "no provider
# take", so every existing call site and test sees the default take unchanged.
#
# Additive, and that is the whole rule: an entry in the provider take whose
# `path` the default take already has REPLACES it (mode included, keeping its
# position); a path the default take does not have is APPENDED. So every path
# appears once, and the provider take can add but never remove — which is why
# the default take may only hold paths every provider can take.
# shellcheck disable=SC2016  # yq expressions are single-quoted deliberately: $base etc. are yq variables

_MI_TAKE_HEAD='
    load(strenv(MI_TAKE_BASE)) as $base |
    load(strenv(MI_TAKE_SUB)) as $sub |
    . as $all |
    ($all.take // []) as $default |
    (($all."per-provider" // {})[strenv(MI_TAKE_PROVIDER)] // []) as $over |
    ([ ($default[] as $d | (($over | map(select(.path == $d.path))
                             | if length > 0 then .[-1] else null end) // $d)),
       ($over[] | . as $o | select(($default | any_c(.path == $o.path)) | not)) ]
     # yq runs a `.[]` generator once with null when the array is empty (jq runs
     # it zero times), so an empty level would contribute a phantom null entry.
     | map(select(. != null))) as $spec
'

# Structural rules for one entry: a non-empty `path`, and a known `mode`. Shared
# by the per-provider validator and the whole-spec one, so the two can never
# disagree about what a malformed entry is. Binds $e, $raw and $where.
_MI_TAKE_STRUCT='
    if ($raw | length) == 0 then "take: an entry has no path" + $where
    elif ($e.mode != "replace" and $e.mode != "union") then
        "take: unknown mode " + ($e.mode // "<missing>" | to_string) + " for path " + $raw + $where
    else "" end
'
_MI_TAKE_ENTRY='
    ($e.path // "") as $raw |
    ($raw | split(".")) as $p |
    ($p | .[] as $seg ireduce ($sub; .[$seg])) as $sv |
    ($p | .[] as $seg ireduce ($base; .[$seg])) as $bv
'

# mi_take_warnings BASE SUB TAKE
# One line per entry whose path exists in neither document, so a build says out
# loud that it lifted nothing for it. Provider data drifts and its schema is not
# ours to gate a launch on, so this never fails the build.
function mi_take_warnings() {
    local base=$1 sub=$2 take=$3
    MI_TAKE_BASE="$base" MI_TAKE_SUB="$sub" yq eval "
        $_MI_TAKE_HEAD |
        [\$spec[] as \$e |
         $_MI_TAKE_ENTRY |
         if (\$raw | length) > 0 and (\$e.mode == \"replace\" or \$e.mode == \"union\")
            and (\$sv == null and \$bv == null)
         then \"take: unknown path \" + \$raw + \" (in neither base.yaml nor the provider cache)\"
         else \"\" end]
        | map(select(. != \"\")) | .[]
    " "$take"
}

# mi_take_validate_spec TAKE
# The whole spec — the default take and every `per-provider:` block, whether or
# not that provider is active. A malformed entry in a block you are not using is
# still our mistake, and would otherwise stay invisible until `mio switch`.
# An empty block lifts nothing extra, which is never what the writer meant, so it
# warns. One line per problem on stderr; 0 when the spec is well-formed.
#
# The one rule that is not here is "this block names a provider", because that
# needs user/providers.yaml and this module deliberately knows nothing about it:
# `mi_build` checks it before calling. A future lint that wants the whole set of
# rules has to pass the provider names in.
function mi_take_validate_spec() {
    local take=$1 warns errs
    if ! warns=$(yq eval '
        (."per-provider" // {}) | to_entries[] |
        select((.value // []) | length == 0) |
        "take: per-provider block for " + .key + " is empty; it lifts nothing extra"
    ' "$take" 2>&1); then
        printf '%s\n' "$warns" >&2
        return 1
    fi
    if [[ -n "$warns" ]]; then
        printf '%s\n' "$warns" >&2
    fi

    if ! errs=$(yq eval "
        . as \$all |
        [ ( (\$all.take // [])[] | {\"block\": \"\", \"e\": .}),
          ((\$all.\"per-provider\" // {}) | to_entries[] | .key as \$n | (.value // [])[]
           | {\"block\": (\" (per-provider \" + \$n + \")\"), \"e\": .}) ] as \$rows |
        [ \$rows[] | select(.e != null)
          | .e as \$e | (\$e.path // \"\") as \$raw | .block as \$where
          | $_MI_TAKE_STRUCT
          | select(. != \"\") ] as \$errs |
        # A path listed twice in one block would break the every-path-appears-
        # once rule, and last-wins is a silent way to mean something else.
        [ \$rows[] | select(.e != null) | {\"block\": .block, \"path\": (.e.path // \"\")}
          | select(.path != \"\") ] as \$seen |
        [ \$seen | group_by(.block + \"|\" + .path) | .[] | select(length > 1) | .[0]
          | \"take: duplicate path \" + .path + \" in the same block\" + .block ] as \$dups |
        (\$errs + \$dups) as \$all_errs
        | if (\$all_errs | length) > 0 then error(\$all_errs | join(\"\n\")) else \"\" end
    " "$take" 2>&1); then
        printf '%s\n' "$errs" | sed 's/^Error: //' >&2
        return 1
    fi
    return 0
}

# mi_take_validate BASE SUB TAKE
# 0 when every entry names a known mode; paths that exist in neither document are
# reported by mi_take_warnings and are not an error. An entry with no path, an
# unknown mode or a missing mode is: one line per problem on stderr, 1.
# The length guard is not decorative: yq runs `[] | .[] as $e | body` once with
# $e = null (jq runs it zero times), which would turn an empty spec into
# "an entry has no path".
function mi_take_validate() {
    local base=$1 sub=$2 take=$3 errs warns
    warns=$(mi_take_warnings "$base" "$sub" "$take" 2>&1) || {
        printf '%s\n' "$warns" >&2
        return 1
    }
    if [[ -n "$warns" ]]; then
        printf '%s\n' "$warns" >&2
    fi

    if ! errs=$(MI_TAKE_BASE="$base" MI_TAKE_SUB="$sub" yq eval "
        $_MI_TAKE_HEAD |
        if (\$spec | length) == 0 then \"\"
        else
        [\$spec[] as \$e |
         $_MI_TAKE_ENTRY |
         \"\" as \$where |
         $_MI_TAKE_STRUCT]
        | map(select(. != \"\")) as \$errs
        | if (\$errs | length) > 0 then error(\$errs | join(\"\n\")) else \"\" end
        end
    " "$take" 2>&1); then
        printf '%s\n' "$errs" | sed 's/^Error: //' >&2
        return 1
    fi
    return 0
}

# mi_take_overlay BASE SUB TAKE
# Prints the overlay document (possibly `{}`).
function mi_take_overlay() {
    local base=$1 sub=$2 take=$3
    MI_TAKE_BASE="$base" MI_TAKE_SUB="$sub" yq eval "
        $_MI_TAKE_HEAD |
        if (\$spec | length) == 0 then {}
        else
        \$spec[] as \$e ireduce ({};
            $_MI_TAKE_ENTRY |
            if \$sv == null then .
            elif ((\$sv | type) == \"!!seq\") and ((\$sv | length) == 0) then .
            elif ((\$sv | type) == \"!!map\") and ((\$sv | length) == 0) then .
            elif \$e.mode == \"replace\" then setpath(\$p; \$sv)
            elif (\$e.mode == \"union\") and ((\$sv | type) == \"!!seq\") then
                setpath(\$p; ((\$sv + (\$bv // [])) | unique))
            elif (\$e.mode == \"union\") and ((\$sv | type) == \"!!map\") then
                setpath(\$p; ((\$bv // {}) + \$sv))
            elif \$e.mode == \"union\" then setpath(\$p; \$sv)
            else error(\"take: unknown mode \" + (\$e.mode | to_string)) end
        )
        end
    " "$take"
}
