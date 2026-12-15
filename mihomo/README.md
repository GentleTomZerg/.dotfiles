# mihomo

A thin, tested shell layer over [mihomo](https://github.com/MetaCubeX/mihomo):
`mio` builds one runtime config out of a publishable base, your subscriptions and
a declarative `borrow:` policy, validates it, then starts and checks the proxy.

**Nothing here is stowed.** `~/.config/mihomo` is mihomo's own home — it holds
only run-time state mihomo creates as root (`cache.db`, `proxy_providers/`,
`rules/`, `ui/`). This directory is a plain project; `~/.zshrc` sources `mio.sh`.

## The one rule

> **The repo contains no secret.** Your subscription URL — which carries a
> personal token — lives in `user/providers.yaml` (gitignored) and nowhere else.
> Everything derived from it is written to `~/.local/state/mihomo/`, outside the
> repository, so a derived file can never be committed by accident.

```text
~/stow/mihomo/                            the repo · never stowed
├── mio.sh                                sourced by ~/.zshrc: the `mio` function
├── config/base.yaml                      ✅ committed · publishable skeleton
├── config/borrow.yaml                    ✅ committed · what to borrow, and how
├── config/borrow.yaml.example            ✅ committed · annotated template
├── config/providers.example.yaml         ✅ committed · copy to user/
├── user/providers.yaml                   🔒 gitignored · YOUR TOKEN LIVES HERE
├── lib/{common,borrow,build,proxy}.sh    ✅ committed · dual-shell, no secrets
├── engine/                               ✅ committed · Go borrow engine + tests
├── bin/mio                               🔒 gitignored · built per machine
├── tests/*.bats                          ✅ committed · 69 shell tests, offline
└── SPEC.md                               ✅ committed · the design, decided

~/.config/mihomo/                         mihomo's home · not git, not stowed
└── cache.db  proxy_providers/  rules/  ui/      refetchable, except cache.db

~/.local/state/mihomo/                    ours · not git
├── runtime.yaml                          what mihomo is launched with (has the token)
├── overlay.<provider>.yaml               what borrow: actually borrowed
└── network-service                       the macOS service stop() will reset
```

## How the config is built

```mermaid
flowchart LR
  classDef committed fill:#e8f5e9,stroke:#2e7d32,color:#1b5e20
  classDef yours fill:#fff8e1,stroke:#f9a825,color:#6d4c00
  classDef derived fill:#eceff1,stroke:#607d8b,color:#37474f,stroke-dasharray:4 3
  classDef run fill:#e3f2fd,stroke:#1565c0,color:#0d47a1

  base["config/base.yaml"]:::committed
  providers["user/providers.yaml<br/>yours, gitignored"]:::yours
  borrow["config/borrow.yaml"]:::committed
  overlay["overlay.&lt;provider&gt;.yaml<br/>derived"]:::derived
  runtime["runtime.yaml<br/>derived, has the token"]:::derived
  run(["mihomo -t, then launch"]):::run
  cache["proxy_providers/&lt;name&gt;.yaml<br/>fetched cache"]:::derived

  base -->|1| merge
  providers -->|"2 (active only)"| merge
  overlay -->|3| merge
  borrow -.-> overlay
  cache -.-> overlay
  merge([merge · later wins]) --> runtime --> run
```

`mio build` merges those three documents in that order, writes the result with
`mihomo -t` gating the write, and replaces `runtime.yaml` atomically — a rejected
config never leaves a half-written file behind.

## Commands

| command | |
| --- | --- |
| `mio start` | build, ask for sudo, launch, then run every check. Exits 0 only when mihomo is fully working. |
| `mio stop` | kill mihomo; on macOS reset the DNS of the network service recorded at start. |
| `mio restart` | stop, then start. |
| `mio status` | the check battery: active provider, controller, a blocked site through `:7890`, the dashboard, the DNS pointer. Idempotent. |
| `mio build [PROVIDER]` | borrow + merge + `mihomo -t`. No sudo, no launch. |
| `mio switch` | list providers, cache age, `*` on the active one. |
| `mio switch NAME` | set `active: [NAME]`, rebuild, restart if mihomo is running. |
| `mio env on` / `off` | export/unset proxy variables in **this shell only**. |
| `mio env` | print the `export` lines, for scripts and non-zsh shells. |
| `mio help` | verbs + active provider. |

`setproxy` / `unsetproxy` remain as aliases of `mio env on|off`.

`mio` must be **sourced** — `mio env on` exports into your shell, which no child
process can do:

```zsh
source ~/stow/mihomo/mio.sh
```

The project root is the literal `$HOME/stow/mihomo`; there is no path detection
and no environment variable to set.

## Providers

`user/providers.yaml` holds one `proxy-providers:` block per subscription, plus

```yaml
active: [e-ix]
```

`active:` separates *"subscription I know about"* from *"subscription currently
emitted"*, so a spare keeps its token while inert. Delete `active:` entirely and
every block is emitted — that is the old behaviour, and it is what a fresh
`providers.example.yaml` does. `mio switch <name>` rewrites the key; it never
rewrites your blocks, and it refuses to write a file that lost them.

A cache left behind by a provider you removed is never read: names come from
`providers.yaml`, never from a glob. With more than one block active, a path
supplied by several of them comes from the last one in `active:` — lists
replace — and `mio build` prints `borrow: <path> <- <provider>` to say so.

## borrow

`config/borrow.yaml` is the whole policy surface. It is evaluated by the Go
borrow engine in `engine/` (exposed as `mio borrow validate|plan` and called by
`lib/borrow.sh`); there is no yq program to edit. Each rule maps a dotted path
to its mode (`path: mode`), or uses the long form with `mode` and an optional
`to` destination path when the borrowed value lands somewhere else; a block is
keyed by provider name, with `default` as the fallback when a provider has no
block:

```yaml
borrow:
  default:
    hosts: union
    dns.nameserver: replace
    dns.default-nameserver: replace
    dns.nameserver-policy: union
    dns.fake-ip-filter: union
  airport-2:          # a complete rule, not merged with default
    hosts: union
    dns.nameserver: union
    dns.use-hosts: replace
```

Long form, for relocating a borrowed value:

```yaml
borrow:
  default:
    dns.nameserver:
      mode: replace
      to: dns.proxy-server-nameserver
```

`config/borrow.yaml.example` is the annotated template, showing a complete
provider rule, an empty block, long-form `to`, and YAML alias/merge sharing;
copy it over `config/borrow.yaml` to start from a documented spec.

| mode | |
| --- | --- |
| `replace` | the subscription's value replaces base's at that path, wholesale |
| `union` | lists concatenate — subscription entries first, then base's, deduped — maps shallow-merge with the subscription winning per key; scalars behave as `replace` |

There is no `keep`: **base.yaml is the fallback**, because a path the
subscription does not supply is simply omitted from the overlay. An absent or
empty value is a no-op; a path in **neither** `base.yaml` nor the cache is a
warning on every build (provider schemas drift, and refusing to launch over one
is the wrong trade), while an **unknown or missing mode** still stops the build
before anything is launched.

### Provider rules

A provider block is a **complete rule**, not an additive overlay on `default`.
If a provider has its own block, that block is all it borrows — to change one
mode, restate every path, or construct the block with standard YAML merging
(`<<: *default`) / a whole-map alias; explicit keys override merged keys. To
borrow nothing, give it `{}`. A provider with no block falls back to
`borrow.default`. Every provider named in `user/providers.yaml` must resolve to
its own block or to `default`; otherwise `mio build` stops.

A block naming no provider in `providers.yaml` also stops the build: that file
is ours, and a typo there would borrow nothing and say nothing. So does a
malformed rule (unknown or missing mode, unknown long-form key, empty `to`,
duplicate path in one block, non-map block) in any block, active or not. An
empty `{}` block is legal and silent — it means "borrow nothing".

One rule decides who owns a key: base owns **this machine** (ports, TUN, the
DNS socket it listens on, the resolver it talks to itself), while borrow rules
name what is borrowed from **the provider's network** (resolvers, node
hostnames, filters). So `dns.listen` and `dns.proxy-server-nameserver` are never
borrowed — they name a socket on your box, and the port they share is base's to
choose.

