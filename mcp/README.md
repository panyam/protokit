# protoc-gen-mcp

`protoc-gen-mcp` turns annotated proto services into MCP servers. Each rpc you annotate becomes
an MCP tool, resource, resource template or prompt. The generated Go code calls
`github.com/panyam/protokit/mcp/runtime`, never an MCP library. A small adapter connects the
runtime to the library you use, so one generated package works with mcpkit, the official go-sdk
or any other library with an adapter.

The generator came from mcpkit's `experimental/ext/protogen`. panyam/protokit#37 has the plan for
the move.

## Annotate a service

```proto
import "mcp/v1/annotations.proto";

service BookService {
  option (mcp.v1.mcp_service) = { namespace: "books" };

  // SearchBooks finds books matching a query.
  rpc SearchBooks(SearchBooksRequest) returns (SearchBooksResponse) {
    option (mcp.v1.mcp_tool) = {
      name: "search"
      structured_output: true
      result_summary: "Found {total} books matching query"
    };
  }

  rpc GetBook(GetBookRequest) returns (GetBookResponse) {
    option (mcp.v1.mcp_resource) = {
      uri_template: "book://{book_id}"
      name: "Book"
      completable_fields: "book_id"
    };
  }
}
```

The annotations publish to `buf.build/protokit/mcp`, and their proto package is `mcp.v1`.
`mcp/protos/mcp/v1/annotations.proto` documents every option: `mcp_tool`, `mcp_resource`,
`mcp_prompt`, `mcp_elicit`, `mcp_sampling` and `mcp_service`.

## Generate

```yaml
# buf.yaml
deps:
  - buf.build/protokit/mcp
```

```yaml
# buf.gen.yaml
plugins:
  - remote: buf.build/protocolbuffers/go
    out: gen
    opt: paths=source_relative
  - local: protoc-gen-mcp
    out: gen
    opt:
      - paths=source_relative
      - variants=grpc
      - snake_word=OAuth2
```

Install the plugin with `go install github.com/panyam/protokit/mcp/cmd/protoc-gen-mcp@latest`.

Options:

- `variants`: a forwarder to generate, `grpc` or `connect`. Repeat it for both, since protoc
  splits plugin options on commas. The default is `grpc`. In-process registration always comes
  out. `variants=inprocess` names no forwarder, so on its own it turns the default off, and the
  output then needs no grpc or connect import.
