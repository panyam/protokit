module github.com/panyam/protokit/mcp/tests

go 1.26.0

require (
	buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go v1.36.12-20261204210525-474a40234d2e.2
	cloud.google.com/go/iam v1.16.0
	cloud.google.com/go/longrunning v1.6.0
	connectrpc.com/connect/v2 v2.2.0
	github.com/modelcontextprotocol/go-sdk v1.9.1
	github.com/panyam/protokit v0.8.0
	github.com/panyam/protokit/mcp v0.8.0
	github.com/panyam/protokit/mcp/gosdk v0.8.0
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.2
	google.golang.org/genproto/googleapis/api v0.0.0-20261208174415-ec42e8b014cb
	google.golang.org/genproto/googleapis/bytestream v0.0.0-20261214173527-5f09e1c32006
	google.golang.org/grpc v1.86.0
	google.golang.org/protobuf v1.36.12
)

require (
	github.com/google/jsonschema-go v0.4.3 // indirect
	github.com/segmentio/asm v1.1.3 // indirect
	github.com/segmentio/encoding v0.5.4 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/oauth2 v0.38.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	golang.org/x/time v0.16.0 // indirect
	google.golang.org/genproto v0.0.0-20261123191846-1e707ab9fbc2 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20261208174415-ec42e8b014cb // indirect
)

replace (
	github.com/panyam/protokit => ../..
	github.com/panyam/protokit/mcp => ..
	github.com/panyam/protokit/mcp/gosdk => ../gosdk
)
