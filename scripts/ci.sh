#!/usr/bin/env bash
# All of CI, in one place, so GitHub's runs and local runs run the same commands
# (panyam/ci-actions local-ci). Each job in .github/workflows/test.yml sets up tools and runs one
# `make ci-<group>`. `make ci` runs every group, one after another.
#
#   scripts/ci.sh go     buf build, gofmt over every tracked Go file, go vet and go test in
#                        every Go module, then lean's checks:
#                        rt has no requirements and imports only the standard library, and
#                        generated lean code links no protobuf and builds for wasm. mcp/runtime
#                        imports only the standard library, protobuf and protokit's root packages,
#                        and mcp/gosdk imports only go-sdk and mcp/runtime, plus go-sdk's URI
#                        template library
#   scripts/ci.sh ts     the workflows check, then wasmjs/runtime: install, typecheck, tests, build,
#                        then the @trpc/client interop suite in trpc/tests/interop
#
# The workflows check compares the Go, Node and pnpm versions the workflows set up with the
# machine's, so it runs in the ts job, which sets up all three.
#   scripts/ci.sh all    every group
#
# Each step's output goes to a log folder, and a failing step prints its tail. The run ends with a
# `local-ci-summary:` line, also written to $GITHUB_STEP_SUMMARY on GitHub.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
groups_all=(go ts)
group=${1:-all}
case " all ${groups_all[*]} " in *" $group "*) ;; *) echo "usage: $0 [all|${groups_all[*]// /|}]" >&2; exit 2 ;; esac

# Released modules, then the unreleased fixtures. wasmjs/examples is left out: it does not build
# against the current generator (see the examples fix ticket).
go_modules=(. dal wasmjs lean rt mcp mcp/gosdk trpc trpc/servicekit dal/tests lean/tests mcp/tests trpc/tests rt/conformance)

log_dir=${LOCAL_CI_ARTIFACTS:-$(mktemp -d)}
failed=0
# step <name> <command...>: runs it with its output in the log folder, and prints one line.
step() {
  local name=$1; shift
  local start=$SECONDS
  if "$@" >"$log_dir/$name.log" 2>&1; then
    echo "ci: $name pass, $((SECONDS - start))s"
  else
    echo "ci: $name FAIL, $((SECONDS - start))s. Log: $log_dir/$name.log" >&2
    { grep -E '^(FAIL|--- FAIL)' "$log_dir/$name.log" || tail -20 "$log_dir/$name.log"; } | head -20 | sed 's/^/  /' >&2
    # On GitHub the log folder goes away with the runner, so the whole log goes in the job output.
    [ -z "${GITHUB_ACTIONS:-}" ] || cat "$log_dir/$name.log" >&2
    failed=1
  fi
}

