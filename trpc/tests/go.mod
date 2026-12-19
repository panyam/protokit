module github.com/panyam/protokit/trpc/tests

go 1.26.0

require (
	connectrpc.com/connect/v2 v2.2.0
	github.com/gorilla/websocket v1.5.4-0.20240701034025-d67f41855da4
	github.com/panyam/protokit/trpc v0.7.1
	github.com/panyam/protokit/trpc/servicekit v0.7.1
	github.com/panyam/servicekit v0.2.17
	github.com/panyam/servicekit/trpc v0.2.17
	google.golang.org/grpc v1.86.0
	google.golang.org/protobuf v1.36.12
)

require (
	github.com/coder/websocket v1.8.15 // indirect
	github.com/panyam/gocurrent v0.1.7 // indirect
	github.com/panyam/goutils v0.1.20 // indirect
	github.com/panyam/protokit v0.7.1 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	golang.org/x/time v0.15.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260921155816-b14227669459 // indirect
)

replace (
	github.com/panyam/protokit => ../..
	github.com/panyam/protokit/trpc => ..
	github.com/panyam/protokit/trpc/servicekit => ../servicekit
)