## DNS

`config/base.yaml` sets the default `dns:` (`doh.pub`, `alidns`). `borrow.yaml`
replaces `nameserver` with the subscription's own — the only resolver that
answers for the airport's node domains. The cost: the airport then sees every
domain you resolve, and its resolver going out takes your general DNS with it.
Change that entry to `mode: union` if you would rather keep base's resolvers as
a fallback, or drop the entry to keep only base's.

`dns.fake-ip-filter` is `union`, so the airport's long list and base's mDNS /
`.ts.net` / `.tailscale.com` exceptions survive together. This used to be a
hand-mirrored copy of base's entries inside a yq program; that copy is gone.

`hosts` is `union` and borrowed, never copied into `base.yaml`. e-ix's nodes dial
`<id>.eixcloud.com`, five endpoint names in all, and its `hosts` map is what pins
the intended edge for each — the airport's own resolver answers those names with
a different edge when asked directly. Copying that map into a publishable base
would go stale on the next cache refresh.

`dns.default-nameserver` is `replace` and rides with `nameserver`: it is how the
subscription's resolver *hostnames* get resolved before anything else works, so
the two are one unit.

`dns.nameserver-policy` is `union`, so a subscription can map its own domains to
its own resolver while base keeps `+.ts.net → 100.100.100.100` (tailscaled's
MagicDNS is the only resolver that knows tailnet names).

