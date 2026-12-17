# googleapis at the commit buf.lock pins, so its goldens change only when buf.lock does.
GOOGLEAPIS := buf.build/googleapis/googleapis:$(shell awk '/googleapis\/googleapis/{getline; print $$2}' buf.lock)

# Regenerate the fixtures with a freshly built protoc-gen-mcp, then test.
# It also captures the requests the golden test replays.
buf:
	cd .. && make build
	buf generate --exclude-path protos/mcp --exclude-path protos/protokit
	buf generate $(GOOGLEAPIS) --template buf.gen.googleapis.yaml \
		--path google/longrunning/operations.proto \
		--path google/iam/v1/iam_policy.proto \
		--path google/bytestream/bytestream.proto

test:
	go test ./...
