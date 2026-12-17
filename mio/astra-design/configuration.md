# Configuration and imports

[Go CLI specification](SPEC.md) · [Migration from borrow.yaml](migration.md)

## Files and precedence

Resolve paths once per invocation. Ignore empty environment variables. Use
the same XDG conventions on macOS and Linux. The current directory never
selects a project. Explicit relative file arguments resolve from the caller.

| Location | Search in descending priority |
| --- | --- |
| Mio configuration | `--config-dir`, `MIO_CONFIG_DIR`, `$XDG_CONFIG_HOME/mio`, `~/.config/mio` |
| Private state | `MIO_STATE_DIR`, `$XDG_STATE_HOME/mio`, `~/.local/state/mio` |
| Upstream data | `mihomo.home` in mio.yaml, otherwise `~/.config/mihomo` |
| Executable | `mihomo.binary` in mio.yaml, otherwise `mihomo` on PATH |

Use flags before supported environment settings, then preferences and
defaults. Expand a leading `~/` in mio-owned paths as the invoking user.
Keep native relative provider paths relative to the upstream home.
Mio reads three files. Only init seeds them. A switch never edits YAML.

- **base.yaml** holds native ports, groups, rules, TUN, DNS and local hosts.
  Start from the [publishable base](../../mihomo/config/base.yaml). Keep
  `proxy-providers: {}` and groups that can use the selected provider.
- **providers.yaml** holds private native definitions and explicit import rules.
  Keep it outside Git. Protect it and generated runtimes with owner-only access.
- **mio.yaml** optionally supplies preferences. Omit settings to use defaults.
  Derive the proxy and controller endpoints from the effective runtime.
  Use loopback when a local listener binds a wildcard address.

```yaml
default-provider: work
mihomo:
  binary: mihomo
  home: ~/.config/mihomo
health:
  startup-timeout: 20s
  probe-timeout: 5s
  probes:
    - https://www.gstatic.com/generate_204
    - https://www.youtube.com
dns:
  manage: true
  network-service: auto
  server: 198.18.0.2
```

This example targets macOS. DNS management defaults on there and off on
Linux. Linux v1 leaves system DNS alone. Select probe destinations that use
the proxy under local routing rules. Reject unknown mio preferences, invalid
durations, empty probe sets and invalid URLs with source locations.

## Provider resolution

1. Use an explicit command provider when allowed.
2. Otherwise read the persisted selection.
3. Otherwise use `default-provider` if configured.
4. Otherwise select the sole defined provider.
5. If ambiguous, list names and suggest `mio provider switch NAME`. If empty,
   direct the user to providers.yaml.