`dns.listen` and `dns.proxy-server-nameserver` live in `base.yaml` and are never
borrowed. The proxy-server resolver points at `127.0.0.1:7874`, mihomo's own DNS
socket, so that node-domain lookups go through the full pipeline (`hosts`,
fake-IP filter, policy) rather than the bare resolver; the socket exists only
because `dns.listen` names it, on loopback — nothing on the LAN can use this box
as a resolver.

## Tests

Build the borrow engine once per machine, then run both suites:

```bash
(cd ~/stow/mihomo/engine && go build -o ../bin/mio .)
(cd ~/stow/mihomo/engine && go test ./...)   # borrow module + CLI adapter, offline
bats ~/stow/mihomo/tests                     # 69 shell/wrapper tests, offline
```

`bats` drives `mi_borrow`, so build `bin/mio` first; the wrapper fails with the
exact build command if the binary is missing. `MIHOMO_BIN` is a seam: the shell
suite points it at `tests/fixtures/stub-mihomo.sh`, so nobody shells out to the
real binary. `start`/`stop`/`restart` are stubbed out entirely — only their
*dispatch* is tested. The verbs that need a live proxy (`start`, `status`'s
four probes, the macOS DNS write) are verified by hand.

## Troubleshooting

| you see | run | then |
| --- | --- | --- |
| `mio: mihomo has already started` / `mihomo is not running` | `pgrep -x mihomo` | you are out of step with reality: `mio restart`. After a crash macOS DNS may still point at mihomo, which just looks like no DNS: `sudo networksetup -setdnsservers "$(cat ~/.local/state/mihomo/network-service)" Empty` |
| `no providers file at …` | — | `cp config/providers.example.yaml user/providers.yaml`, then paste the URL |
| `unknown mode …` / `unknown path …` | — | fix `config/borrow.yaml`; `mio build` re-checks |
| `borrow: engine binary not found at …` | — | `(cd ~/stow/mihomo/engine && go build -o ../bin/mio .)` |
| `runtime config failed 'mihomo -t'` | the validator output under it | fix the file you just edited |
| `provider '…' has no real url yet` | — | the placeholder is still in `user/providers.yaml`; mihomo cannot refresh until you paste the URL |
| `status: FAIL - API controller not responding` | `curl -fsS 127.0.0.1:9090/version` | `mio restart`; still failing, read the validator output |
| `status: FAIL - … not reachable through :7890` | `mio restart`, then the dashboard at `:9090/ui/` | the nodes are usually at fault, not the proxy — check health and the selected group |
| `status: FAIL - dashboard not served` | `ls ~/.config/mihomo/ui/` | the `external-ui-url` download failed; delete `ui/` and restart |
| `status: FAIL - system DNS not pointed at 198.18.0.2` | `mio status` | wrong network service was recorded: `rm ~/.local/state/mihomo/network-service`, then `mio restart` (or set `MIHOMO_NETWORK_SERVICE`) |
| nothing starts, no reason | `lsof -nP -iTCP:7890 -sTCP:LISTEN` | a port is already in use and mihomo's launch output is discarded; free `7890` or move `mixed-port` + `MIHOMO_PROXY_URL` |
| a tool ignores the proxy | `env \| grep -i proxy` | `mio env on` only affects the shell it ran in — TUN is the real mechanism |

Never debug by editing `~/.local/state/mihomo/runtime.yaml`: it is rebuilt, and
the next `mio build` overwrites it.

## Cutover from the old `mihomo-api.sh`

See [`SPEC.md`](SPEC.md) §8 for the exact sequence. The short version: stop the
old proxy, un-stow the package, move `cache.db` / `proxy_providers/` / `rules/` /
`ui/` into a real `~/.config/mihomo`, then `source mio.sh && mio build && mio start`.

## Further reading

- [`SPEC.md`](SPEC.md) — the decided design: paths, borrow semantics, provider model, tests.
- [`../README.md`](../README.md) §Phase 4 — provisioning a new machine, with checks.
- `config/providers.example.yaml` — a copy-paste subscription block, annotated.
- `config/borrow.yaml.example` — the annotated borrow policy template.
