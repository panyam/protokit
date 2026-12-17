# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- main — #37 — next: tag the patch release that adds mcp/vX, then mcpkit's adapter PR
- This run: closed mcp-phase1 (PR #38 merged as 48c00ae)

## main

- **Last touched**: 2026-12-17 (Srirams-MBP:~/newstack/protokit/main)
- **Ticket**: #37 (phase 1 merged in #38; leftovers in #39)
- **Why**: move mcpkit's protogen here as a library-neutral generator.
- **Where it stopped**: `mcp/` is on main but untagged. buf.build/protokit/mcp is not pushed yet.
- **Next action**: release the next patch with dagbump, so `mcp/vX` exists for mcpkit's `ext/protomcp` adapter.
- **Then**: transfer panyam/mcpkit#1790 to #1794 here, one PR each. Phase 2 is the go-sdk adapter.
