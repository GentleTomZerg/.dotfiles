# Implementing and migrating mio

**Roadmap only.** The [shell README](../../mihomo/README.md) remains the operating
guide until cutover. Track completed work against the [Go contract](SPEC.md).
New Go code lives under `mio/`; the old shell implementation stays in `mihomo/`.
Run new-module commands from `mio/` and old shell commands from `mihomo/` unless
specified otherwise.

## Phase 0 — Verify external behavior

Run isolated experiments before committing to upstream-dependent adapters.
Use disposable homes, synthetic subscriptions and dedicated ports. Record
OS, mihomo version, fixture, command, observed exit status, files changed and
redacted results for each supported platform. All rows are pending.

| Experiment | Evidence required before relying on it |
| --- | --- |
| HTTP provider with a required User-Agent, redirects and known hosts/DNS fields | Inspect native cache after first load and refresh. Verify raw importable paths, owner, permissions and name resolution of relative paths. |
| Cold start with empty cache | Compare one-shot upstream validation and isolated temporary startup. Verify fetch timing, cleanup after timeout, no TUN or DNS writes and no interference with another instance. |
| Offline validation | Observe upstream validation with empty and warm homes and network denied. Record any attempted requests, downloads or writes. Keep offline commands on the pure path unless isolation is assured. |
| Reload compatibility | Change provider, DNS, TUN, controller and port separately. Verify loaded provider and live behavior, including rejected requests and ambiguous timeouts. Record supported changes per version. |
| Process ownership | Verify detached launch, exit detection, PID reuse, unrelated same-name processes, reload with changed runtime path and controller identity on both platforms. |
| Scoped elevation | Check sudo cancellation, child PID, user-readable cache, private state ownership and log capture. Test explicit and automatic DNS restoration on macOS. |

If upstream strips required fields, stop the affected activation and document
the limitation. Revisit the decision before introducing another downloader.
If no verified bootstrap method works, report cold-start support as blocked.
Never promote an unverified reload combination to supported status.

## Incremental implementation

Each phase should leave the old command usable. Keep `mihomo/engine/go.mod`
and the current `mihomo/bin/mio` helper intact during development. Build the
new CLI to a distinct output path (`mio/bin/mio-go`). No new code goes into
`mihomo/`. Invoke it by explicit path to bypass the shell function.
Run shell tests separately while the nested engine module exists.

| Phase | Deliverable | Exit criteria |
| --- | --- | --- |
| 1. Overlay | New module in `mio/` and pure path, rule, merge and report code | Table tests cover escapes, collisions, required values, malformed data, recursive merge, stable list equality and immutable inputs. |
| 2. Config | Typed preferences, native YAML, catalog and offline build | Golden tests preserve unknown native fields, strip x-mio, select one provider and prove no network access or secret output. |
| 3. CLI | Cobra tree, init, shell integration, inspection and JSON | Help works without files. Test exit codes, path precedence, redaction, repeated init and quoting in Bash and Zsh. |
| 4. State | Generations, locking, pending operations and DNS records | Use temporary directories and independent processes for lock contention. Inject crashes around each durable write. |
| 5. Subscriptions | Cache access and verified isolated bootstrap | Test missing, stale, unreadable and malformed input, custom headers, timeouts and preservation of an active deployment. |
| 6. Runtime | Owned process, controller, privilege and DNS adapters | Exercise the real binary on both OSes. Verify no foreign process is stopped, original DNS survives restart and external DNS changes are preserved. |
| 7. Workflows | Health checks, switching, reload, rollback and recovery | Fake adapters fail each step including rollback. Verify deadline, warning-only success, idempotence, selected versus deployed provider and recovery after interrupted stop. |
| 8. Release | Examples, Makefile, installation, docs and cutover | Complete the machine checklist below. Retire the old engine, shell helpers and obsolete tests only after replacement coverage passes. |

