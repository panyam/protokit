module github.com/panyam/protokit/mcp/tests

go 1.26.0

require (
	connectrpc.com/connect v1.19.1
	github.com/panyam/protokit/mcp v0.4.2
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.2
	google.golang.org/grpc v1.83.2
	google.golang.org/protobuf v1.36.11
)

require (
	github.com/panyam/protokit v0.4.2 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260526163538-3dc84a4a5aaa // indirect
)

replace (
	github.com/panyam/protokit => ../..
	github.com/panyam/protokit/mcp => ..
)
