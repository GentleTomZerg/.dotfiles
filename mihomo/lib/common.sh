#!/bin/bash
# lib/common.sh — paths, defaults and the three message helpers.
#
# Sourced by mio.sh (and by bats, which points every path at a fixture). Every
# variable is overridable from the environment so a test can relocate the whole
# tree without touching $HOME.
#
# Ownership (SPEC.md §3.1):
#   MIHOMO_PROJECT  the git checkout — code and committed config
#   MIHOMO_HOME     mihomo's own home — cache.db, proxy_providers/, rules/, ui/
#   MIHOMO_STATE    ours — the built config, which contains the subscription token

MIHOMO_PROJECT="${MIHOMO_PROJECT:-$HOME/stow/mihomo}"
MIHOMO_HOME="${MIHOMO_HOME:-$HOME/.config/mihomo}"
MIHOMO_STATE="${MIHOMO_STATE:-${XDG_STATE_HOME:-$HOME/.local/state}/mihomo}"

MIHOMO_BASE="${MIHOMO_BASE:-$MIHOMO_PROJECT/config/base.yaml}"
MIHOMO_BORROW="${MIHOMO_BORROW:-$MIHOMO_PROJECT/config/borrow.yaml}"
MIHOMO_BORROW_SEED="${MIHOMO_BORROW_SEED:-$MIHOMO_PROJECT/config/borrow.yaml.example}"
MIHOMO_PROVIDERS="${MIHOMO_PROVIDERS:-$MIHOMO_PROJECT/user/providers.yaml}"
MIHOMO_PROVIDERS_SEED="${MIHOMO_PROVIDERS_SEED:-$MIHOMO_PROJECT/config/providers.example.yaml}"
MIHOMO_RUNTIME="${MIHOMO_RUNTIME:-$MIHOMO_STATE/runtime.yaml}"

# The binary and the probe URLs. MIHOMO_BIN is a seam: tests point it at a stub.
MIHOMO_BIN="${MIHOMO_BIN:-mihomo}"
MIHOMO_PROXY_URL="${MIHOMO_PROXY_URL:-http://127.0.0.1:7890}"
MIHOMO_CONTROLLER_URL="${MIHOMO_CONTROLLER_URL:-http://127.0.0.1:9090}"
MIHOMO_DNS_VIRTUAL_IP="${MIHOMO_DNS_VIRTUAL_IP:-198.18.0.2}"

# Empty means "detect the primary network service"; set it to override.
MIHOMO_NETWORK_SERVICE="${MIHOMO_NETWORK_SERVICE:-}"

# The probe that decides whether the proxy actually works.
MIHOMO_PROBE_URL="${MIHOMO_PROBE_URL:-https://www.youtube.com}"

function mi_info() { printf '%s\n' "$*"; }
function mi_warn() { printf 'mio: %s\n' "$*" >&2; }

function mi_is_macos() {
    [[ "$(uname -s)" == "Darwin" ]]
}
