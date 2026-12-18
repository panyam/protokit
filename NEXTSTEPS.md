# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- main (#37). Next: phase 4 (mcpkit removes `experimental/ext/protogen`), then phase 2 (go-sdk adapter)
- This run: v0.5.4 released (#58). mcpkit#1803 merged: `ext/protomcp` passes hints and `_meta` on v0.5.4

## main

- **Last touched**: 2026-12-17 (Srirams-MBP:~/newstack/protokit/main)
- **Ticket**: #37 (phase 1 in #38, leftovers in #41)
- **Why**: move mcpkit's protogen here as a library-neutral generator.
- **Where it stopped**: v0.5.4 is out and holds everything through #58. mcpkit's `ext/protomcp` and bookservice example use it, and pass tool hints and `_meta` to mcpkit (mcpkit#1803).
- **Next action**: phase 4, in mcpkit: remove `experimental/ext/protogen` outright, since nothing uses it. Prompt arguments still use the generator's old required rule, with no ticket yet.
- **Then**: phase 2 (go-sdk adapter, capability checks), phase 3 (conformance, mcpkit#1795). mcpkit#1609 needs a call on property names (proto vs protojson) before phase 3.
