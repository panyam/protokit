# Go modules in this repo. go.work ties them together for local development.
MODULES := . dal wasmjs

# Worktree-safe: disable VCS stamping (go build fails with bare-repo worktrees)
export GOFLAGS ?= -buildvcs=false

all: build test

build:
	@for m in $(MODULES); do echo "== build $$m"; (cd $$m && go build ./...) || exit 1; done

test:
	@for m in $(MODULES); do echo "== test $$m"; (cd $$m && go test ./...) || exit 1; done

lint:
	@for m in $(MODULES); do echo "== vet $$m"; (cd $$m && go vet ./...) || exit 1; done

tidy:
	@for m in $(MODULES) dal/tests wasmjs/examples; do (cd $$m && go mod tidy) || exit 1; done

# Regenerate the annotation protos' Go code. The root buf.yaml is the workspace.
buf:
	buf generate dal/protos --template dal/protos/buf.gen.yaml
	buf generate wasmjs/proto --template wasmjs/proto/buf.gen.yaml

# Publish the annotation modules to buf.build/protokit.
buf-push:
	buf push

# dal's integration tests regenerate their fixtures with the freshly built plugins.
test-dal-integration:
	cd dal && make build && cd tests && make buf

clean:
	go clean ./...
