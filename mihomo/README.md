# mihomo

A thin, tested shell layer over [mihomo](https://github.com/MetaCubeX/mihomo):
`mio` builds one runtime config out of a publishable base, your subscriptions and
a declarative `take:` policy, validates it, then starts and checks the proxy.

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
├── config/take.yaml                      ✅ committed · what to lift, and how
├── config/providers.example.yaml         ✅ committed · copy to user/
├── user/providers.yaml                   🔒 gitignored · YOUR TOKEN LIVES HERE
├── lib/{common,take,build,proxy}.sh      ✅ committed · dual-shell, no secrets
├── tests/*.bats                          ✅ committed · 68 tests, offline
└── SPEC.md                               ✅ committed · the design, decided

~/.config/mihomo/                         mihomo's home · not git, not stowed
└── cache.db  proxy_providers/  rules/  ui/      refetchable, except cache.db

~/.local/state/mihomo/                    ours · not git
├── runtime.yaml                          what mihomo is launched with (has the token)
├── overlay.<provider>.yaml               what take: actually lifted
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
  take["config/take.yaml"]:::committed
  overlay["overlay.&lt;provider&gt;.yaml<br/>derived"]:::derived
  runtime["runtime.yaml<br/>derived, has the token"]:::derived
  run(["mihomo -t, then launch"]):::run
  cache["proxy_providers/&lt;name&gt;.yaml<br/>fetched cache"]:::derived

  base -->|1| merge
  providers -->|"2 (active only)"| merge
  overlay -->|3| merge
  take -.-> overlay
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
| `mio build [PROVIDER]` | lift + merge + `mihomo -t`. No sudo, no launch. |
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
replace — and `mio build` prints `take: <path> <- <provider>` to say so.

## take:

`config/take.yaml` is the whole policy surface. There is no yq program to edit.

```yaml
take:
  - path: hosts
    mode: union
  - path: dns.nameserver
    mode: replace
  - path: dns.default-nameserver
    mode: replace
  - path: dns.nameserver-policy
    mode: union
  - path: dns.fake-ip-filter
    mode: union
```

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

### Two levels

`take:` is the **default take**, applied to every provider. `per-provider.<name>`
is that provider's **provider take**, applied on top of it:

```yaml
take:
  - path: hosts
    mode: union
  - path: dns.nameserver
    mode: replace
per-provider:
  e-ix-2:
    - path: dns.nameserver   # same path: replaces the default entry, mode included
      mode: union
    - path: dns.use-hosts    # a path the default take never mentions: appended
      mode: replace
```

Additive, and that is the whole rule: the provider take can add and override,
never remove. So keep the default take to paths every provider can take — a path
that is not universally safe belongs in the block that needs it.

A `per-provider:` block naming no provider in `providers.yaml` stops the build:
that file is ours, and a typo there would lift nothing and say nothing. So does a
malformed entry in any block, active or not. An empty block warns — it lifts
nothing extra, which is never what the writer meant.

One rule decides who owns a key: base owns **this machine** (ports, TUN, the
DNS socket it listens on, the resolver it talks to itself), take owns **the
provider's network** (resolvers, node hostnames, filters). So `dns.listen` and
`dns.proxy-server-nameserver` are never lifted — they name a socket on your box,
and the port they share is base's to choose.

## DNS

`config/base.yaml` sets the default `dns:` (`doh.pub`, `alidns`). `take.yaml`
replaces `nameserver` with the subscription's own — the only resolver that
answers for the airport's node domains. The cost: the airport then sees every
domain you resolve, and its resolver going out takes your general DNS with it.
Change that entry to `mode: union` if you would rather keep base's resolvers as
a fallback, or drop the entry to keep only base's.

`dns.fake-ip-filter` is `union`, so the airport's long list and base's mDNS /
`.ts.net` / `.tailscale.com` exceptions survive together. This used to be a
hand-mirrored copy of base's entries inside a yq program; that copy is gone.

`hosts` is `union` and lifted, never copied into `base.yaml`. e-ix's nodes dial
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
lifted. The proxy-server resolver points at `127.0.0.1:7874`, mihomo's own DNS
socket, so that node-domain lookups go through the full pipeline (`hosts`,
fake-IP filter, policy) rather than the bare resolver; the socket exists only
because `dns.listen` names it, on loopback — nothing on the LAN can use this box
as a resolver.

## Tests

```bash
bats mihomo/tests          # 68 tests, no network, no sudo, no real mihomo
```

`MIHOMO_BIN` is a seam: the suite points it at `tests/fixtures/stub-mihomo.sh`,
so nobody shells out to the real binary. `start`/`stop`/`restart` are stubbed
out entirely — only their *dispatch* is tested. The verbs that need a live proxy
(`start`, `status`'s four probes, the macOS DNS write) are verified by hand.

## Troubleshooting

| you see | run | then |
| --- | --- | --- |
| `mio: mihomo has already started` / `mihomo is not running` | `pgrep -x mihomo` | you are out of step with reality: `mio restart`. After a crash macOS DNS may still point at mihomo, which just looks like no DNS: `sudo networksetup -setdnsservers "$(cat ~/.local/state/mihomo/network-service)" Empty` |
| `no providers file at …` | — | `cp config/providers.example.yaml user/providers.yaml`, then paste the URL |
| `unknown mode …` / `unknown path …` | — | fix `config/take.yaml`; `mio build` re-checks |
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

- [`SPEC.md`](SPEC.md) — the decided design: paths, take: semantics, provider model, tests.
- [`../README.md`](../README.md) §Phase 4 — provisioning a new machine, with checks.
- `config/providers.example.yaml` — a copy-paste subscription block, annotated.
