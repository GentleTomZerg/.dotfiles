#!/bin/sh
# Stub for `mihomo` in tests: validates nothing, records how it was called,
# exits 0. The real binary is never run — `mihomo -t` parses a whole config and
# would drag network-shaped assumptions into a unit test.
printf '%s\n' "$*" >>"${STUB_LOG:-/dev/null}"
exit 0
