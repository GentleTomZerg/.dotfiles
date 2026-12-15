# mihomo refactor — agreed spec

Status: **implemented** (see §10 for what changed after the fact). One branch deferred (see §9).

Settled by grilling, 2026-12. Target: replace `mihomo-api.sh` (sourced, 223 lines, `startproxy`/`stopproxy`/`statusproxy`/`setproxy`) with `mio`, and turn `mihomo/` from a stow package into a small project with a thin shell entry point.

## 1. Interface

```
mio start                 build → sudo → launch → full status battery. 0 only if every check passes.
mio stop                  kill mihomo; on macOS reset the DNS of the *recorded* service.
mio restart               stop + start.
mio status                the check battery; also usable while stopped (fails cleanly).
mio build                 borrow + merge + `mihomo -t`. No sudo, no launch. For bats and "did my edit work?".
mio switch                list providers, active one starred, with cache age.
mio switch <name>         set `active: [<name>]`, build that config, restart if running.
mio env on|off            export/unset proxy vars in the CURRENT shell.
mio env                   print the export lines (for scripts and non-zsh shells).
mio help                  verbs + active provider.
mio                       same as `mio help`.
```

- Name is **`mio`** (`mh` is nmh's mail command, `mihomo` is the binary).
- Old names `startproxy`/`stopproxy`/`statusproxy` are **deleted**, not aliased (`"no need for the old ways"`).
- `setproxy`/`unsetproxy` survive as one-line aliases of `mio env on|off` — they are the reason everything is sourced.
- `mio start` keeps today's contract exactly: full battery, non-zero when any check fails, no `--no-verify`, no extra exit codes. Success is proved by reachability through `:7890`, not by logs.
- `mio status` gains check 0: `status: ok - provider e-ix (cache 3h old)`.

## 2. Loading

```zsh
# ~/.zshrc — replaces: source ~/.config/mihomo/mihomo-api.sh
source $HOME/stow/mihomo/mio.sh
```

- `mio.sh` hardcodes `MIHOMO_PROJECT="$HOME/stow/mihomo"` — no `$0`/`%x`/`:A:h` self-location, no `MIHOMO_PROJECT` env var. `$HOME/stow` exists on every machine, so the literal path is the abstraction.
- `mio.sh` sources `$MIHOMO_PROJECT/lib/{common,borrow,build,proxy}.sh` by absolute path.
- `lib/*.sh` stay **dual-shell** (bats loads them under bash): no arrays, never `read -r path` (zsh ties `path` to `$PATH`).
- No zsh-only syntax anywhere, so `mio.sh` remains loadable by bash (`source` it there if you ever want it).

## 3. Config model

### 3.1 Paths

| var | value | owner |
| --- | --- | --- |
| `MIHOMO_PROJECT` | `$HOME/stow/mihomo` | the git repo |
| `MIHOMO_HOME` | `$HOME/.config/mihomo` | mihomo's own: `cache.db`, `proxy_providers/`, `rules/`, `ui/` |
| `MIHOMO_STATE` | `${XDG_STATE_HOME:-$HOME/.local/state}/mihomo` | ours: built configs, `run.log` |

Nothing derived is written into the repo. The repo holds **no secret**; the only secret file is `user/providers.yaml`, ignored by the root `.gitignore` (`/mihomo/user/`).

### 3.2 Tree

```text
~/stow/mihomo/                    git · NOT stowed
├── README.md
├── SPEC.md                       this file
├── mio.sh                        zsh/bash glue: env, dispatch
├── config/
│   ├── base.yaml                 was templates/base.yaml
│   ├── borrow.yaml               the borrow policy (was user/provider-lift.yq)
│   ├── borrow.yaml.example       annotated borrow policy template
│   └── providers.example.yaml
├── user/
│   └── providers.yaml            🔒 gitignored · your token · `active:` lives here
├── lib/
│   ├── common.sh                 env defaults, die/warn, log path
│   ├── borrow.sh                 thin seam: locates bin/mio and calls `borrow`
│   ├── build.sh                  merge → validate → write $MIHOMO_STATE
│   └── proxy.sh                  start/stop/status/env/switch
├── engine/                       Go module `mio`: borrow engine + `mio borrow` adapter
│   ├── main.go                   argv/files/writers/exit adapter
│   └── borrow/                   Validate / Plan module + Go tests
├── bin/mio                       🔒 gitignored · go build -o ../bin/mio .
└── tests/
    ├── fixtures/{base.yaml,provider-a.yaml,provider-b.yaml,borrow-*.yaml}
    ├── borrow.bats
    ├── validate.bats
    ├── switch.bats
    └── cli.bats

$HOME/.config/mihomo/             mihomo's home, plain dir, not git, not stowed
$HOME/.local/state/mihomo/
├── runtime.<provider>.yaml        merged, contains the token → stays outside the repo
└── overlay.<provider>.yaml        what borrow: borrowed — the "why is my dns like that" file
```

### 3.3 `config/borrow.yaml`

`config/borrow.yaml` is the whole policy surface, a flat map: one `borrow:` map
keyed by provider name plus `default`, and each block maps a dotted path to its
mode (short form), or to an operation map `{mode, to}` when the borrowed value
lands at a different path (long form):

```yaml
borrow:
  default:
    hosts: union
    dns.nameserver:
      mode: replace
      to: dns.proxy-server-nameserver   # long form relocates the borrowed value
    dns.default-nameserver: replace
    dns.nameserver-policy: union
    dns.fake-ip-filter: union
  airport-2:          # a complete rule for that provider, not merged with default
    hosts: union
    dns.nameserver: union
    dns.use-hosts: replace
    dns.fake-ip-filter: union
```

`config/borrow.yaml.example` is the annotated template (copied to
`config/borrow.yaml` to start over) showing a complete provider rule live and,
in comments, an empty block, long-form `to`, and whole-map YAML alias /
`<<: *default` merge sharing. Standard YAML merge keys are expanded at parse
time, so a merged provider block is still a complete rule; explicit keys
override merged keys.

Rules:

- `mode: replace` — the subscription's value replaces base's at `path`, wholesale.
- `mode: union` — **subscription entries first, then base's**, consistent with "later wins" everywhere else in this system. Lists concatenate in that order and dedupe (first occurrence kept, so a subscription entry shadows an identical base entry); maps shallow-merge with the subscription winning per key; scalars behave as `replace`.
- **Only two modes.** No `keep`: base is already the fallback, because a path the subscription does not supply is simply omitted from the overlay and base's value stands.
- **Long form (`mode`, `to`).** A path entry may be a map with `mode` plus an optional `to` destination path; the short `path: mode` line is its sugar. The provider value is read at `path` and lands at `to` (default `path`); `union` merges against base's value at the destination. An unknown long-form key or an empty/non-string `to` is a hard failure. `filter`/`only` style transforms are deferred until a real rule needs them.
- **Complete provider rule, `default` fallback.** `borrow.<name>` is that provider's whole rule; `borrow.default` is used only when a provider has no block of its own. There is no runtime merge: to change one mode a provider restates every path it borrows, or constructs the block with standard YAML `<<: *default` / a whole-map alias (parse-time expansion, explicit keys override), and removing a path is just omitting it. `{}` is legal and silent ("borrow nothing"). `default` is optional when every known provider has a block; every known provider must resolve to its own block or to `default`, or the build stops.
- **Severity follows ownership.** The cache is the airport's data, so drift in it is a warning. `borrow.yaml` is ours, so a mistake in it is a hard failure: a malformed rule (empty path, duplicate path in one block, unknown or missing mode, unknown long-form key, empty `to`, non-map block) in **any** block — including an inactive provider — a block naming no provider in `providers.yaml`, and a known provider with neither a block nor `default` all stop `mio build` before anything is merged. Duplicate explicit keys are collected by the engine rather than left to YAML decode order.
- **One seam (#43), implemented in Go.** The borrow engine is the Go module `mihomo/engine` (`mio`): its deep module interface is `borrow.Validate(spec, known)` and `borrow.Plan(Request) (Result, error)`, both pure functions over bytes (no files, env, or process state); `main.go` is a thin process adapter owning argv, file reads/writes, diagnostics and exit codes. `lib/borrow.sh` is a thin shell wrapper that locates the repo-local gitignored `bin/mio` (built once with `go build -o ../bin/mio .`; missing binary fails with that command) and invokes `mio borrow validate|plan`. The two shell actions remain: `mi_borrow validate SPEC KNOWN_NAMES` (spec-only lint, diagnostics on stderr, empty stdout, exit 0/1) and `mi_borrow plan BASE SUB SPEC PROVIDER KNOWN_NAMES OUT` (validates the whole spec, resolves one provider's rule, warns on unknown paths, writes the overlay to `OUT`, prints the applied level `default`/`provider` on stdout, diagnostics on stderr, exit 0/1). `KNOWN_NAMES` is one newline-separated argument; the module never reads `providers.yaml`. Both actions share one validation implementation, so validation, warnings, resolution and overlay cannot disagree; the orphan-provider check lives in the module. `build.sh` calls `plan` once per active provider (passing an empty `{}` document when the cache is absent), with no hidden environment variable and no required call order. The applied rule is reported by the same call (#42): the `mio build` line gains `(provider borrow)` when the provider's own block applied and stays quiet when `default` did.
- A borrow rule whose path the subscription lacks is a **no-op**, not an error.
- Validation splits by whose data is missing. A `path` in neither `base.yaml` nor the cache is a **warning on every build**, and the entry is skipped: provider schemas drift, and refusing to launch over a key someone else stopped shipping is the wrong trade. An unknown or missing `mode`, an empty path, a duplicate path or another spec mistake is still a **hard failure** that stops `mio build` before the binary is asked anything.
- **Ownership rule** (settled while getting the e-ix subscription to work): base owns *this machine* — ports, TUN, `dns.listen`, `dns.proxy-server-nameserver` — and borrow rules name what is borrowed from *the provider's network* — resolvers, node hostnames, filters. The two DNS keys are therefore never borrowed, and the port they share is base's to choose. Borrowing `proxy-server-nameserver` without also owning `listen` is what a cross-file coupling looks like: the borrowed value names a socket that base may not have created.
- `dns.listen` is not optional decoration: with no `listen` key mihomo opens no DNS socket at all (verified on v1.19.34), so a `proxy-server-nameserver: udp://127.0.0.1:<port>` has nothing to talk to. Base binds it on loopback, since its only consumer is mihomo itself.
- `hosts` is borrowed rather than copied into base because it is per-endpoint provider data: e-ix's 62 nodes dial five `<id>.eixcloud.com` names, and only its `hosts` map pins the intended edge for each.
- With `union` on `dns.fake-ip-filter`, the hand-mirrored `+.lan +.local +.ts.net +.tailscale.com +.market.xiaomi.com` list inside the old yq program **dies** — that duplication was the point of this refactor.
- Why subscription-first: for `fake-ip-filter` order is irrelevant (it is a set), but for `nameserver` it decides which resolver answers first — base-first would let `doh.pub` answer for the airport's own node domains before the airport's resolver is consulted. Subscription-first also means the engine has one order rule everywhere, so `union` needs no per-path explanation.

### 3.4 Provider model

- `user/providers.yaml`: many `proxy-providers:` blocks (URLs + tokens, kept forever), plus

  ```yaml
  active: [e-ix]
  ```

  The list separates *"subscription I know about"* from *"subscription currently emitted"* — so a spare keeps its token while inert.
- `mio build` emits **only** the `active:` providers, in list order, into one `runtime.<name>.yaml` per provider… or one merged file when `active:` has more than one entry (later providers win for conflicting borrow paths, and the build prints which provider supplied each path).
- `mio switch <name>` rewrites the `active:` key in place with yq, builds, restarts if running.
- Stale-cache safety: a provider that is not in `active:` is never read, even if `proxy_providers/<name>.yaml` exists (`borrow` reads paths from `providers.yaml`, never a glob).
- Accepted wart: `cache.db` group selection is shared across providers, so a group may point at a node the new provider lacks; mihomo falls back to the first entry. `mi_switch` prints a line saying so when more than one block exists.

## 4. macOS DNS

- Kept — TUN's `dns-hijack: any:53` is the primary path, but macOS does keep a direct route to the physical NIC, so pointing the resolver at `198.18.0.2` stays.
- The network service is **auto-detected** (`route -n get default` → interface → `networksetup -listallhardwareports` → service name), `MIHOMO_NETWORK_SERVICE` overrides, and the detected name is **persisted** in `$MIHOMO_STATE` so `mio stop` resets the same service even if Wi-Fi↔Ethernet changed meanwhile.
- Both old hardcoded failures die with this: the "wrong `MIHOMO_NETWORK_SERVICE`" row, and `stop` resetting the wrong service.

## 5. Build pipeline

```text
mio build <provider>
  read config/base.yaml + user/providers.yaml + config/borrow.yaml
  for each active provider: mi_borrow plan ... (Go engine) → overlay.<provider>.yaml
  merge base * providers(active only) * overlay      (later wins)
  write $MIHOMO_STATE/runtime.<provider>.yaml  (tmp + mv; a killed build leaves no half config)
  mihomo -t -d $MIHOMO_HOME -f <runtime>              (hard fail, prints validator output)
```

## 6. Tests

`brew install bats-core` (add to runbook Phase 1). Four files, all offline:

| file | covers |
| --- | --- |
| `borrow.bats` | union order/dedupe, replace of a whole subtree, missing key ⇒ no-op, empty list ⇒ no-op, deep path (`dns.fake-ip-filter`), a complete provider rule replacing `default` wholesale (no leftover paths), a provider with no block falling back to `default`, an empty `{}` block borrowing nothing |
| `validate.bats` | unknown/missing `mode` → hard fail; empty path, non-map block, duplicate path → hard fail; malformed rule in an inactive provider → hard fail naming the block; orphan provider block → hard fail listing known providers; provider with no block and no `default` → hard fail; a `path` in neither document → warning on stderr, build proceeds; absent-but-declared path → silent no-op; empty provider block → legal and silent |
| `switch.bats` | `active:` rewrite, name without a block → error, non-active provider's stale cache never read, missing borrow spec points at `borrow.yaml.example`, orphan provider block → error, a malformed rule for an inactive provider → error, the provider's complete rule borrowed into `overlay.<name>.yaml` with `(provider borrow)` provenance, default fallback line unmarked |
| `cli.bats` | verb dispatch, unknown verb, `mio env` output shape, unset env errors |

`cd mihomo/engine && go test ./...` covers the borrow module interface (`borrow.Validate`/`borrow.Plan`), the CLI adapter, and v2 long-form / YAML-merge rules, offline. `bats` drives `mi_borrow`, so build `bin/mio` first (`cd mihomo/engine && go build -o ../bin/mio .`).

`start`/`stop`/`status` are **not** tested — privileged and network-bound. README says so.

## 7. Deferred — logging

Open: whether mihomo's stdout/stderr is captured to `$MIHOMO_STATE/run.log` (today it is `/dev/null`, which is why "startproxy fails and gives no reason" is a documented row) and at which `log-level`. Facts gathered: `log-level: silent|error|warning|info|debug` all pass `mihomo -t`, `bogus` fails; a second mihomo on an occupied port prints `level=error msg="... bind: address already in use"`, so `warning` keeps every diagnostic that matters. Parked by request; nothing else depends on it.

## 8. Migration

**Ran on this machine.** The record below is the sequence that worked, corrected
where the first attempt failed, so a future machine can follow it verbatim.

```bash
# 0. Paste the subscription url into ~/stow/mihomo/user/providers.yaml — in
#    $EDITOR, never `yq -i` (see §10.4). `mio build` warns while it is a placeholder.

# 1. Stop mihomo while the old home still exists.
source ~/stow/mihomo/mio.sh && mio stop

# 2. Un-stow, so ~/.config/mihomo stops being a symlink into the repo.
cd ~/stow && stow -D mihomo

# 3. Make it a real directory and move mihomo's state into it.
#    sudo is required on macOS: rename() of a directory needs write permission on
#    the directory itself, and mihomo created rules/, ui/ and proxy_providers/ as
#    root. Without sudo every mv of a directory fails with EACCES.
mkdir -p ~/.config/mihomo
sudo mv ~/stow/mihomo/.config/mihomo/cache.db          ~/.config/mihomo/
sudo mv ~/stow/mihomo/.config/mihomo/proxy_providers   ~/.config/mihomo/
sudo mv ~/stow/mihomo/.config/mihomo/rules             ~/.config/mihomo/
sudo mv ~/stow/mihomo/.config/mihomo/ui                ~/.config/mihomo/
rmdir ~/stow/mihomo/.config/mihomo ~/stow/mihomo/.config

# 4. Rebuild and start from the new layout.
exec zsh && mio build && mio start
```

If step 3 is interrupted, mihomo still works: it recreates `rules/`, `ui/` and
re-fetches the provider cache from the subscription on the next `mio start`. That
is what happened here — the leftover root-owned directories in the repo were then
removed with `sudo rm -rf ~/stow/mihomo/.config`, after confirming that
`rules/` was identical and `ui/` + the provider cache were newer in
`~/.config/mihomo`.

Repo edits that ride along (done):

- root `.gitignore`: the seven `/mihomo/.config/mihomo/...` lines collapse to
  `/mihomo/user/`, plus a `/mihomo/.config/` guard that stays while any
  root-owned leftover remains in the repo tree.
- `zshrc/.zshrc`: sources `~/stow/mihomo/mio.sh` instead of the old helper.
- `README.md` Phase 4 and `GLOSSARY.md` rewritten for `mio`, `borrow` and the new
  paths; `tmuxifier/layouts/dotfiles.session.sh` no longer roots a window at the
  old package directory.

## 9. Open items

1. §7 logging — deferred.

## 10. As built — where this differs from the plan

1. **One `runtime.yaml`, not `runtime.<provider>.yaml`.** `mio build` writes
   `$MIHOMO_STATE/runtime.yaml` for the active set plus `overlay.<provider>.yaml`
   per provider. Per-provider prebuilt configs would mean two sources of truth
   for one artifact, and a rebuild costs ~50 ms, so `switch` rebuilds instead of
   repointing. §4's "instant switch" goodie is dropped knowingly.
2. **`switch` restarts at the dispatch layer, not in `mi_switch`.** `mi_switch`
   rewrites `active:` and rebuilds; `_mio_switch` in `mio.sh` restarts when
   `mi_running` says so. That keeps the build function free of process control,
   which is what lets it be unit-tested without sudo.
3. **`hosts` is borrowed from the subscription, not carried by base.** SPEC §3.3 planned `hosts: union`; the migration dropped it after a cache that happened not to include it, and the real cost showed up later: without the map, every node dial went to the edge the resolver answers with instead of the one the airport pinned, and the proxy half-worked. It is back, `union`, and base no longer holds a copy. The same round moved `dns.listen` and `dns.proxy-server-nameserver` into base permanently (they name a socket on this machine), and made a path in neither document a warning rather than a build failure.
4. **`yq -i` is banned on `user/providers.yaml`.** It holds the token, and yq
   writes partial output as it evaluates, so a failing expression truncates the
   file (this happened during the migration). `mi_switch` now writes to a temp
   file, proves the `proxy-providers` blocks survived, and only then replaces the
   original — pinned by "a rewrite that cannot preserve the providers leaves the
   file untouched".
5. **`MIHOMO_PROJECT` defaults to `$HOME/stow/mihomo` but respects a pre-set
   value**, so tests (and any checkout outside `$HOME/stow`) work. Production
   usage is unchanged: no variable to set.
6. **A placeholder `url:` is a warning, not a failure** — the cache may still be
   good, so the build proceeds and says mihomo cannot refresh it.
7. **A missing `active:` key emits every block**, not nothing. That is the
   documented fallback (tested, and what a fresh `providers.example.yaml` does),
   and it is what makes the migration from the old single-block file a no-op —
   but it is looser than §3.4's "only the active providers" reads.
8. **The cutover needed `sudo mv`, and its leftover needed `sudo rm -rf`.** On
   macOS a directory rename requires write permission on the directory itself,
   so moving mihomo's root-owned `rules/`, `ui/` and `proxy_providers/` as a
   normal user fails with EACCES. §8 now says `sudo mv`; the first attempt failed
   at that step and mihomo simply re-created the state from the subscription on
   the next start, which is why nothing was lost.
9. **`mio switch` warns about shared group selection only when more than one
   provider block exists**, so the common one-provider case stays quiet.
10. **`command mv` / `command rm` in `lib/`.** `mio.sh` is sourced from an
    interactive zsh where OMZ's `common-aliases` has set `mv='mv -i'`; zsh
    expands aliases while parsing the sourced function bodies, so a bare `mv`
    prompted "overwrite …? (y/n [n])" on every build. A declined answer left
    `$overlay` as `{}` — the borrow silently dropped, the build still reporting
    success. Pinned by the zsh test in `tests/switch.bats`.
11. **`mi_start --no-build`.** `mio switch NAME` used to build twice: once in
    `mi_switch`, once in the `mi_start` that `mi_restart` calls. `_mio_switch`
    now passes `--no-build`, so one switch is one `mihomo -t` and one write of
    `$MIHOMO_RUNTIME`. `mio start`/`mio restart` still build.
12. **Borrow vocabulary and one-seam engine (issues #42/#43/#47/#48).**
    `take.yaml`/`take.sh`/`mi_take_*`/`MI_TAKE_PROVIDER` became
    `borrow.yaml`/`borrow.sh`/`mi_borrow` with `validate` and `plan` actions;
    the additive two-level model became complete per-provider rules with a
    `default` fallback and `path: mode` map shorthand; `config/borrow.yaml.example`
    is the annotated template; the build's info lines and the multi-provider
    winner lines use the `borrow:` prefix; `overlay.<provider>.yaml` keeps its
    name for the generated overlay.
13. **Borrow engine v2 in Go (ADR 0001).** The borrow policy is now evaluated
    by the pure Go module `mihomo/engine/borrow` (`Validate`, `Plan`) behind a
    thin `mio borrow` CLI adapter; `lib/borrow.sh` only locates and calls the
    repo-local gitignored `bin/mio` and fails with the build command if it is
    missing. The spec stays a flat map with an added long form (`mode` + `to`)
    and standard YAML `<<` merge/alias construction; unknown long-form keys and
    empty `to` are hard failures. `filter`/`only` transforms remain deferred.
    `build.sh`/`proxy.sh`/`mio.sh` stay shell; the binary is laid out as `mio
    <subcommand>` so later verbs can migrate without a second rewrite.
