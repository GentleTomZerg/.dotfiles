# Go architecture

[CLI contract](SPEC.md) · [Decision record](../../docs/adr/0002-mio-go-rewrite.md)

Build one short-lived executable from the independent module
`github.com/GentleTomZerg/.dotfiles/mio`, rooted at `mio/`. The old shell
implementation stays in `mihomo/` untouched until cutover. Favor maintainability, reliable
failure handling and fewer shell dependencies, in that order. Keep application
policy visible in Go functions. Introduce packages when the first workflow
needs them. The signatures below illustrate boundaries and may evolve during
the [platform experiments](migration.md#phase-0--verify-external-behavior).

## Dependency map

```mermaid
flowchart TD
  main["cmd/mio"] --> cli
  main --> app
  cli --> app
  app --> config
  config --> overlay
  app --> subscription
  subscription --> config
  subscription --> mihomo
  app --> mihomo
  app --> state
  app --> health
  app --> platform
  health --> mihomo
```

| Directory under mihomo | Responsibility and boundary |
| --- | --- |
| `cmd/mio` | Construct adapters manually, install signal cancellation and translate the final result to an exit code. |
| `internal/cli` | Cobra commands, flags, shell code, human output and JSON. Defer loading needed inputs until command execution so help, init and doctor work on a fresh machine. |
| `internal/app` | One App with separate files for start, restart, stop, switch, reload, status and recovery. Decide ordering, timeouts, rollback and selection. |
| `internal/config` | Load settings and provider catalog, parse native YAML, assemble a runtime and derive endpoints. Keep loading separate from Build. |
| `internal/overlay` | Parse paths, validate rules, apply immutable transformations and return a report. Independent of mihomo and I/O. |
| `internal/subscription` | Read cache snapshots and coordinate isolated preparation through mihomo. Own no periodic updater. |
| `internal/mihomo` | Binary validation, direct process control, controller requests and capability checks. Return observations and classified errors. |
| `internal/health` | Bounded readiness and proxy checks with structured results. App decides whether to roll back. |
| `internal/state` | Lock, journal, DNS record, generation storage and atomic file replacement. Use real temporary directories in tests. |
| `internal/platform` | OS-specific process identity, privilege and DNS primitives. Separate Darwin and Linux implementations by Go filename suffix. |

Keep dependency arrows one-way. Concrete adapters satisfy interfaces implicitly.
Keep domain data with its owner. For example, app can accept a
`mihomo.Instance` without requiring mihomo to import app. Lower layers return
values and errors. Only cli formats terminal output.

## Pure transformations

Use typed Go settings for fields mio owns. Keep native base and provider
documents as YAML nodes so unknown upstream fields survive. Decode just the
values needed for a decision. A stable traversal order makes reports and tests
repeatable. Treat source documents as immutable, including alias targets.

```go
// internal/overlay
type Mode string

const (
    Merge   Mode = "merge"
    Replace Mode = "replace"
)

type Rule struct {
    Path     []string
    Mode     Mode
    Required bool
}

type Change struct {
    Path, Outcome, Reason string
    Mode                  Mode
}

type Report struct { Changes []Change }

func Apply(base, source *yaml.Node, rules []Rule) (*yaml.Node, Report, error)
```

The parser normalizes short and long forms into the same Rule. Apply returns
partial diagnostics even if a required path fails. The [configuration rules](configuration.md)
define how to handle missing paths and nested conflicts.

```go
// internal/config
type Provider struct {
    Name       string
    Definition *yaml.Node
    Imports    []overlay.Rule
}

type BuildInput struct {
    Base, Subscription *yaml.Node
    Provider           Provider
}

type BuildResult struct {
    Runtime []byte
    Report  overlay.Report
}

func Build(in BuildInput) (BuildResult, error)
```

Build takes one parsed snapshot, strips private extension data, applies rules,
installs the selected native block and serializes the result. Reuse its report
for explain. No network, process, clock, environment or path discovery inside
Build or Apply. Use a nil subscription for an absent cache.

## Side effects and orchestration

Define small interfaces at the consumer in app. Pass concrete settings,
a concrete state store and explicit adapters to a constructor. Avoid global
mutable settings. Capture a process instance with verified identity and pass
it through stop and reload so the adapter can recheck before acting.

```go
// internal/app, illustrative boundaries
type Process interface {
    Inspect(context.Context) (mihomo.Instance, error)
    Start(context.Context, string) (mihomo.Instance, error)
    Stop(context.Context, mihomo.Instance) error
}

type Controller interface {
    Reload(context.Context, mihomo.Instance, string) error
}

type Validator interface {
    Validate(context.Context, string) error
}

type SubscriptionManager interface {
    Ensure(context.Context, config.Provider) (subscription.Snapshot, error)
}

type HealthChecker interface {
    Check(context.Context, health.Target) (health.Report, error)
}

type DNSManager interface {
    Capture(context.Context) (platform.DNSRecord, error)
    Apply(context.Context, platform.DNSRecord) error
    Restore(context.Context, platform.DNSRecord) error
}
```

The application records a captured DNS change before applying it. Snapshot
contains parsed data and freshness information. A missing managed process is
a normal inspection outcome. Keep foreign and unverifiable identities distinct.
Use concrete cache reads in offline commands so those paths never call Ensure.

```go
type StartOptions struct { Provider string }

func (a *App) Start(ctx context.Context, opts StartOptions) error
func (a *App) Restart(ctx context.Context, opts StartOptions) error
func (a *App) Switch(ctx context.Context, name string) error
func (a *App) Reload(ctx context.Context) error
func (a *App) Stop(ctx context.Context) error
func (a *App) Recover(ctx context.Context) error
func (a *App) Status(ctx context.Context) (Status, error)
```

Share private preparation, activation and recovery functions. Each public
mutation takes the lock once. Calling public Stop and Start inside Switch
would lock twice and stop the last working process too early. See the
[lifecycle contract](lifecycle.md) for the exact order.

## Errors, cancellation and output

Wrap operation context with `fmt.Errorf` and `%w`. Use `errors.Is` for
categories that change behavior such as missing provider, stopped process,
busy lock and unhealthy deployment. Preserve the original and recovery errors
on double failure. Redact sensitive arguments before wrapping them. A health
report can contain failed checks even when the inspection itself succeeded.

Pass contexts through downloads coordinated with mihomo, probes and waits.
Cancellation stops preparation and starts bounded cleanup after mutation.
Give cleanup its own deadline. Keep the long-lived child independent of the
short-lived CLI context. Avoid exit calls outside main so deferred cleanup runs.

Use standard `log/slog` for optional diagnostics to stderr. Limit retained
runtime logs by size and count. Treat raw child logs as private and filter
secrets before display. No persistent mio debug log by default.

## Dependency budget

Use Cobra, YAML v3 and the standard library. Add `golang.org/x/sys` where
platform primitives require it. Keep the composition root explicit. No
framework for dependency injection, shell pipelines for YAML or HTTP, or
repository-wide Go module. Production dependencies include mihomo, scoped
privilege elevation and necessary OS utilities. Test fixtures and the previous
shell implementation may still use their existing tools during migration.
