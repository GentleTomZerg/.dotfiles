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
# shellcheck disable=SC2016  # yq expressions are single-quoted deliberately: $base etc. are yq variables

_MI_TAKE_HEAD='
    load(strenv(MI_TAKE_BASE)) as $base |
    load(strenv(MI_TAKE_SUB)) as $sub |
    (.take // []) as $spec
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
         if (\$raw | length) == 0 then \"take: an entry has no path\"
         elif (\$e.mode != \"replace\" and \$e.mode != \"union\") then
             \"take: unknown mode \" + (\$e.mode // \"<missing>\" | to_string) + \" for path \" + \$raw
         else \"\" end]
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