Fail at the first named provider that no longer exists. An explicit switch to
a valid name can repair a stale selection. Never silently fall through to
another subscription. Resolve names by exact match. Selection and running
identity are distinct, as described in [the CLI contract](SPEC.md#temporary-selection).

## Native provider examples

Replace the example URLs locally. Each provider owns its entire import policy.
The first block illustrates the recommended starting rules. The second combines
resolvers with local entries. The third contributes nodes only.

```yaml
proxy-providers:
  work:
    type: http
    url: https://example.invalid/work
    path: ./proxy_providers/work.yaml
    interval: 3600
    header:
      User-Agent: ["clash.meta"]
    health-check:
      enable: true
      interval: 300
      url: https://www.gstatic.com/generate_204
    x-mio:
      import:
        hosts:
          mode: merge
          required: true
        dns.nameserver: replace
        dns.default-nameserver: replace
        dns.nameserver-policy: merge
        dns.fake-ip-filter: merge
  travel:
    type: http
    url: https://example.invalid/travel
    path: ./proxy_providers/travel.yaml
    interval: 7200
    x-mio:
      import:
        hosts: merge
        dns.nameserver: merge
  local:
    type: file
    path: ./proxy_providers/local.yaml
```

Use distinct cache paths. For imports mio must be able to locate and read
the source document. A missing file provider requires a user-supplied file.
Preserve native headers, filter, health-check and other upstream options.
Remove `x-mio` from the copied provider definition. The compiler always
installs exactly the selected provider after applying imports. Reject rules
that would write the generated `proxy-providers` section or inject private
mio metadata. These structural constraints preserve the one-provider contract.

## Policy grammar

A policy is a mapping of paths to `merge`, `replace` or a mapping with
`mode` and optional boolean `required` (default false). Omitting a path disables
its import. An absent policy or `import: {}` imports nothing. There is no
built-in policy, field registry, inheritance, `to`, `keep`, `false` mode or
separate `union` mode. Read and write the same path.

Split at unescaped dots. Use `\.` for a literal dot and `\\` for a literal
backslash. Single-quote escaped keys in YAML. Reject empty segments, unknown
escapes, dangling escapes, duplicate decoded paths and ancestor/descendant
pairs. Compare decoded segments, so `dns` and `dns2` are independent.
Paths traverse mapping keys only. No wildcard expansion, expressions or indices.

```yaml
x-mio:
  import:
    'dns.nameserver-policy.+\.example\.com': replace
    sniffer: merge
```

The first rule targets the literal key `+.example.com`. Importing
`dns.nameserver-policy` as well would overlap it. An explicit `dns: replace`
can replace local listeners and resolver settings. Prefer individual paths
for the resolver fields shown above. The user controls which upstream values
to trust. Optional typos can look like absent fields. Inspect `config explain`.

## Applying a rule

Work on a fresh copy. Resolve aliases before comparing values and reject
cycles, duplicate keys and malformed user documents. Retain unrelated native
fields. Formatting and comment positions may change in generated YAML.

1. Read the source path. Missing, null or empty collections supply no usable
   value. Preserve the base. Record a skip for missing or null and a warning
   for empty collections. A required rule fails in all three cases.
2. Validate the operation. A known incompatible source type or a non-mapping
   intermediate source segment warns and preserves local data for an optional
   import. Fail a required import. Reject scalar `merge`, invalid policy
   syntax and non-mapping local parents. A generic path cannot validate every
   upstream type. Final upstream validation remains mandatory for activation.
3. If the destination is absent, create only the needed parent mappings and
   copy the usable source. When both values exist, apply the chosen mode.
4. Record the path, mode, outcome and reason. Summarize additions, duplicates
   and collisions without echoing values. A required field must be usable,
   even when a successful merge adds no new entries.

| Mode and inputs | Result |
| --- | --- |
| Replace | Copy the entire usable source value. Local descendants absent from the source disappear. |
| Merge mappings | Recurse by key, retain local-only keys and add remote-only keys. Local wins nested scalar conflicts. |
| Merge lists | Visit subscription entries first, then local entries. Keep the first occurrence of each structurally equal YAML value. Preserve order within each list. |
| Incompatible nested kinds | Retain the local branch and report the incompatible path. Fail a required rule if the conflict prevents its application. |

Compare parsed values including scalar types. Mapping key order is immaterial.
List entries that share a name but differ in content remain distinct. Review
ordered routing rules and named groups carefully before combining lists.

### Worked example

```yaml
base:
  dns:
    nameserver-policy: {"+.ts.net": 100.100.100.100}
    fake-ip-filter: ["+.lan", "+.local"]
    listen: "127.0.0.1:7874"
source:
  dns:
    nameserver-policy: {"+.ts.net": 8.8.8.8, "+.work": 1.1.1.1}
    fake-ip-filter: ["+.local", "+.work"]
rule:
  dns: merge
result:
  dns:
    nameserver-policy: {"+.ts.net": 100.100.100.100, "+.work": 1.1.1.1}
    fake-ip-filter: ["+.local", "+.work", "+.lan"]
    listen: "127.0.0.1:7874"
```

A missing cache follows the same optional/required rules during offline
builds. For activation see [subscription preparation](lifecycle.md#subscription-preparation).
