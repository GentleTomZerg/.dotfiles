#!/bin/bash
# mio.sh — sourced from ~/.zshrc, defines the `mio` function.
#
#   echo 'source $HOME/stow/mihomo/mio.sh' >> ~/.zshrc
#
# This file must be *sourced*, not executed: `mio env on` exports into your
# shell, which no child process can do. That is also why the old helper lived in
# ~/.zshrc; the difference is that everything else moved into lib/.
#
# The project root is a literal default, not a guess: $HOME/stow exists on every
# machine this is deployed to, so there is no $0 / ${(%):-%x} / readlink -f dance.
# Pre-setting MIHOMO_PROJECT (tests do) still wins. Everything in lib/ stays
# dual-shell (no arrays, never `read -r path` — zsh ties `path` to $PATH); this
# file adds no shell-specific syntax of its own, so bash can source it too.

MIHOMO_PROJECT="${MIHOMO_PROJECT:-$HOME/stow/mihomo}"

if [[ ! -d "$MIHOMO_PROJECT/lib" ]]; then
    printf 'mio: no lib/ under %s - is the repo still at ~/stow/mihomo?\n' "$MIHOMO_PROJECT" >&2
    return 1
fi

source "$MIHOMO_PROJECT/lib/common.sh"
source "$MIHOMO_PROJECT/lib/borrow.sh"
source "$MIHOMO_PROJECT/lib/build.sh"
source "$MIHOMO_PROJECT/lib/proxy.sh"

# mio <verb> [args]
function mio() {
    local verb=${1:-help}
    if [[ $# -gt 0 ]]; then shift; fi

    case "$verb" in
        start) mi_start ;;
        stop) mi_stop ;;
        restart) mi_restart ;;
        status) mi_status ;;
        build) mi_build "$@" ;;
        switch) _mio_switch "$@" ;;
        env) mi_env "$@" ;;
        help | --help | -h) mi_help ;;
        *)
            mi_warn "unknown verb '$verb'"
            mi_help >&2
            return 2
            ;;
    esac
}

# switch rebuilds its own config; only then does restarting make sense, and only
# if mihomo is actually up. Keeping the restart here leaves mi_switch free of
# process control (and therefore testable without one).
# The restart is told not to rebuild: mi_switch has already written the config
# for $1, and building it a second time only repeats work and the mv prompts.
function _mio_switch() {
    mi_switch "$@" || return 1
    if [[ $# -eq 0 ]]; then
        return 0
    fi
    if mi_running; then
        mi_info "restarting with provider $1"
        mi_restart --no-build || return 1
    fi
}

# Kept so muscle memory keeps working; they are exactly `mio env on|off`.
function setproxy() { mi_env on; }
function unsetproxy() { mi_env off; }
