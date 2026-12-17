module github.com/panyam/protokit/mcp/tests

go 1.26.0

require (
	buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go v1.36.12-20261204210525-474a40234d2e.2
	connectrpc.com/connect v1.19.1
	github.com/panyam/protokit/mcp v0.5.0
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.2
	google.golang.org/genproto/googleapis/api v0.0.0-20260526163538-3dc84a4a5aaa
	google.golang.org/grpc v1.83.2
	google.golang.org/protobuf v1.36.12
)

require (
	github.com/panyam/protokit v0.5.0 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260526163538-3dc84a4a5aaa // indirect
)

replace (
	github.com/panyam/protokit => ../..
	github.com/panyam/protokit/mcp => ..
)
