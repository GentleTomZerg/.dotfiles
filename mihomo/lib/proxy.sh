#!/bin/bash
# lib/proxy.sh — the verbs that touch the running process.
#
# Everything privileged lives here and nowhere else, which is what lets
# lib/build.sh stay a pure function of its inputs. `mi_running` is the single
# probe of process state: tests substitute it instead of spawning mihomo.
#
# Per SPEC.md §7, mihomo's stdout stays discarded for now; success is proved by
# the reachability probe in mi_status, not by a log.

function mi_running() {
    pgrep -x mihomo >/dev/null 2>&1
}

function mi_require_sudo() {
    if ! sudo -v 2>/dev/null; then
        mi_warn "sudo authentication failed"
        return 1
    fi
    return 0
}

# The network service macOS resolves through, e.g. "Wi-Fi". Detection beats a
# hardcoded name (SPEC.md §4); the answer is recorded so stop() resets the same
# service even if the default route moved to another one meanwhile.
function mi_detect_network_service() {
    local iface port
    iface=$(route -n get default 2>/dev/null | awk '/interface:/{print $2; exit}')
    [[ -n "$iface" ]] || return 1

    port=$(networksetup -listallhardwareports 2>/dev/null | awk -v dev="$iface" '
        /^Hardware Port: / { name = substr($0, 16) }
        /^Device: /       { if ($2 == dev) { print name; exit } }')
    [[ -n "$port" ]] || return 1

    networksetup -getinfo "$port" >/dev/null 2>&1 || return 1
    printf '%s\n' "$port"
}

function mi_network_service_record_file() {
    printf '%s\n' "$MIHOMO_STATE/network-service"
}

# mi_network_service start|stop
#   start: detect now (the route may have changed) and record it.
#   stop:  use what start recorded, so a Wi-Fi→Ethernet switch cannot leave the
#          old service pointing at a DNS server that no longer exists.
function mi_network_service() {
    local mode=${1:-start} file
    file=$(mi_network_service_record_file)

    if [[ -n "$MIHOMO_NETWORK_SERVICE" ]]; then
        printf '%s\n' "$MIHOMO_NETWORK_SERVICE"
        return 0
    fi

    if [[ "$mode" == "stop" && -f "$file" ]]; then
        cat "$file"
        return 0
    fi

    local detected
    if ! detected=$(mi_detect_network_service); then
        mi_warn "could not detect the primary network service; set MIHOMO_NETWORK_SERVICE"
        return 1
    fi

    mkdir -p "$MIHOMO_STATE"
    printf '%s\n' "$detected" >"$file"
    printf '%s\n' "$detected"
}

# mi_status — the check battery. 0 only when every check passes.
function mi_status() {
    local failures=0 active cache

    # 0. Which subscription is behind this config, and how old its cache is.
    active=$(mi_active_line)
    if [[ -n "$active" ]]; then
        cache=$(mi_provider_cache "${active%% *}")
        mi_info "status: ok - provider ${active} (cache $(mi_cache_age "$cache"))"
    fi

    # 1. Controller (readiness). curl waits out a port that is not open yet;
    # pgrep only names the failure once curl gives up, so it cannot race the launch.
    if ! curl -fs --retry 10 --retry-delay 1 --retry-connrefused \
        -o /dev/null "$MIHOMO_CONTROLLER_URL/version" 2>/dev/null; then
        if mi_running; then
            mi_info "status: FAIL - API controller not responding on $MIHOMO_CONTROLLER_URL"
        else
            mi_info "status: FAIL - mihomo is not running"
        fi
        return 1
    fi
    mi_info "status: ok - mihomo running, API controller up"

    # 2. A blocked site must be reachable through the mixed port. This is the
    # check that proves the proxy works; nothing else does.
    if ! curl -fs --retry 10 --retry-delay 1 --retry-all-errors \
        -o /dev/null -x "$MIHOMO_PROXY_URL" "$MIHOMO_PROBE_URL" 2>/dev/null; then
        mi_info "status: FAIL - $MIHOMO_PROBE_URL not reachable through $MIHOMO_PROXY_URL"
        failures=$((failures + 1))
    else
        mi_info "status: ok - proxy forwards to the open internet"
    fi

    # 3. Dashboard (external-ui, downloaded on first start via external-ui-url).
    if ! curl -fsS -o /dev/null "$MIHOMO_CONTROLLER_URL/ui/" 2>/dev/null; then
        mi_info "status: FAIL - dashboard not served at $MIHOMO_CONTROLLER_URL/ui/"
        failures=$((failures + 1))
    else
        mi_info "status: ok - dashboard served"
    fi

    # 4. macOS only: the system resolver points at mihomo's virtual IP.
    if mi_is_macos; then
        if scutil --dns 2>/dev/null | grep -q "$MIHOMO_DNS_VIRTUAL_IP"; then
            mi_info "status: ok - system DNS routed to mihomo"
        else
            mi_info "status: FAIL - system DNS not pointed at $MIHOMO_DNS_VIRTUAL_IP"
            failures=$((failures + 1))
        fi
    fi

    if ((failures > 0)); then
        mi_info "status: $failures check(s) failed"
        return 1
    fi
    mi_info "status: all checks passed"
    return 0
}

function mi_start() {
    local build=1
    if [[ "${1:-}" == "--no-build" ]]; then
        build=0
    fi

    if mi_running; then
        mi_warn "mihomo has already started"
        return 1
    fi

    # --no-build is for `mio switch NAME`, which already built the very config
    # this would rebuild; without it every switch built twice (two `mihomo -t`
    # runs, two writes of $MIHOMO_RUNTIME, and a second set of mv prompts).
    if (( build )); then
        mi_build || return 1
    fi
    mi_require_sudo || return 1

    if mi_is_macos; then
        local svc
        if svc=$(mi_network_service start); then
            sudo networksetup -setdnsservers "$svc" "$MIHOMO_DNS_VIRTUAL_IP" ||
                mi_warn "could not point $svc at $MIHOMO_DNS_VIRTUAL_IP"
        fi
    fi

    # -d sets Home Dir to MIHOMO_HOME: relative provider `path:`, cache.db and
    # external-ui all live under it.
    sudo -b "$MIHOMO_BIN" -d "$MIHOMO_HOME" -f "$MIHOMO_RUNTIME" >/dev/null 2>&1 &
    mi_info "started with config: $MIHOMO_RUNTIME"

    if ! mi_status; then
        mi_warn "started but not fully working - see the status lines above"
        return 1
    fi

    mi_info "mihomo fully working"
    return 0
}

function mi_stop() {
    if ! mi_running; then
        mi_warn "mihomo is not running"
        return 1
    fi

    sudo kill "$(sudo pgrep -x mihomo)" || return 1

    if mi_is_macos; then
        local svc
        if svc=$(mi_network_service stop); then
            sudo networksetup -setdnsservers "$svc" Empty
        fi
        command rm -f "$(mi_network_service_record_file)"
    fi
    mi_info "mihomo stopped"
}

function mi_restart() {
    if mi_running; then
        mi_stop || return 1
    fi
    mi_start "$@"
}

# mi_env on|off|(bare)
#   on/off  set or unset the proxy variables in the CURRENT shell — impossible
#           from a child process, which is why this file is sourced.
#   bare    print the export lines, for scripts and shells that are not zsh.
function mi_env() {
    case "${1:-}" in
        on)
            export http_proxy="$MIHOMO_PROXY_URL"
            export https_proxy="$MIHOMO_PROXY_URL"
            export ftp_proxy="$MIHOMO_PROXY_URL"
            export all_proxy="$MIHOMO_PROXY_URL"
            export HTTP_PROXY="$MIHOMO_PROXY_URL"
            export HTTPS_PROXY="$MIHOMO_PROXY_URL"
            export FTP_PROXY="$MIHOMO_PROXY_URL"
            export ALL_PROXY="$MIHOMO_PROXY_URL"
            mi_info "proxy env set to $MIHOMO_PROXY_URL (this shell only)"
            ;;
        off)
            unset http_proxy https_proxy ftp_proxy all_proxy
            unset HTTP_PROXY HTTPS_PROXY FTP_PROXY ALL_PROXY
            mi_info "proxy env unset (this shell only)"
            ;;
        *)
            printf 'export http_proxy=%s\n' "$MIHOMO_PROXY_URL"
            printf 'export https_proxy=%s\n' "$MIHOMO_PROXY_URL"
            printf 'export ftp_proxy=%s\n' "$MIHOMO_PROXY_URL"
            printf 'export all_proxy=%s\n' "$MIHOMO_PROXY_URL"
            printf 'export HTTP_PROXY=%s\n' "$MIHOMO_PROXY_URL"
            printf 'export HTTPS_PROXY=%s\n' "$MIHOMO_PROXY_URL"
            printf 'export FTP_PROXY=%s\n' "$MIHOMO_PROXY_URL"
            printf 'export ALL_PROXY=%s\n' "$MIHOMO_PROXY_URL"
            ;;
    esac
}

function mi_help() {
    local active
    active=$(mi_active_line 2>/dev/null)
    cat <<EOF
mio - mihomo proxy control

  mio start              build, then start; 0 only when every check passes
  mio stop               stop mihomo, reset the macOS DNS entry
  mio restart            stop + start
  mio status             re-check a live proxy (provider, controller, probe, dashboard, DNS)
  mio build [PROVIDER]   merge + lift + validate; no sudo, no launch
  mio switch             list providers, cache age, active one starred
  mio switch NAME        make NAME the active provider, rebuild, restart if running
  mio env on|off         set/unset proxy variables in THIS shell only
  mio env                print the export lines (for scripts)
  mio help               this text

provider: ${active:-(none)}
config:   $MIHOMO_RUNTIME
EOF
}
