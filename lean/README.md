# protoc-gen-lean

`protoc-gen-lean` writes plain Go structs for proto messages, with `Size`, `Marshal`,
`MarshalAppend`, `Unmarshal` and `UnmarshalMerge` on the protobuf wire format. The generated code
imports only `github.com/panyam/protokit/rt`, which uses the standard library, so a binary that
uses the lean structs links no `google.golang.org/protobuf`. Lean's bytes match protoc-gen-go's
deterministic encoding, and either side reads the other's.

It follows the plan in panyam/protokit#19. The first user is agni's `geom` package
(panyam/agni#2314).

## Output

For a file whose `go_package` is `P`, lean writes `P/lean`, with the same package name and the
type, field and constant names protoc-gen-go uses. Moving code to the lean types mostly changes
import paths:

```go
import geom "github.com/panyam/agni/gen/go/agni/v1/geom/lean" // was .../geom
```

Generate every file a lean file imports, since a message from another package refers to that
package's lean package.

## Values and pointers

Messages are pointers by default, as in protoc-gen-go. The `protokit.core.v1` annotations
(`buf.build/protokit/core`) change that:

```proto
import "protokit/core/v1/options.proto";

message Point {
  option (protokit.core.v1.message) = {value: true};
  int64 x = 1;
  int64 y = 2;
}

message Pin {
  Point loc = 1;                                                      // Point
  Point label_origin = 2 [(protokit.core.v1.field) = {nullable: true}]; // *Point
  repeated Point path = 3;                                            // []Point
  optional double height_mm = 4;                                      // *float64
}
```

- `value` on a message, or `value_default` on a file, embeds it by value: `T` and `[]T`.
- `nullable` on a field keeps `*T` where nil means something.
- A value field holding a zero message isn't written, so a protobuf reader sees it as unset.
  Mark a field `nullable` where unset and empty differ.
- A value field that loops back to its own message fails generation, since the struct would
  hold itself. Repeated and map fields don't loop, and neither do nullable ones.

## Unknown fields

Lean drops fields it doesn't know on decode, which keeps the structs small. A message that sets
`(protokit.core.v1.message).keep_unknown` keeps them and writes them back. To add a field across
a rollout, set `keep_unknown` and ship it everywhere first, then add the field.

## Not yet

- Oneofs and well-known types such as `Timestamp`. Generation fails with a message naming them.
- `Clone`, `Equal`, the converters to and from protoc-gen-go types, and JSON.
- Lean doesn't check that strings are valid UTF-8, where protoc-gen-go does for proto3.
