# CLAUDE.md — protokit

## Project Context

Shared proto analysis toolkit for building protoc plugins, and the home of the generators built on it. The root module holds language-agnostic utilities. Each generator lives in its own nested Go module and keeps only target-specific code. The plan to pull shared layers up from the generators is panyam/protokit#2.

## Build & Test

```bash
make build    # go build in every module (root, dal, wasmjs, lean, rt, mcp, mcp/gosdk, trpc, trpc/servicekit)
make test     # go test in every module
make lint     # go vet in every module
make tidy     # go mod tidy, including the unreleased fixture modules
make buf      # regenerate the annotation protos' Go code
make test-dal-integration   # rebuild dal plugins, regenerate dal/tests fixtures, run them
make test-lean-integration  # rebuild protoc-gen-lean, regenerate lean/tests fixtures, run the round trips
make test-mcp-integration   # rebuild protoc-gen-mcp, regenerate mcp/tests, run the parity tests
make test-trpc-integration  # rebuild protoc-gen-trpc, regenerate trpc/tests, run the parity tests
make fuzz-mcp FUZZTIME=5m   # fuzz mcp tool argument decoding. go test runs only the seeds
```

- CI is local-ci (panyam/ci-actions): every CI command lives in `scripts/ci.sh`. `make ci` runs all groups, `make ci-go` / `make ci-ts` one each. Workflows only set up tools and call `make ci-<group>`. Run `make hooks` once per clone to install the pre-push hook. CI fails on any Go file gofmt would change, generated ones included.
- `go.work` ties the modules together, so generators build against the local root.
- Generated code comes from the generators. Regenerate it, never edit it by hand.
- Releases go through dagbump (`.dagbump.yaml`). The root, dal, wasmjs, lean, rt, mcp, mcp/gosdk, trpc, trpc/servicekit and the wasmjs runtime npm package share one version: tags `vX`, `dal/vX`, `wasmjs/vX`, `lean/vX`, `rt/vX`, `mcp/vX`, `mcp/gosdk/vX`, `trpc/vX` and `trpc/servicekit/vX`.

## Modules

| Path | Module | What |
|---|---|---|
| `.` | `github.com/panyam/protokit` | Shared utilities (below) |
| `dal/` | `github.com/panyam/protokit/dal` | DAL generators (GORM, Datastore). See `dal/CLAUDE.md` |
| `wasmjs/` | `github.com/panyam/protokit/wasmjs` | WASM bindings and TS clients, plus the `runtime/` npm package |
| `lean/` | `github.com/panyam/protokit/lean` | `protoc-gen-lean`: protobuf-free Go structs with wire encoding on `rt`. See `lean/README.md` |
| `rt/` | `github.com/panyam/protokit/rt` | Wire runtime that lean's generated code imports. No requirements, standard library only. CI checks both |
| `mcp/` | `github.com/panyam/protokit/mcp` | `protoc-gen-mcp`: MCP servers from proto services, through `mcp/runtime` and an adapter per MCP library. The generator and runtime never import one. See `mcp/README.md` |
| `mcp/gosdk/` | `github.com/panyam/protokit/mcp/gosdk` | The `mcp/runtime` adapter for the official go-sdk. Its own module. Elicitation and sampling go through multi round-trip requests, so handlers re-run |
| `trpc/` | `github.com/panyam/protokit/trpc` | `protoc-gen-trpc`: tRPC v11 procedures from proto services, through `trpc/runtime`. Its codec flattens oneofs into discriminated unions. Subscriptions can resume, `input_body`/`output_body` send bare arrays and maps, and `variants` adds gRPC and Connect forwarders. See `trpc/README.md` |
| `trpc/servicekit/` | `github.com/panyam/protokit/trpc/servicekit` | The `trpc/runtime` adapter for servicekit's `trpc` router. Its own module, so only its users pull in servicekit |
| `dal/tests`, `lean/tests`, `mcp/tests`, `trpc/tests`, `rt/conformance`, `wasmjs/examples` | not released | Integration fixtures and examples. `rt/conformance` checks `rt` against protowire |

## Naming

- Proto packages are `protokit.<generator>.v1`, in `<generator>/protos/protokit/<generator>/v1/`. Generated Go goes to `<generator>/protos/gen/`. mcp is the exception: its package is still `mcp.v1`, in `mcp/protos/mcp/v1/`, so protos written for mcpkit compile unchanged (panyam/protokit#37).
- Proto directories are `protos/`, plural, everywhere.
- npm packages are `@panyam/protokit-<generator>-runtime`.
- Plugin binaries keep the `protoc-gen-<x>` names.

## Buf

The root `buf.yaml` is one workspace for every annotation module. `buf push` publishes `buf.build/protokit/core` (from `protos/`, shared `protokit.core.v1` annotations such as `value` and `nullable`), `buf.build/protokit/dal`, `buf.build/protokit/wasmjs`, `buf.build/protokit/mcp` and `buf.build/protokit/trpc`.

## Package Structure

```
protokit/
├── names/       # Naming conventions. SnakeCaser matches GORM, for dal columns and mcp names (#39, #42)
├── fields/      # Proto field introspection (map, repeated, optional, numeric)
├── messages/    # Message/enum introspection (nested, oneof, fully qualified names)
├── packages/    # Package info extraction, import deduplication, path calculation
├── wellknown/   # Language-agnostic well-known type registry
├── wire/        # Wire-format decoding helpers for reading option bytes
├── rpcstatus/   # Finds a gRPC status or connect error in an error, importing neither. rpcstatustest fakes both
├── catalog/     # Lists the messages and enums files declare, nested ones included
├── check/       # Finds schema shapes a generator can't emit, such as value fields that loop
├── core/        # Reads the protokit.core.v1 annotations (IsValue, IsNullable, EmbedsValue)
├── emit/        # Plans output files, creates them on the plugin, names them from proto paths
├── filter/      # Include/exclude rules for packages, services, methods and messages, with hooks
├── graph/       # Source/target message index: lookups, converter checks, missing types
├── golang/      # Go-target layers: only Go generators use these
│   ├── gotypes/ # Proto field to Go type, with hooks for message names and well-known types
│   ├── convert/ # Builds Go conversion code between two message shapes
│   └── connectgo/ # The connect.Spec expression and v2 import rewrite the Connect forwarders use
└── testutil/    # In-memory proto descriptor builders for testing
```

## Key Design Decisions

- **Package-level functions where possible.** `graph.Index` is the exception: it indexes pairs once and answers lookups.
- **Language-agnostic at the root.** Root packages hard-code no Go, TS or SQL types, and plugins register their own mappings. Go-target code lives under `golang/`.
- **Generators don't copy root helpers.** dal and wasmjs call `names` and `wellknown` directly, and keep only target-specific naming and mappings.
- **Sole dependency**: `google.golang.org/protobuf` — no other external deps. `rt` is its own module with none, so code that imports just `rt` pulls no other module and links no protobuf.
- **Generic test helpers** — `testutil.TestMessage.Options` uses `*descriptorpb.MessageOptions` so any plugin can set its own extensions

## Dependencies

- `google.golang.org/protobuf` (protogen, descriptorpb, pluginpb)

## Consumers

- `wasmjs/` — WASM bindings + TypeScript client generation
- `dal/` — Data Access Layer code generation (GORM, Datastore)
- `trpc/` — tRPC procedures. trpc/runtime uses `rpcstatus`, and so does mcp/runtime
- mcpkit — its adapter implements `mcp/runtime`. Its `experimental/ext/protogen` predates `mcp/` and is deprecated in phase 4 of #37
