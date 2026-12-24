# Go modules in this repo. go.work ties them together for local development.
MODULES := . dal wasmjs lean rt mcp mcp/gosdk trpc trpc/servicekit

# Worktree-safe: disable VCS stamping (go build fails with bare-repo worktrees)
export GOFLAGS ?= -buildvcs=false

all: build test

build:
	@for m in $(MODULES); do echo "== build $$m"; (cd $$m && go build ./...) || exit 1; done

# mcp/tests holds the generator's golden, fuzz-seed and round-trip tests, which go test
# runs without buf.
test:
	@for m in $(MODULES) mcp/tests trpc/tests; do echo "== test $$m"; (cd $$m && go test ./...) || exit 1; done

lint:
	@for m in $(MODULES); do echo "== vet $$m"; (cd $$m && go vet ./...) || exit 1; done

tidy:
	@for m in $(MODULES) dal/tests lean/tests mcp/tests trpc/tests rt/conformance wasmjs/examples; do (cd $$m && go mod tidy) || exit 1; done

# Regenerate the annotation protos' Go code. The root buf.yaml is the workspace.
buf:
	buf generate protos --template protos/buf.gen.yaml
	buf generate dal/protos --template dal/protos/buf.gen.yaml
	buf generate wasmjs/protos --template wasmjs/protos/buf.gen.yaml
	buf generate mcp/protos --template mcp/protos/buf.gen.yaml
	buf generate trpc/protos --template trpc/protos/buf.gen.yaml

# Publish the annotation modules to buf.build/protokit.
buf-push:
	buf push

# mcp's fixture regenerates with a freshly built protoc-gen-mcp, then runs the parity tests.
test-mcp-integration:
	cd mcp/tests && make buf && go test ./...

# Fuzz the edgecases tools' argument decoding. go test runs only the seeds.
FUZZTIME ?= 30s
fuzz-mcp:
	cd mcp/tests && go test -run '^$$' -fuzz '^FuzzToolArguments$$' -fuzztime $(FUZZTIME) .

# trpc's fixture regenerates with a freshly built protoc-gen-trpc, then runs the parity tests.
# TestInterop runs too once `pnpm install` has run in trpc/tests/interop.
test-trpc-integration:
	cd trpc/tests && make buf && go test ./...

# lean's fixtures regenerate with a freshly built protoc-gen-lean, then run their round trips.
test-lean-integration:
	cd lean/tests && make buf && go test ./...

# dal's integration tests regenerate their fixtures with the freshly built plugins.
test-dal-integration:
	cd dal && make build && cd tests && make buf

clean:
	go clean ./...

# Each job in .github/workflows/test.yml runs one ci-<group>; make ci runs them all (scripts/ci.sh).
ci: ## Run all of CI
	scripts/ci.sh all
ci-go ci-ts:
	scripts/ci.sh $(@:ci-%=%)

hooks: ## Install local-ci's pre-push hook in this clone
	scripts/local-ci install-hook

prepush: lint test ## What the pre-push hook runs while CI runs on GitHub

# devci runs this after a green run on main, in a worktree detached at that commit. It tags
# the next patch version without a GitHub release; `dagbump publish` makes the release later.
# The flags are in dagbump's README, "Staged releases".
tag-next:
	go run github.com/panyam/devloop/cmd/dagbump@v0.8.4 release --next-patch --no-github-release --allow-lagging --branch $(LOCAL_CI_BRANCH)
