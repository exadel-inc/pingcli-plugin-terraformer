# pingcli-plugin-terraformer

A Go CLI plugin for `pingcli` that exports PingOne environment resources into Terraform HCL or Terraform JSON configuration files.

## What this repo is

Schema-driven export engine. YAML definitions in `definitions/pingone/` declare how each PingOne API resource maps to Terraform attributes. A generic Go processing engine (`internal/core/`) reads those definitions at runtime using reflection and produces a format-agnostic intermediate representation. Two output formatters convert that to files.

The key invariant: **standard resources require zero Go code** — only a YAML definition. Custom Go handlers exist only for genuinely complex transformations (multi-field correlation, deep JSON traversal).

## Key directories

| Path | Purpose |
|------|---------|
| `definitions/pingone/` | YAML resource definitions (embedded at compile time) |
| `internal/core/` | Processing engine: processor, orchestrator, transforms, custom handlers |
| `internal/formatters/` | Output formatters: `hcl/` and `tfjson/` |
| `internal/platform/pingone/` | PingOne API client + resource handlers (single flat package) |
| `internal/schema/` | Schema types, loader, registry, validator |
| `internal/graph/` | Dependency graph (topological sort, cycle detection) |
| `internal/utils/` | Sanitization utilities — always use these, never inline |
| `contributing/` | Architecture and developer guide docs |

## Architecture and conventions

See `contributing/ARCHITECTURE.md` for the full system design and processing pipeline.
See `contributing/DEVELOPER_HANDBOOK.md` for workflows (adding resources, platforms, formats).

Critical rules that agents must know:
- `source_path` in YAML uses **Go struct field names** (`Environment.Id`), not JSON tags (`environment.id`)
- Name sanitization must use `utils.SanitizeResourceName()`, `SanitizeMultiKeyResourceName()`, or `SanitizeVariableName()` — never inline
- All PingOne resource handlers live in `internal/platform/pingone/` — no sub-packages
- A new resource is a YAML definition plus, where it needs one, a Go handler. Adding one also
  means editing existing files: `definitions/embed.go` (the `go:embed` directive lists each
  directory, so a new subdirectory is not embedded until it is added there),
  `contributing/RESOURCE_COVERAGE.md`, and a `.changelog/` entry. Expect to touch those.
- Formatters must not import `internal/graph/` — references are resolved in the orchestrator before formatters run
- The `__depends_on` sentinel key is how custom handlers emit runtime `depends_on` entries

## When the SDK does not cover a resource

`pingone-go-client` does not expose every PingOne API. At v0.13.x its `APIClient` carries only
ConfigurationManagement, DaVinci\*, DirectoryTotalIdentities, Environments and FlowPolicies.
Resource work is regularly scoped against APIs it has never shipped, so **"the SDK has no
`XyzApi`" is an expected condition, not a reason to stop.**

Preference order:

1. Use the SDK method if one exists.
2. If it does not, call the PingOne REST endpoint directly through the client's authenticated
   HTTP client, with a response struct defined locally in the handler. This is permitted — it
   does not require sign-off.
3. Only stop and ask if the endpoint itself is unknown or undocumented, or the work needs a
   credential this repository does not have.

Do not add a second SDK (for example `pingone-go-sdk-v2/management`) to reach an API. It brings
its own auth and client wiring, and the method names in that module are not the ones this repo's
client exposes.

A direct-HTTP handler reaches the base URL and client through the existing config, as
`listFlowIDs` in `resource_flow.go` does — that one works around an SDK unmarshal bug rather than
a missing API, but it is the shape to copy:

```go
cfg := c.apiClient.GetConfig()
base, err := cfg.ServerURLWithContext(ctx, "")
req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
resp, err := cfg.HTTPClient.Do(req)
defer func() { _ = resp.Body.Close() }()
```

Say in a comment on the handler why the SDK is not used, so the next reader knows it was a
deliberate choice and when it can be reverted.

## Lint

CI runs `golangci-lint` with `errcheck` enabled. On pull requests it reports only newly
introduced findings, so the gate is about the code you add. Two idioms account for almost
every failure:

- **Closing a response body.** Discard the error explicitly; a bare `defer resp.Body.Close()`
  is flagged.

  ```go
  defer func() { _ = resp.Body.Close() }()
  ```

- **Writing to a test response.** `fmt.Fprintf`/`fmt.Fprint` return an error that `errcheck`
  counts, including in `httptest` handlers.

  ```go
  _, _ = fmt.Fprintf(w, `{"id":%q}`, id)
  ```

Run `golangci-lint run ./...` before opening a pull request. `main` currently carries three
pre-existing findings; `only-new-issues` keeps those from failing your branch.

## Build, test, and verification

See the `Makefile` for the full target list, and `contributing/DEVELOPER_HANDBOOK.md` for when to run what.

Quick reference:
- `make test` — unit tests (no live env required, ~5 min)
- `make vet` — go vet
- `go fmt ./...` — formatting
- `go run ./tools/validate-definitions definitions/` — validate YAML definitions

## Test conventions

See `contributing/DEVELOPER_HANDBOOK.md`.

## Commit conventions

See `contributing/pr-checklist.md`.
