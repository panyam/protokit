# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- main (#37). Next: the go-sdk adapter, `mcp/runtime/gosdk`, the rest of phase 2
- This run: dropped the stale "mcpkit adds `Supports`" step (done in mcpkit 8956d4e8) and the merged `trpc-generator` branch

## main

- **Last touched**: 2026-12-23 (Srirams-MBP:~/newstack/protokit/main)
- **Ticket**: #37 (phase 1 in #38, leftovers in #41)
- **Why**: move mcpkit's protogen here as a library-neutral generator.
- **Where it stopped**: phase 1 and the capability checks (#62) are out. mcpkit's `ext/protomcp` is the only `mcp/runtime` adapter, and it declares elicitation and sampling through `Supports` (mcpkit 8956d4e8, against protokit v0.6.0).
- **Next action**: plan and build the go-sdk adapter in `mcp/runtime/gosdk`, its own module, the rest of phase 2. Prompt arguments still use the generator's old required rule, with no ticket yet.
- **Then**: phase 3 (#59). #61 needs a call on property names (proto vs protojson) before it. trpc chose json_name, which may inform it.
- **trpc**: v0.7.0 has resume (#66) and the gRPC/Connect forwarders (#67). v0.7.1 adds `input_body`/`output_body` (#68). v0.8.0 moves the Connect forwarders in trpc and mcp to connect-go v2, and mcp maps Connect error codes (#69). #65 holds TS types.
