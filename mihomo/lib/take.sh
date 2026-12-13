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
# stands. An absent or empty value is a no-op, never an error; a path that
# exists in neither document, or an unknown mode, is.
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

# mi_take_validate BASE SUB TAKE
# 0 when every entry names a known mode and a path that exists in BASE or SUB.
# On failure: one line per problem on stderr, 1.
# The length guard is not decorative: yq runs `[] | .[] as $e | body` once with
# $e = null (jq runs it zero times), which would turn an empty spec into
# "an entry has no path".
function mi_take_validate() {
    local base=$1 sub=$2 take=$3 errs
    if ! errs=$(MI_TAKE_BASE="$base" MI_TAKE_SUB="$sub" yq eval "
        $_MI_TAKE_HEAD |
        if (\$spec | length) == 0 then \"\"
        else
        [\$spec[] as \$e |
         $_MI_TAKE_ENTRY |
         if (\$raw | length) == 0 then \"take: an entry has no path\"
         elif (\$e.mode != \"replace\" and \$e.mode != \"union\") then
             \"take: unknown mode \" + (\$e.mode // \"<missing>\" | to_string) + \" for path \" + \$raw
         elif (\$sv == null and \$bv == null) then
             \"take: unknown path \" + \$raw + \" (in neither base.yaml nor the provider cache)\"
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
