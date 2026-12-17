# Regenerate the fixtures with a freshly built protoc-gen-mcp, then test.
buf:
	cd .. && make build
	buf generate --exclude-path protos/mcp --exclude-path protos/protokit

test:
	go test ./...
