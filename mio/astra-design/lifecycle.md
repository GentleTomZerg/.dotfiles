# Runtime lifecycle and recovery

[CLI contract](SPEC.md) · [Go boundaries](architecture.md) · [Platform probes](migration.md#phase-0--verify-external-behavior)

Mio manages one directly launched process. Mihomo owns provider downloads
and automatic refresh. No mio daemon watches the process or cache. A crash can
leave DNS or an activation pending until the next mutation or explicit recovery.

## Durable state

```text
~/.local/state/mio/
├── state.json
├── pending.json
├── dns.json
├── mio.lock
├── logs/
└── generations/
    ├── 0000041/runtime.yaml
    └── 0000042/runtime.yaml
```

Example committed state during a temporary start, with identity details
shown for illustration. Platform adapters must verify real process identity.

```json
{
  "version": 1,
  "selected_provider": "work",
  "deployment": {"provider": "travel", "generation": "0000042"},
  "previous_generation": "0000041",
  "instance": {"pid": 18274, "started_at": "2026-12-16T06:22:00Z"}
}
```

The deployment identifies a runtime file. Inspect the live process separately.
Retain deployment history on stop and clear the instance after confirmed exit.
A stopped switch commits a validated generation without starting a persistent
process. Rebuild on the next start so manual edits take effect.

Use private directories (0700) and files (0600). Never stage credentials under
the checkout. Allocate a unique generation, write and close it before validation,
then treat its runtime as immutable. Replace records via a same-directory
temporary file, flush and rename, syncing directory metadata where supported.
Retain the current and previous successful generations plus all references
from pending recovery. Collect obsolete candidates only after reconciliation.
Generations preserve YAML. A refreshed provider cache can still change the
behavior of an older runtime.

## Subscription preparation

| Condition | Offline build, explain or validate | Activation or switch |
| --- | --- | --- |
| Valid cache, fresh or stale | Read once and report age | Reuse immediately. Staleness is advisory. |
| No cache, optional imports | Report skipped rules | Prepare via mihomo before building. |
| No cache, required imports | Fail with field names | Prepare first, then require usable values. |
| No imports | No cache needed | Ordinary start may let mihomo fetch. Verify a switch target before touching a working deployment. |
| Missing local file | Report unavailable input | Fail with the expected location. |
| Invalid cache document | Report parse failure | Attempt isolated preparation for a remote source or fail before activation. |

A valid document missing an optional key differs from a missing document.
Use the [import rules](configuration.md#applying-a-rule) after preparation.
A failed required preparation aborts the switch even when other fields are optional.

Prefer a verified native one-shot operation. Otherwise run a temporary mihomo
instance with an isolated home, unique endpoints, no TUN or system DNS writes,
a bounded wait and guaranteed cleanup. Preserve native headers and download
settings. Never share the active controller or overwrite a working cache with
unverified data. Verify cache accessibility from the ordinary user. Fail clearly
if initialization needs unavailable network access or unsupported upstream
behavior. The mechanism remains subject to the phase 0 experiments.

Mihomo may refresh nodes independently of imported fields. Rebuild imports on
start, restart, reload and switch. No promise of continuous synchronization.
Expose observed cache age so the user can decide when to reload.

## Ownership and privileges

Acquire a nonblocking OS lock for each mutation. On contention report the
operation and PID when available, then fail. The kernel lock, independent of
stale file contents, determines ownership. Read-only commands may inspect
consistent committed state and report pending work.

Verify PID, launch identity, executable and evidence linking the process to the
managed instance before signaling it or using its controller. Recheck identity
after waiting. A reload can change the generation without changing launch
arguments. A name match, controller response or PID alone is insufficient.
Refuse to adopt an unrelated instance. Report conflicts without stopping it.

Run mio as the invoking user. Request elevation only for operations requiring
it, such as TUN launch, signaling a privileged child or macOS resolver changes.
Complete preparation first. Authenticate before disrupting the old process.
Use explicit executable paths and arguments. Keep user-owned state readable
after privileged work. Wait for verified exit before reusing ports.

## Activation protocol

1. Lock and reconcile pending work. Inspect the current instance. Resolve the
   requested provider, including temporary selection rules.
2. Ensure subscription availability, build a generation and run upstream
   validation against the candidate. Fail before disturbing the old process.
3. Record the old deployment, selection, whether it was running, the candidate,
   intended selection and operation in pending.json. Persist intent before
   each external change and update observed identity afterward.
4. For a stopped switch, commit without launching. Otherwise start, restart or
   reload as specified below. Capture and persist DNS ownership before applying
   a change. Wait for the local resolver to be usable before redirecting DNS.
5. Verify critical checks against the candidate. If successful, atomically
   replace state.json with deployment and selection together. Only switch
   changes the saved selection.
6. Clear pending.json after durable commit. Release the lock after cleanup.
   On failure after mutation use [recovery](#recovery).

| Request | Live process | Stopped |
| --- | --- | --- |
| Start | Verify existing health, report explicit provider conflict | Prepare and launch |
| Restart | Prepare, stop, wait, launch | Start |
| Switch | Reload only for verified compatible changes, otherwise planned restart | Prepare and commit selection |
| Reload | Rebuild running provider and apply through verified controller | Return operational error |
| Stop | Record intent, stop, wait, restore DNS | Reconcile DNS, then succeed if clean |

A rejected controller request never triggers a blind restart. Inspect actual
state after timeouts or ambiguous replies. Explicit reload reports the need
for restart when live application is unsupported. Until reload is proven for a
given change, switching uses planned restart. Stop and repeated start succeed
only when their intended state is established.

## Health policy

Use one 20-second startup deadline including retries. Wait for controller
readiness when configured, then provider readiness. Run independent checks
concurrently. Bound each proxy request to five seconds or the remaining
deadline, whichever is shorter. Retry transient failures within the shared
budget. Use a shorter bounded wait for manual status. Cancel redundant probes
after a success. Never log tokens or controller headers.

| Observation | Effect |
| --- | --- |
| Owned process missing, controller configured but unavailable, selected provider unloaded | Critical |
| All configured probes fail through the intended proxy endpoint | Critical |
| Managed macOS DNS does not match the recorded service and server | Critical |
| Dashboard unavailable or provider cache stale | Warning |
| Optional field absent or check inapplicable on this OS | Informational |

A probe success demonstrates forwarding for that request. Choose destinations
with known routing. Verify the candidate provider actually loaded independently
of the HTTP probe. Startup succeeds with warnings. Critical failures prevent
commit. Status itself never mutates the system.

## DNS ownership

On macOS resolve the configured service or detect the primary active service.
Persist its identity, original mode (automatic or explicit), ordered server
list and intended applied value in dns.json before changing anything.
Retain the original snapshot across restarts and switches for the same service.
If the service changes, reconcile the old record before managing another.
Linux v1 makes no system DNS writes.

Restore only the recorded service. If its current value equals the applied
value, restore and verify the original list or automatic mode. If already
restored, finish cleanup. If an external VPN or user changed it, preserve
the newer value and warn. If identity or current settings cannot be determined,
retain recovery evidence. Stop performs this reconciliation even after a crash.

## Recovery

Example durable intent recorded before activating a switch.

```json
{
  "operation": "switch",
  "phase": "activating",
  "was_running": true,
  "previous": "0000042",
  "previous_selection": "work",
  "candidate": "0000043",
  "intended_selection": "travel"
}
```

Record enough identity evidence to recognize any new child. Inspect state,
intent, generations, actual process and DNS together. The phase alone cannot
prove an external action completed.

| Evidence | Action |
| --- | --- |
| No live changes yet | Keep previous deployment and selection. Discard unreferenced candidate. |
| Candidate committed, journal uncleared | Confirm committed identity and finish cleanup. Avoid repeating activation. |
| Uncommitted replacement after a running deployment | Undo only verified owned changes, reactivate previous generation and verify health. Preserve previous selection. |
| Failed first start | Stop verified candidate, restore owned DNS and leave stopped. |
| Interrupted stop | Complete the intended stop and reconcile DNS. |
| Ambiguous ownership or failed rollback | Preserve evidence, attempt safe DNS restoration and report unresolved state. |

For ordinary failures return the original error and recovery outcome. For
double failures retain both generations and pending metadata. Avoid repeating
destructive attempts. Direct the operator to `mio doctor`, then `mio recover`
after correcting the cause. A subsequent mutation may automatically finish
an unambiguous interruption. Status and doctor only report it. Repeated
recovery on a clean system succeeds without side effects.
