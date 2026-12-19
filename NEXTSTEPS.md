# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- main (#37). Next: mcpkit's `Supports`, then the go-sdk adapter
- This run: trpc resume and forwarders merged (#67, closes #66), not released yet. The rest waits in #65

## main

- **Last touched**: 2026-12-18 (Srirams-MBP:~/newstack/protokit/main)
- **Ticket**: #37 (phase 1 in #38, leftovers in #41)
- **Why**: move mcpkit's protogen here as a library-neutral generator.
- **Where it stopped**: v0.6.0 holds the capability checks (#62). An adapter without `Supports` supports no feature. v0.6.1 adds `trpc`, `trpc/servicekit` and root `rpcstatus` (#64). mcp/runtime calls `rpcstatus` now.
- **Next action**: mcpkit's `ext/protomcp` adds `Supports` for elicitation and sampling, against v0.6.1. Then the go-sdk adapter in `mcp/runtime/gosdk`, the rest of phase 2. Prompt arguments still use the generator's old required rule, with no ticket yet.
- **Then**: phase 3 (#59). #61 needs a call on property names (proto vs protojson) before it. trpc chose json_name, which may inform it.
- **trpc**: #67 merged resume (#66) and the gRPC/Connect forwarders after v0.6.1. It changes `SubscribeHandler` to take a `Sink`, so the next release is v0.7.0. #66's team waits on that release. #65 holds TS types, `unwrap`, a connect-go v2 forwarder and mcp's connect codes. `buf push` for `buf.build/protokit/trpc` hasn't run.
