# Regenerate the fixtures with a freshly built protoc-gen-trpc, then test.
buf:
	cd .. && make build
	buf generate --exclude-path protos/protokit

test:
	go test ./...
