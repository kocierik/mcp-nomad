# Changelog

All notable changes to this project are documented here. This project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.5.0] — 2026-12-28

This release fixes tools that acted on the wrong target, lost data or returned empty fields. Upgrading is recommended.

### Upgrading from 0.4.x

- **Variables:** tokens used with `create_variable` need `read` as well as `write` on the path, except with `cas: 0`.
- **TLS:** check `NOMAD_CACERT`, `NOMAD_CLIENT_CERT` and `NOMAD_CLIENT_KEY`. The server no longer starts if a file is missing or invalid.
- **Drain:** use `deadline: 0`, or omit it, for no deadline. `-1` is rejected.
- **Secrets:** `get_job` now returns task `Env`, which may contain secrets. Restrict the `NOMAD_TOKEN` policy if the assistant must not see them.
- **Namespaces:** `run_job` now uses `NOMAD_NAMESPACE` for jobs that do not name a namespace. Before, they went to `default`.
- **Scripts reading JSON results:** some keys were renamed, `eligibility_node` returns a message, and `get_job_summary` returns only the summary fields, with `JobID` instead of the empty `ID`. See Changed and Fixed.

### Security

- Build with Go `1.26.12` (was `1.26.2`), which fixes known vulnerabilities in the Go standard library.
- `-read-only` no longer returns the `SecretID` of ACL tokens. `get_variable` still returns variable values.
- An unreadable or invalid `NOMAD_CACERT`, `NOMAD_CLIENT_CERT` or `NOMAD_CLIENT_KEY` stops the server at startup instead of being ignored. The client certificate and key must be set together.
- `NOMAD_SKIP_VERIFY` accepts the same boolean values as the Nomad CLI, such as `1`. An invalid value stops the server.
- The Nomad token is replaced safely when `bootstrap_acl_token` runs while other HTTP requests are in progress.

### Fixed

- `drain_node` sent its deadline in seconds where Nomad expects nanoseconds, so allocations were stopped at once. `0` or omitted means no deadline; negative values, which Nomad treats as a forced drain, are rejected.
- IDs and names are escaped in Nomad API paths. Before, `stop_job` on `app#1` stopped `app`. Paths with `.` or `..` segments are rejected.
- `create_variable` keeps the other keys of an existing variable instead of deleting them. It now needs `read` permission on the path, except with `cas: 0`.
- `create_namespace` refuses to overwrite an existing namespace. Before, it erased its quota, metadata and capabilities.
- `run_job` uses `NOMAD_NAMESPACE` when the job does not name a namespace.
- `stop_job` returns an error when the job does not exist, instead of an empty success.
- `scale_job` rejects fractional counts instead of rounding them down.
- `drain_node` with `enable: false` makes the node eligible for scheduling again, like the Nomad CLI.
- `list_jobs` returns the real `JobModifyIndex` and the `Namespace` of each job. `get_job_summary` returns `JobID`, `Namespace` and the `Unknown` count.
- The allocation logs resource shows `stdout` and `stderr` of every task, instead of `stderr` of an arbitrary one.
- Prompts use the `user` role instead of `system`, which MCP does not define.
- `create_sentinel_policy` sends the scope, enforcement level and policy code, which were dropped.
- `get_job` and the job spec and history resources return the job exactly as Nomad sends it. Before, they failed on templates with a `wait` block and dropped fields such as `Namespace`, `Version` and `Constraints`. Task `Env` is now included.
- `list_deployments`, `get_deployment`, `get_job_services`, ACL roles and policies, and the node resources resource no longer return empty or zero fields.
- `list_nodes` applies its `status` filter, and nodes show `SchedulingEligibility`.
- `eligibility_node` returns a confirmation message instead of an empty node.
- `list_volumes` lists host and CSI volumes with their ID and type; `list_volumes` and `get_volume` accept `type`, and all volume tools use `namespace`.
- `get_allocation_logs` returns the last 100 lines by default instead of the whole log.
- Tools without required arguments can be called without `arguments`.
- `run_job` accepts JSON already wrapped as `{"Job": {...}}`.
- `create_acl_role` and `create_acl_token` accept several policies as a list or a comma-separated string.
- Source, `go install` and npm builds report their real version instead of `0.3.2`.

### Changed

- Updated `github.com/mark3labs/mcp-go` to `v1.10.0`.
- JSON keys that were always empty are renamed to match Nomad: `job_id` to `JobID` and `task_groups` to `TaskGroups` in deployments, `create_index` and `modify_index` to `CreateIndex` and `ModifyIndex` in ACL roles and policies, `Parameterized` to `ParameterizedJob` in jobs.

### Removed

- `follow` in `get_allocation_logs`, which always timed out, and `detach` in `run_job`, which had no effect. Clients that still send them are not rejected.
- The `resources.subscribe` capability, which was announced but never implemented.
- Unused exported Go functions and types.

