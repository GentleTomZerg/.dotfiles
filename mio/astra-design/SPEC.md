# Mio Go CLI specification

**Approved design · pending implementation.** For the working shell version, see
[the current README](../../mihomo/README.md) and [shell specification](../../mihomo/SPEC.md).

Mio builds a runtime for one provider, controls one owned mihomo process and
checks whether traffic can pass through it. It runs on macOS and Linux, exits
after each command and leaves subscription refresh to mihomo. The Go CLI
replaces the shell command surface without compatibility aliases.

| Reader task | Reference |
| --- | --- |
| Configure a provider or understand a merge | [Configuration](configuration.md) |
| Implement a command or choose an interface | [Architecture](architecture.md) |
| Diagnose activation, DNS or rollback | [Lifecycle](lifecycle.md) |
| Build, test or migrate a machine | [Migration](migration.md) |
| Revisit the scope of the rewrite | [ADR 0002](../../docs/adr/0002-mio-go-rewrite.md) |

## First use after installation

```sh
mio init
# Edit providers.yaml in the configuration directory.
mio config validate --provider work
mio provider switch work
mio start
mio status
```

Offline validation can report a missing required import on a fresh machine.
In that case run the switch to prepare the cache, then repeat validation.
Switching while stopped leaves the proxy stopped. After editing the base,
inspect adjustments with `mio config explain` and apply them with `mio reload`.

## Command contract

Global options include `--config-dir DIR`, `--verbose` and `--help`. Bare
`mio` prints help without requiring initialized files. Unknown flags, extra
arguments and invalid combinations produce usage errors.

| Command | Observable result |
| --- | --- |
| `init [--print]` | Seed missing files from embedded examples, preserving existing files. Print mode displays examples without writing or reading private values. |
| `provider list` | Show names, selection, deployment and cache age or absence. |
| `provider current` | Show the choice for the next ordinary start and identify any different running provider. |
| `provider show NAME` | Describe type, cache and import policy with credentials redacted. |
| `provider switch NAME` | Prepare and validate one provider. Commit only after successful activation when running. Only this command changes persisted selection. |
| `config build [--provider NAME] [--output FILE]` | Build offline. Report a summary by default. Write secret-bearing YAML only to an explicit private file outside managed generations. |
| `config validate [--provider NAME]` | Check inputs, rules and assembled structure offline. Describe the checks performed. Activation also requires upstream validation. |
| `config explain [--provider NAME]` | Show cache provenance, modes, changes, skips, conflicts and required failures without printing values. |
| `start [--provider NAME]` | Ensure the requested deployment is running and healthy. A temporary provider leaves selection intact. |
| `stop` | Stop only the owned process, restore managed DNS and reconcile leftover state even if the process already exited. |
| `restart [--provider NAME]` | Prepare first, then replace the owned process. Start if stopped. |
| `reload` | Rebuild for the running provider and apply to the live process. Fail if stopped or a restart is required. |
| `status` | Report live identity, provider, generation, uptime, checks, warnings and recovery needs. |
| `doctor` | Inspect binary availability, paths, permissions, policy, cache, conflicts, interrupted operations and DNS ownership without fetching, elevating or repairing. |
| `recover` | Reconcile an interrupted operation using recorded evidence. Report unresolved ownership or recovery failures. |
| `logs [--follow] [--lines N]` | Read bounded runtime logs. Follow waits for more entries until interrupted. |
| `shell init bash\|zsh` | Emit shell integration for the named shell. |
| `env [on\|off]` | Emit safely quoted export or unset statements. Bare `env` emits exports. The installed wrapper applies on/off in the caller. |
| `version` | Print the mio build version without loading configuration. |

### Temporary selection

```sh
mio provider switch work
mio start --provider travel
mio reload                   # travel
mio provider current         # work selected, travel running
mio stop
mio start                    # work
```

An ordinary start against a healthy running process is a no-op. An explicit
different provider on an already running process returns a conflict with a
suggestion to restart or switch. An unhealthy process must be reported.
An ordinary restart resolves the next-start selection. Reload follows the
running deployment. See [provider resolution](configuration.md#provider-resolution).

### Shell integration

```sh
eval "$(mio shell init zsh)"   # use bash for Bash
mio env on
mio env off
```

The wrapper intercepts only the two environment mutations. Use `command mio`
to delegate everything else. Apply only successful output from the executable.
Set or unset both cases of `http_proxy`, `https_proxy`, `ftp_proxy` and
`all_proxy` using the effective local proxy endpoint. Keep diagnostics on
stderr. No legacy aliases are installed.

## Results and automation

Inspection commands support `--json` on status, doctor, provider list/current/show
and config explain. Emit one JSON document on stdout even for a completed
unhealthy check. Keep human progress, errors and verbose diagnostics on stderr.
Use stable check identifiers so scripts can ignore presentation wording.

```json
{
  "running": true,
  "healthy": true,
  "selected_provider": "work",
  "deployed_provider": "travel",
  "generation": "0000042",
  "checks": [
    {"name": "proxy", "status": "pass"},
    {"name": "dashboard", "status": "warning"}
  ]
}
```

Exit 0 for success including warnings, 1 for operational failure including
stopped or unhealthy status, 2 for usage errors. A failed switch exits 1 even
when rollback succeeds. Include the failed step, the provider and the recovery
outcome. Exclude URLs carrying tokens, headers, controller secrets, raw
configuration and unfiltered subprocess output from diagnostics.

## Acceptance criteria

- A clean installation with multiple providers never chooses one by YAML order.
- A disconnected machine can build from valid local inputs. Config commands
  leave selection, generations, DNS, process and provider cache unchanged.
- Every runtime contains exactly one provider. No mio metadata reaches mihomo.
- A failed preparation leaves the previous instance serving traffic. Activation
  failure follows [recovery rules](lifecycle.md#recovery).
- A crash cannot silently turn a pending generation into a successful selection.
- Bash and Zsh can change their own environment without sourcing repository code.
- Required platform evidence and the cutover checklist live in [migration](migration.md).