- `snake_word`: a word to keep whole in tool and prompt names. Repeat it for more words. The
  default is none. A proto package can add words with `protokit.core.v1.file.snake_words`. See [Names](#names).
- `package_suffix`: generate into a sub-package, such as `mcp`. The default is the package of
  the `.pb.go` file.

## Names

A tool or prompt without a `name` in its annotation takes its method name in snake_case, with
the service's namespace in front. A capital that follows a digit and comes before a lowercase
letter starts a new word, so `GetV2Books` becomes `get_v2_books`. mcpkit's protogen used the
same rule, and [`names.SnakeCaser`](../names/snake.go) holds it.

That rule splits mixed-case words. `OAuth2Token` becomes `o_auth2_token`. List such words with
`snake_word`, and `snake_word=OAuth2` gives `oauth2_token`. A word matches case-sensitively and
must end at the end of the name or before a character that isn't a lowercase letter. These
words come up often:

```yaml
      - snake_word=OAuth
      - snake_word=OAuth2
      - snake_word=gRPC
      - snake_word=iOS
      - snake_word=IPv4
      - snake_word=IPv6
```

The words can also live in the proto, so every build of it gives the same names. Any one file
in a proto package can declare them for the whole package:

```proto
import "protokit/core/v1/options.proto";

option (protokit.core.v1.file) = { snake_words: ["OAuth2", "IPv6"] };
```

Take its annotations from `buf.build/protokit/core`. The plugin adds these words to any
`snake_word` options. A word that fails the same check fails generation.

Adding a word later renames every tool whose method name contains it. A client that calls the
old name then fails. To rename one method, set `name` on its `mcp_tool` or `mcp_prompt`.

Generation fails when a tool's final name, namespace included, breaks the rules many model
providers share:

- It starts with a letter and holds only letters, digits and `_`, with no `__` and no trailing `_`.
- It has at most 64 characters. `inventory_management` plus a 50-character method name breaks this.
- No other tool in the generated file has it. Say two services on one server both have `rpc Get`.
  Give each one its own `mcp_service.namespace`, or the second `get` would replace the first.

The error gives the method's full name. Shorten it with `mcp_tool.name`.

## Schemas

A model sees a tool's JSON Schema, never the proto. So the generator puts what the proto says
about each field into the schema:

| In the proto | In the schema |
|---|---|
| A field's leading or trailing comment | `description` |
| `(buf.validate.field).required`, or `(google.api.field_behavior) = REQUIRED` | the field is in `required` |
| Any other field, a proto3 scalar included | optional |
| `buf.validate` string rules | `minLength`, `maxLength`, `pattern`, `enum`, `const`, `format` (email, uuid, uri, hostname, ipv4, ipv6) |
| `buf.validate` rules for 32-bit numbers, floats and doubles | `minimum`, `maximum`, `exclusiveMinimum`, `exclusiveMaximum`, `enum`, `const` |
| `buf.validate` repeated and map rules | `minItems`, `maxItems`, `uniqueItems`, `minProperties`, `maxProperties` |
| `buf.validate` enum `in` | `enum` narrowed to those names |
| A oneof | one property per member, and each description lists the other members |
| A recursive message | one entry in `$defs`, referenced with `$ref`; the root is `#` |

64-bit integers are strings in protojson, so numeric rules on them add nothing. CEL rules and
string `prefix`, `suffix` and `contains` have no JSON Schema form, and the schema leaves them
out. The schema only tells the model the rules. The generated code doesn't run protovalidate, so
an implementation that wants them enforced calls protovalidate itself.

`tests/testdata/schemas` holds a golden schema for each case, from `tests/protos/schemacases`.

## Structured output

`mcp_tool.structured_output: true` returns the response message as `structuredContent`, and
`tools/list` declares the message's JSON Schema as the tool's `outputSchema`. A client can then
validate the result. `result_summary` sets the text that goes with it.

## Register

For each service the generator writes interfaces and registration functions:

- `Register<Svc>MCP`, `Register<Svc>MCPResources`, `Register<Svc>MCPPrompts` and
  `Register<Svc>MCPCompletions` take an in-process implementation.
- `Forward<Svc>ToGRPC` and `Forward<Svc>ToConnect`, with matching resource and prompt variants,
  forward each call to a client.
- `Elicit<Msg>` and `SampleFor<Method>` helpers come from `mcp_elicit` and `mcp_sampling`.

Each registration function takes a `runtime.Server` and returns an error. The implementation
methods take a `context.Context`, so a gRPC server implementation satisfies the in-process
interface as it is.

```go
srv := myadapter.New(mcpLibraryServer) // implements runtime.Server
if err := booksv1.RegisterBookServiceMCP(srv, impl); err != nil {
	log.Fatal(err)
}
```

## The runtime and adapters

`runtime.Server` has four methods: `AddTool`, `AddResource`, `AddResourceTemplate` and
`AddPrompt`. Every adapter implements them. Extra features are optional interfaces:

| Feature | Interface | Where |
|---|---|---|
| completion/complete | `runtime.CompletionServer` | the server |
| elicitation | `runtime.Elicitor` | the session |
| sampling | `runtime.Sampler` | the session |
| progress | `runtime.ProgressReporter` | the session |

An adapter puts its session in each handler's context with `runtime.WithSession`. Generated
helpers call `runtime.Elicit`, `runtime.Sample` and `runtime.ReportProgress`. Each one returns
`runtime.ErrUnsupported` when the session lacks the feature.
`Register<Svc>MCPCompletions` fails with `runtime.ErrUnsupported` on a server without
completion.

The runtime package imports only the standard library, protobuf and protokit's root packages.
CI checks that list. It maps gRPC status errors to structured tool errors without importing grpc.

mcpkit's adapter lives in mcpkit. An adapter for the official go-sdk is phase 2 of #37.

## Moving from mcpkit's protogen

- Import `github.com/panyam/protokit/mcp/runtime` in place of mcpkit's protogen runtime, and
  install `protoc-gen-mcp` in place of `protoc-gen-go-mcp`.
- Protos keep `import "mcp/v1/annotations.proto"` and the `mcp.v1` options. Take the
  annotations from `buf.build/protokit/mcp` instead of `buf.build/mcpkit/protogen`.
- Implementation methods take `context.Context` instead of `mcpcore.ToolContext`,
  `ResourceContext` or `PromptContext`. Use `runtime.Elicit` and `runtime.Sample` in place of
  `ctx.Elicit` and `ctx.Sample`.
- Registration functions take a `runtime.Server` and return an error.
- Write each variant as its own option. The old comma-separated form never reached the plugin
  intact. `variants=inprocess` is no longer needed with `grpc` or `connect`, since in-process
  registration always comes out.
- Tool and prompt names match mcpkit's while no `snake_word` or `snake_words` is set.
- Resource templates now get `mcp_resource.description`. mcpkit's generator dropped it.

## Layout

| Path | What |
|---|---|
| `protos/mcp/v1/` | The annotations, published to `buf.build/protokit/mcp` |
| `annotations/` | Reads the annotations off proto options |
| `schema/` | Proto message to JSON Schema |
| `generator/`, `cmd/protoc-gen-mcp/` | The generator and the plugin |
| `runtime/` | What generated code calls |
| `tests/` | The fixtures, generated with every variant, and their tests (not released) |

`tests/testdata/mcpkit_lists.json` holds the `*/list` results of mcpkit's generator for the
fixture. `TestListsMatchMCPKit` checks the port against them. Run `make test-mcp-integration`
at the repo root to regenerate the fixture and test it.

## Tests over generated code

`mcp/tests` runs three checks on the generator and the runtime (#47). `make test` and CI run all
three, and none of them needs buf.

- **Goldens.** `make buf` in `mcp/tests` saves the request buf sends to protoc-gen-mcp in
  `testdata/requests`. One request covers the fixtures. The other covers googleapis' service
  files, at the commit `buf.lock` pins. `TestGeneratedGoldens` replays both into a fresh
  protoc-gen-mcp. The fixtures' output has to match `gen/go`, and googleapis' has to match
  `testdata/golden`. After a template change, run `go test -run TestGeneratedGoldens -update`
  and review the diff.
- **Fuzzing.** `FuzzToolArguments` sends arbitrary bytes to each tool of the `edgecases.v1`
  fixture. Each call has to reach the implementation or return an error result, without a panic.
  `go test` runs the seeds. Run `make fuzz-mcp FUZZTIME=5m` at the repo root to fuzz, and commit
  any crasher it saves under `testdata/fuzz`.
- **Round trips.** `TestToolArgumentsRoundTrip` fills each edgecases request with random values,
  sends it as the runtime's protojson, and checks that the implementation gets an equal message.

`edgecases.v1` holds every scalar, map key kind and well-known type, five levels of nesting,
google.api.expr's recursive `Expr`, and comments with quotes and backticks.
