# dotfiles

Stowed configuration packages. The packages whose vocabulary is load-bearing get
a section here; the rest use plain English.

## mihomo

**base**:
The local native mihomo config without providers — ports, TUN, sniffer,
`dns:`, groups and rules. Lives as `base.yaml` in the mio configuration
directory and keeps `proxy-providers: {}` so a build installs the selected
provider.
_Avoid_: template, main config

**cache**:
The document mihomo fetches for a provider and keeps at the native `path` named
by that provider, usually
`~/.config/mihomo/proxy_providers/<name>.yaml` — the airport's own config. The
input to the provider's import policy.
_Avoid_: provider, provider file

**example**:
A file shipped with the binary or repository that `mio init` copies into place
as `base.yaml`, `providers.yaml` or `mio.yaml`. After the copy, the file is that
machine's to edit.
_Avoid_: template

**seed** (verb):
To copy an example into place without overwriting an existing file. `mio init`
seeds the missing files in the mio configuration directory.
_Avoid_: template

**provider**:
One `proxy-providers` block in `providers.yaml`: the subscription and its own
`x-mio.import` policy.
_Avoid_: airport, subscription

**subscription**:
The airport's URL, which carries a personal token. Only ever in
`providers.yaml`.
_Avoid_: provider, feed

**policy**:
A provider's `x-mio.import` mapping. Each entry is an import rule mapping a
dotted path to a mode. An absent policy or an empty mapping imports nothing.
_Avoid_: take spec, override, patch

**import rule**:
One entry in a provider's import policy: a dotted path, a mode and optional
`required: true`. Omitting a path disables that import.
_Avoid_: directive, transform, action

**mode**:
How an import rule combines the provider value with base. `merge` recurses
through mappings, keeps local-only keys and concatenates lists with provider
entries first, then local entries, keeping the first structurally equal value.
`replace` copies the provider value wholesale, so local-only descendants
disappear.
_Avoid_: strategy, merge type, keep

**selection**:
The provider recorded for the next ordinary start. Only
`mio provider switch NAME` changes it.
_Avoid_: enabled, selected

**deployment**:
The provider and generation recorded for the running process. Selection and
deployment are distinct. A temporary `mio start --provider NAME` changes the
deployment and leaves the selection intact.

**generation**:
One immutable built runtime stored under
`~/.local/state/mio/generations/NNNNNNN/runtime.yaml`. State references the
current and previous generations.
_Avoid_: build, version

**runtime**:
The document mihomo is launched with. A build assembles it from base, one
provider cache and that provider's import policy. It lives as a generation
outside the repository because it contains the subscription token.
_Avoid_: config, final config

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