## [0.4.0] — 2026-11-04

### Security

- HTTP transports require a separate `MCP_TOKEN` before connecting to Nomad. Missing or invalid bearer credentials are rejected; the MCP bearer is never forwarded as a Nomad ACL token.
- HTTP listeners bind to loopback by default. Origin validation uses exact canonical origins, including standard ports and IPv6 loopback, and rejects ambiguous or malformed headers.
- Variable CAS inputs are validated without lossy numeric coercion. Explicit CAS zero is never silently downgraded to an unconditional operation.
- Resolved all 15 Dependabot / `pnpm audit` findings in the local MCP Inspector stack (`scripts/inspector`) with same-major overrides for `zod`, `vite`, `source-map-js`, `hono`, `@hono/node-server` and `fast-uri`. The tool is pinned to pnpm 10, because pnpm 11+ no longer reads `package.json` overrides, and `run.sh` now builds the whole `main` package.

### Fixed

- Decode variable `Items` and metadata from Nomad responses, put CAS in query parameters, and reject unsupported variable lock operations before sending requests.
- Decode job history from the `Versions` response envelope and preserve namespace and region query handling.
- Embed README and LICENSE in installed binaries, validate resource URIs and namespaces, and report a consistent server version and stable startup time.
- Share npm CLI and programmatic binary resolution across all six supported platforms, including Windows `.exe` filenames.

### Added

- Explicit `-read-only` mode, tool safety annotations, and structured JSON results with output schemas and legacy text fallback. Code Mode orchestration remains client-side.
- Regression tests for Nomad contracts, HTTP authentication and origins, embedded resources, MCP tool discovery/calls, and npm launcher resolution.
- Opt-in live tests (`make test-live`, `NOMAD_INTEGRATION_ADDR`) and a CI job running them against a disposable, checksum-verified Nomad server.
- Documentation for HTTP ingress authentication and origin validation semantics:
	- separate `MCP_TOKEN` vs `NOMAD_TOKEN`
	- required `Authorization: Bearer` for HTTP transports
	- strict `MCP_ALLOWED_ORIGINS` parsing and canonical default-port matching
	- loopback defaults and Inspector origin guidance (`localhost:6274` / `127.0.0.1:6274`)
- Documentation of variable CAS semantics (omitted vs explicit zero), unsupported `lock_operation`, and structured tool output envelopes (`{ "items": [...] }`) with text fallback behavior.
- Documentation of Code Mode scope as client-side MCP tool orchestration only.

### Changed

- Updated `github.com/mark3labs/mcp-go` to `v1.5.0` and aligned build-time version injection with MCP initialization and system resources.
- README and development docs now use `go run .` for local execution and no longer document a nonexistent `-nomad-addr` flag.
- `Makefile` test targets now cover root and key packages (`.`, `utils`, `types`, `tools`, `prompts`, plus `test/unit`).
- `Makefile docker-run` now binds HTTP transport on `0.0.0.0` explicitly and forwards `NOMAD_ADDR`, `NOMAD_TOKEN`, `MCP_TOKEN`, and `MCP_ALLOWED_ORIGINS` from the caller environment.
- CI test workflow now runs the npm launcher test command and configures Node.js in the test job while keeping Go pinned at `1.26.2`.
- CI uses golangci-lint v2 (migrated configuration) and a pinned gosec release instead of `@master`, with GitHub Actions updated off the deprecated Node 20 runtime. The previously failing lint and security jobs now pass locally.
- Renamed `types.NodeResourcesDetail` CPU fields to `CPU`, `CPUShares` and `TotalCPUCores`; JSON field names are unchanged.

## [0.3.0] — 2026-05-03

### Security

- Resolved Dependabot / `pnpm audit` findings for the local **MCP Inspector** stack under `scripts/inspector`: upgraded `@modelcontextprotocol/inspector` to **0.21.x** and applied **`pnpm.overrides`** so transitive dependencies (for example `minimatch`, `path-to-regexp`, `qs`, `body-parser`, `ajv`, `brace-expansion`, `diff`) resolve to patched versions.
- Go module graph checked with **govulncheck** (no vulnerabilities reported for this release at scan time).

### Changed

- **Dependabot** now also tracks the **npm** manifest in `scripts/inspector` (weekly), alongside `gomod` at the repository root.
- **`scripts/inspector/run.sh`**: install with **pnpm** (aligned with `pnpm-lock.yaml`), resolve the inspector directory via the script path, and invoke **`mcp-inspector`** via `pnpm exec`.

## [0.2.9] — 2026-05-02

### Added