run_group() {
  case "$1" in
    go)
      step buf-build buf build
      # Generated code included: protoc-gen-mcp's golden test keeps its output gofmt-clean.
      step gofmt bash -c 'out=$(git ls-files "*.go" | xargs gofmt -l); [ -z "$out" ] || { echo "gofmt would change:"; echo "$out"; exit 1; }'
      # Every module runs before the group fails, so one run shows each module that breaks.
      for m in "${go_modules[@]}"; do
        local n=${m//\//-}; [ "$n" = . ] && n=root
        step "vet-$n" bash -c "cd $m && go vet ./..."
        step "test-$n" bash -c "cd $m && go test ./..."
      done
      # rt is what generated lean code links, so it stays a module with no requirements that
      # imports only the standard library. Anything else it imported would ship in every binary.
      step rt-no-requirements bash -c '! grep -q "^require" rt/go.mod'
      step rt-stdlib-only bash -c 'cd rt && test -z "$(go list -deps -f "{{if not .Standard}}{{.ImportPath}}{{end}}" . | grep -vx github.com/panyam/protokit/rt)"'
      # Generated MCP code links mcp/runtime, so it imports only the standard library, protobuf and
      # protokit's root packages. Any MCP library comes in through an adapter, never through here.
      step mcp-runtime-deps bash -c 'cd mcp && test -z "$(go list -deps -f "{{if not .Standard}}{{.ImportPath}}{{end}}" ./runtime | grep -vE "^(google.golang.org/protobuf/|github.com/panyam/protokit/(fields|rpcstatus|mcp/runtime)$)")"'
      # The go-sdk adapter imports go-sdk, go-sdk's URI template library and mcp/runtime, so a
      # go-sdk program pulls in nothing else.
      step mcp-gosdk-imports bash -c 'cd mcp/gosdk && test -z "$(go list -f "{{join .Imports \"\n\"}}" . | grep "\." | grep -vxE "github.com/modelcontextprotocol/go-sdk/(mcp|jsonrpc)|github.com/yosida95/uritemplate/v3|github.com/panyam/protokit/mcp/runtime")"'
      # Generated tRPC code links trpc/runtime, under the same rule as mcp/runtime.
      step trpc-runtime-deps bash -c 'cd trpc && test -z "$(go list -deps -f "{{if not .Standard}}{{.ImportPath}}{{end}}" ./runtime | grep -vE "^(google.golang.org/protobuf/|github.com/panyam/protokit/(rpcstatus|wire|trpc/(runtime|annotations|protos/gen/protokit/trpc/v1))$)")"'
      # Lean's point: generated lean code links no protobuf, so it builds lean and small for wasm.
      step lean-no-protobuf bash -c 'cd lean/tests && ! go list -deps ./gen/go/fixtures/v1/lean | grep google.golang.org/protobuf'
      step lean-wasm bash -c 'cd lean/tests && GOOS=js GOARCH=wasm go build ./gen/go/fixtures/v1/lean'
      # Projects lint the lean code they generate with their own code, so it passes staticcheck and
      # gosec as they come (agni PR 2477). The two tools are pinned here.
      step lean-staticcheck bash -c 'cd lean/tests && go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./gen/go/fixtures/...'
      step lean-gosec bash -c 'cd lean/tests && go run github.com/securego/gosec/v2/cmd/gosec@v2.30.0 -quiet -severity=medium ./gen/go/fixtures/v1/lean/ ./gen/go/fixtures/other/v1/lean/'
      ;;
    ts)
      step workflows scripts/local-ci check-workflows
      step binaries scripts/local-ci check-binaries
      step runtime-install bash -c "cd wasmjs/runtime && pnpm install --frozen-lockfile"
      step runtime-typecheck bash -c "cd wasmjs/runtime && pnpm run typecheck"
      step runtime-test bash -c "cd wasmjs/runtime && pnpm run test:ci"
      step runtime-build bash -c "cd wasmjs/runtime && pnpm run build"
      # The pinned @trpc/client against the server protoc-gen-trpc generates for trpc/tests.
      step trpc-interop-install bash -c "cd trpc/tests/interop && pnpm install --frozen-lockfile"
      step trpc-interop bash -c "cd trpc/tests && TRPC_INTEROP=1 go test -count=1 -run '^TestInterop\$' ."
      ;;
  esac
}

export GOFLAGS=${GOFLAGS:--buildvcs=false}
echo "ci: $group (logs in $log_dir)"
if [ "$group" = all ]; then
  for g in "${groups_all[@]}"; do run_group "$g"; done
else
  run_group "$group"
fi

# make ci leaves the tracked files as it found them.
dirty=$(git status --porcelain)
if [ -n "$dirty" ]; then
  echo "ci: the run left the tree dirty:" >&2
  echo "$dirty" | sed 's/^/  /' >&2
  failed=1
fi

summary=()
go_pkgs=$(cat "$log_dir"/test-*.log 2>/dev/null | grep -cE '^ok[[:space:]]' || true)
[ "${go_pkgs:-0}" = 0 ] || summary+=("$go_pkgs Go packages")
ts_tests=$({ grep -hE '^[[:space:]]*Tests[[:space:]]+[0-9]+ passed' "$log_dir"/runtime-test.log 2>/dev/null || true; } | { grep -oE '[0-9]+ passed' || true; } | awk '{n += $1} END {print n + 0}')
[ "$ts_tests" = 0 ] || summary+=("$ts_tests TS tests")
[ "$failed" = 0 ] || summary+=("FAILED")
line="local-ci-summary: $group: $(printf '%s, ' ${summary[@]+"${summary[@]}"} | sed 's/, $//; s/^$/no counts/')"
echo "$line"
[ -z "${GITHUB_STEP_SUMMARY:-}" ] || echo "$line" >>"$GITHUB_STEP_SUMMARY"
exit "$failed"
