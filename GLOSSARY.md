# dotfiles

Stowed configuration packages. The packages whose vocabulary is load-bearing get
a section here; the rest use plain English.

## mihomo

**base**:
The tracked, publishable mihomo config — ports, TUN, sniffer, `dns:`, groups,
rules. Lives at `config/base.yaml`.
_Avoid_: template, main config

**cache**:
The document mihomo fetches for a provider and keeps at
`~/.config/mihomo/proxy_providers/<name>.yaml` — the airport's own config. The
borrow spec's input.
_Avoid_: provider, provider file

**example**:
A `config/*.example.*` file — copied to the real file's place (`config/` for
`borrow.yaml.example`, `user/` for `providers.example.yaml`), after which the
copy is that machine's to edit.
_Avoid_: template

**seed** (verb):
To copy an example into place. The example stays upstream; the copy is the
machine's.

**borrow**:
To copy chosen paths out of a provider document into the runtime overlay. The
provider keeps ownership of the data; it is borrowed fresh on every build rather
than copied into base.
_Avoid_: take, lift, extract, override

**borrow spec**:
`config/borrow.yaml` — the whole policy surface, a `borrow:` map of rule blocks.
Each block maps a dotted `path` to its **mode**, or to an **operation** map when
the path needs more than a mode; a **provider rule** is complete, `default` is
the fallback when a provider has none, and standard YAML merging may construct a
block without changing that. There is no yq program to write.
_Avoid_: take spec, lift spec, override, patch

**default rule**:
The `borrow.default` block — the fallback rule for any known provider with no
block of its own.
_Avoid_: global block, base rule, fallback layer

**provider rule**:
A `borrow.<name>` block — that provider's complete rule, replacing `default`
wholesale rather than merging with it. `{}` borrows nothing.
_Avoid_: per-provider take, override list

**mode**:
How a borrow rule lands: `replace` (the subscription's value wins wholesale) or
`union` (lists concatenate, subscription entries first, then base's, deduped;
maps shallow-merge). There is no `keep` — base is already the fallback.
_Avoid_: strategy, merge type

**operation**:
A long-form entry in a borrow rule: a map with `mode` plus an optional `to`
destination path for the borrowed value. The single `path: mode` line is its
shorthand.
_Avoid_: transform, directive, action

**overlay**:
What the borrow spec borrowed out of one provider document
(`~/.local/state/mihomo/overlay.<provider>.yaml`), merged last so it wins over
base and providers.
_Avoid_: override, patch

**provider**:
One `proxy-providers` block: an airport subscription, defined in
`user/providers.yaml`.
_Avoid_: airport, subscription

**active**:
The `active:` list in `user/providers.yaml` — which provider blocks are emitted.
Unset means every block is. `mio switch <name>` rewrites it.
_Avoid_: enabled, selected

**runtime**:
`~/.local/state/mihomo/runtime.yaml` — the document mihomo is launched with,
rebuilt by `mio build`. It contains the subscription token, so it lives outside
the repository.
_Avoid_: config, final config

**subscription**:
The airport's URL, which carries a personal token. Only ever in
`user/providers.yaml`.
_Avoid_: provider, feed

**fallback** (retired):
A resolver that used to sit in `user/providers.yaml` and answer before the first
subscription fetch. Base's `dns:` answers that window now. If old commits
mention a fallback layer, this is what it was.

## rex

**edge hand-off**:
The pair of settings that lets one key mean both "next nvim window" and "next
Rex pane". nvim keeps ctrl+hjkl while it has a window to move to, then hands the
key back to Rex at the edge (smart-splits.nvim with its Rex backend); Rex only
yields the key while the program is in `CLAIMANTS`, in
`rex/.config/rex/smart_focus.lua`. Two halves of one decision: joining the list
without the hand-back traps the key in a pane, and the hand-back without the
list never runs. Both halves stop at the edge rather than wrapping: `wrap =
false` in Rex, `move.at_edge = "stop"` in nvim.
_Avoid_: passthrough, key forwarding

**claimant**:
A program in `CLAIMANTS` — it claims ctrl+hjkl instead of Rex taking the key to
move the focus. Every other program never sees the key.
_Avoid_: allowed program, exception, keeper
