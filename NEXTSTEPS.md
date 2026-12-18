# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- main (#37). Next: phase 2 (go-sdk adapter, capability checks)
- This run: phase 4 done. mcpkit#1809 removed `experimental/ext/protogen`, and its tickets moved here as #59 (conformance), #60 (streaming) and #61 (Go/TS requirements)

## main

- **Last touched**: 2026-12-17 (Srirams-MBP:~/newstack/protokit/main)
- **Ticket**: #37 (phase 1 in #38, leftovers in #41)
- **Why**: move mcpkit's protogen here as a library-neutral generator.
- **Where it stopped**: v0.5.4 is out and holds everything through #58. mcpkit's `ext/protomcp` and bookservice example use it, and pass tool hints and `_meta` to mcpkit (mcpkit#1803).
- **Next action**: phase 2: a go-sdk adapter in `mcp/runtime/gosdk`, and capability checks at registration. Prompt arguments still use the generator's old required rule, with no ticket yet.
- **Then**: phase 3 (#59). #61 needs a call on property names (proto vs protojson) before it.
