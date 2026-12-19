# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- main (#37). Next: mcpkit's `Supports`, then the go-sdk adapter
- This run: bare bodies (#68) released in v0.7.1. Connect forwarders on connect-go v2 (#69) released in v0.8.0. #65 holds only TS types

## main

- **Last touched**: 2026-12-18 (Srirams-MBP:~/newstack/protokit/main)
- **Ticket**: #37 (phase 1 in #38, leftovers in #41)
- **Why**: move mcpkit's protogen here as a library-neutral generator.
- **Where it stopped**: v0.6.0 holds the capability checks (#62). An adapter without `Supports` supports no feature. v0.6.1 adds `trpc`, `trpc/servicekit` and root `rpcstatus` (#64). mcp/runtime calls `rpcstatus` now.
- **Next action**: mcpkit's `ext/protomcp` adds `Supports` for elicitation and sampling, against v0.6.1. Then the go-sdk adapter in `mcp/runtime/gosdk`, the rest of phase 2. Prompt arguments still use the generator's old required rule, with no ticket yet.
- **Then**: phase 3 (#59). #61 needs a call on property names (proto vs protojson) before it. trpc chose json_name, which may inform it.
- **trpc**: v0.7.0 has resume (#66) and the gRPC/Connect forwarders (#67). v0.7.1 adds `input_body`/`output_body` (#68). v0.8.0 moves the Connect forwarders in trpc and mcp to connect-go v2, and mcp maps Connect error codes (#69). #65 holds TS types.