Use [architecture](architecture.md) for package boundaries. Port behavioral
cases from [Bats](../../mihomo/tests/) and [engine tests](../../mihomo/engine/). Preserve local
fixtures for regression testing. Replace tests of private shell functions
with Go tests of equivalent behavior. Use a stub process and local HTTP
server for repeatable integration tests. Reserve real TUN and DNS smoke tests
for isolated machines. Stubs cannot certify privileged behavior.

## Build and checks after the new module exists

Run from `mio/`:

```sh
go build -o ./bin/mio-go ./cmd/mio
go test ./...
go vet ./...
go test -race ./...
./bin/mio-go version
```

The output path is `mio/bin/mio-go`, distinct from the old `mihomo/bin/mio`.

Run race checks on supported builders. Provide thin `make build`, `make test`,
`make check` and `make install` targets. Keep direct Go commands usable.
Install with `go install ./cmd/mio` once ready. Ensure the Go install directory
is on PATH. Keep the installed binary distinct from the old local helper.

## Converting user configuration

1. Back up private files outside Git with owner-only permissions. Use a
   separate configuration and state directory for the trial. Keep the
   trial upstream home isolated until the old process is stopped.
2. Run the new `init`. Review the existing base, then copy or symlink the
   publishable base into the new configuration directory. Check ports,
   TUN, routing and resolver entries. Keep provider credentials separate.
3. Copy only the native `proxy-providers` blocks from the old private file.
   Remove `active`. Choose one provider explicitly. Preserve request headers,
   cache paths and other native settings. Do not commit the private copy.
4. Resolve each old named borrow rule or its default. Write the resulting
   policy explicitly under each provider's `x-mio.import`. Review changes
   using [the worked examples](configuration.md). No automatic migration edits.
5. Compare `config explain` and `config validate` per provider. If the cache is
   unavailable, distinguish expected optional skips from required failures.
   Use a controlled switch to prepare it before repeating the comparison.

| Previous behavior | Go conversion |
| --- | --- |
| `borrow.default` | Repeat chosen rules per provider. Omission imports nothing. |
| Named complete rule or YAML alias | Materialize the resolved paths. Empty policy can be omitted. |
| `replace` | Keep the mode. Review empty and null handling. |
| `union` on sequences | Use merge. Subscription entries precede local entries. |
| `union` on mappings | Review every conflict. New recursive merge preserves local values. |
| Scalar union | Choose replace explicitly if the remote scalar should win. |
| Long-form `to` | No direct equivalent. Redesign the rule or configure the destination locally. |
| Multiple active providers | Choose one. Review proxy groups and rules for references to removed providers. |
| `mio switch NAME` and `mio build` | Use `mio provider switch NAME` and offline `mio config build`. |
| Sourced `mio.sh` and aliases | Use generated shell integration. Keep personal aliases in dotfiles if desired. |

## Machine cutover and fallback

- [ ] Record original system DNS independently, including automatic mode.
      Stop the old proxy with the old shell function. Verify DNS afterward
      because the shell stop path can clear custom settings.
- [ ] Open a fresh shell without the old function. Confirm the installed Go
      binary, selected config directory and upstream home. Run `mio doctor`.
- [ ] Switch while stopped, start, inspect status and provider current.
      Confirm forwarding through an intended proxy route and controller access.
- [ ] Test a temporary provider, reload, switch, restart and repeated stop.
      Verify persistent selection and exact DNS restoration. Confirm a failed
      preparation leaves the current working instance untouched.
- [ ] Test isolated recovery and confirm no unexpected pending records or
      credentials in diagnostic output. Confirm state and logs are private.
- [ ] Replace the old source line with `eval "$(mio shell init zsh)"` or the
      Bash equivalent. Test env on/off in the caller. Update current README,
      repository links and operating instructions at release.

To revert, stop the new managed instance and check the recorded DNS settings.
Use doctor and recover if interrupted. Resolve uncertain ownership before
starting the old process. Restore the old shell initialization, private inputs
and original upstream home. Open a fresh shell and use the previous start
command. Keep recovery evidence until the old deployment is verified.