- TLS for the Nomad HTTP client via `NOMAD_CACERT`, `NOMAD_SKIP_VERIFY`, and `NOMAD_TLS_SERVER_NAME`.
- Documentation for MCP transports: **stdio** (default), **sse**, and **streamable-http** (including Inspector URLs for local HTTP).
- Stronger allocation-related tooling and namespace handling across Nomad MCP tools.
- `context.Context` threaded through Nomad client calls; canonical `Authorization: Bearer` handling and clearer HTTP error paths.
- Unit tests and refactors around effective namespace resolution in prompts.

### Changed

- Build pipeline uses a patched Go toolchain (`go.mod` version alignment).
- Dependency: `github.com/mark3labs/mcp-go` updated from v0.43.2 through **v0.49.0** (series of bumps).
- Build scripts and auxiliary configuration refreshed.

### Contributors

Thanks for community pull requests merged since [v0.2.8](https://github.com/kocierik/mcp-nomad/releases/tag/v0.2.8):

- [@zw5](https://github.com/zw5) — [PR #39](https://github.com/kocierik/mcp-nomad/pull/39) (patched Go toolchain builds).
- Patrick B. ([@Theragus](https://github.com/Theragus)) — [PR #36](https://github.com/kocierik/mcp-nomad/pull/36) (Nomad TLS environment variables).

Sequential `github.com/mark3labs/mcp-go` upgrades after v0.2.8 were proposed and landed via Dependabot pull requests merged by maintainers/GitHub Actions: [#28](https://github.com/kocierik/mcp-nomad/pull/28), [#29](https://github.com/kocierik/mcp-nomad/pull/29), [#30](https://github.com/kocierik/mcp-nomad/pull/30), [#31](https://github.com/kocierik/mcp-nomad/pull/31), [#33](https://github.com/kocierik/mcp-nomad/pull/33), [#34](https://github.com/kocierik/mcp-nomad/pull/34), [#37](https://github.com/kocierik/mcp-nomad/pull/37), [#38](https://github.com/kocierik/mcp-nomad/pull/38).

## [0.2.8] — 2026-02-16

### Added

- Expanded testing infrastructure and CI/CD workflow coverage.

### Changed

- Dependency: `github.com/mark3labs/mcp-go` updated across the **v0.42.x → v0.43.x** range (see git history for individual bumps).

### Contributors

Automated bumps from Dependabot, merged via pull requests [#24](https://github.com/kocierik/mcp-nomad/pull/24), [#25](https://github.com/kocierik/mcp-nomad/pull/25), [#26](https://github.com/kocierik/mcp-nomad/pull/26).

## [0.2.7] — 2025-10-28

### Fixed

- Handle null timestamp fields from the Nomad API when parsing responses.

### Changed

- Dependency: `github.com/mark3labs/mcp-go` updated (v0.41.x → v0.42.0).

### Contributors

Dependabot proposals merged as [#20](https://github.com/kocierik/mcp-nomad/pull/20), [#21](https://github.com/kocierik/mcp-nomad/pull/21). Timestamp parsing fix tracked as [#23](https://github.com/kocierik/mcp-nomad/pull/23).

## [0.2.6] — 2025-10-02

Maintenance and dependency updates; see [git compare](https://github.com/kocierik/mcp-nomad/compare/v0.2.5...v0.2.6) for commit-level detail.

### Contributors

- Nick Wales ([@nickwales](https://github.com/nickwales)) — [PR #17](https://github.com/kocierik/mcp-nomad/pull/17) (`httpServer` bound to `0.0.0.0`).
- Austin Culter ([@ChefAustin](https://github.com/ChefAustin)) — [PR #8](https://github.com/kocierik/mcp-nomad/pull/8) — *fix: namespace* (merged 2025-06-20 on GitHub). Addresses namespace-related Nomad API usage in `client` and MCP tooling. Included from [v0.2.5](https://github.com/kocierik/mcp-nomad/releases/tag/v0.2.5).

Dependabot merges in this timeframe include [#12](https://github.com/kocierik/mcp-nomad/pull/12) through [#18](https://github.com/kocierik/mcp-nomad/pull/18) plus [#15](https://github.com/kocierik/mcp-nomad/pull/15).

---

[Unreleased]: https://github.com/kocierik/mcp-nomad/compare/v0.5.0...HEAD
[0.5.0]: https://github.com/kocierik/mcp-nomad/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/kocierik/mcp-nomad/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/kocierik/mcp-nomad/compare/v0.2.9...v0.3.0
[0.2.9]: https://github.com/kocierik/mcp-nomad/compare/v0.2.8...v0.2.9
[0.2.8]: https://github.com/kocierik/mcp-nomad/compare/v0.2.7...v0.2.8
[0.2.7]: https://github.com/kocierik/mcp-nomad/compare/v0.2.6...v0.2.7
[0.2.6]: https://github.com/kocierik/mcp-nomad/compare/v0.2.5...v0.2.6
