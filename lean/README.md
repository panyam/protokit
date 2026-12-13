# protoc-gen-lean

`protoc-gen-lean` writes plain Go structs for proto messages, with `ProtoSize`, `Marshal`,
`MarshalAppend`, `Unmarshal` and `UnmarshalMerge` on the protobuf wire format, and `Clone` and
`Equal`. The generated code
imports only `github.com/panyam/protokit/rt`. That's its own module with no requirements and
only the standard library underneath, so code using the lean structs pulls in no other module
and links no `google.golang.org/protobuf`. Lean's bytes match protoc-gen-go's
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

The size method is `ProtoSize`, as in gogoproto, so a field named `size` keeps its name (panyam/protokit#33).
A field whose Go name is one of lean's other methods, such as `clone` or `equal`, fails
generation. Rename that field in the proto.

Lean writes no getters. Read fields directly: a value field is never nil, so `pin.Loc.X` is
safe, but a pointer field can be, so check it before reading through it.

## Converters

With `leanpb=true`, lean also writes `P/leanpb`, with `XToLean` and `XFromLean` for each message
`X`, converting between protoc-gen-go's types and lean's. Use them at the edges, where Connect
or a client hands you protobuf messages. They copy, nil converts to nil, and unknown fields
aren't carried. `leanpb` imports protobuf, so keep it out of code that should link none.

## Speed

From `lean/tests`' benchmarks, on an Apple M5 Pro:

| | protoc-gen-go | lean |
|---|---|---|
| Unmarshal a polygon of 10,000 points | 1.51 ms, 1.90 MB, 20,038 allocs | 0.53 ms, 0.69 MB, 20 allocs |
| Unmarshal 100 shapes of 100 points | 1.51 ms, 1.74 MB, 21,819 allocs | 0.49 ms, 0.42 MB, 910 allocs |
| Marshal the 10,000-point polygon | 0.52 ms | 0.23 ms |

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

## Oneofs

A oneof takes protoc-gen-go's shape and names: one interface field, and a wrapper type per
member, so a type switch over it reads the same after moving to lean:

```go
switch x := lit.Value.(type) {
case *rules.Lit_I:
	use(x.I)
}
lit.Value = &rules.Lit_S{S: "on"} // allocates the wrapper
```

A set member is written even at its zero value, as in protobuf. A member can hold the message
it belongs to, since it sits behind the interface.

### Flat oneofs

Mark a oneof `flat` to skip the wrapper. The struct then gets a kind field and one field per
member, named as protoc-gen-go's opaque API names them:

```proto
oneof value {
  option (protokit.core.v1.oneof) = {flat: true};
  string s = 1;
  int64 i = 2;
}
```

```go
switch lit.Value {
case rules.Lit_I_case: // the constant is the field number, 2
	use(lit.I)
}
lit.Value, lit.I = rules.Lit_I_case, 5 // no allocation
```

- The struct holds every member at once, so it is as big as all of them together.
- Only the member the kind names counts. Encoding, `Clone` and `Equal` ignore the others.
- The decoder zeroes every member when the kind changes, so an old member's memory is freed.
  Code that changes the kind by hand should zero the old member's field itself, or that field
  keeps its memory alive until the struct is freed.
- A value message member sits in the struct, so a loop through it fails generation, as a plain
  value field does.

Decoding 1000 `lit{i}` expressions through `Expr` and `Lit`, an Apple M5 Pro gave:

| Shape | Allocations | Bytes | Time |
|---|---|---|---|
| interface | 4011 | 81.5 KB | 62 µs |
| flat | 2011 | 177.5 KB | 60 µs |

So flat halves the allocations but uses more memory when the members are big or many. It suits
a oneof whose members are small scalars.

## Unknown fields

Lean drops fields it doesn't know on decode, which keeps the structs small. A message that sets
`(protokit.core.v1.message).keep_unknown` keeps them and writes them back. To add a field across
a rollout, set `keep_unknown` and ship it everywhere first, then add the field.

## Not yet

- Well-known types such as `Timestamp`. Generation fails with a message naming them.
- JSON.
- Lean doesn't check that strings are valid UTF-8, where protoc-gen-go does for proto3.
