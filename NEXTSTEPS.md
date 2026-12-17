# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- main — #37 — next: land panyam/mcpkit#1800 (mcpkit's adapter), then transfer mcpkit#1790 to #1794
- This run: closed mcp-leftovers (PR #41 merged as 12363bf, closes #39); follow-ups in #42

## main

- **Last touched**: 2026-12-17 (Srirams-MBP:~/newstack/protokit/main)
- **Ticket**: #37 (phase 1 in #38, leftovers in #41)
- **Why**: move mcpkit's protogen here as a library-neutral generator.
- **Where it stopped**: `mcp/v0.4.2` is tagged and buf.build/protokit/mcp exists. #41's changes (`snake_word`, template descriptions, always-on in-process registration) are on main, with no release yet.
- **Next action**: review and merge panyam/mcpkit#1800. Its README still lists `variants=inprocess`, which is now redundant beside `grpc`.
- **Then**: transfer panyam/mcpkit#1790 to #1794 here, one PR each. Phase 2 is the go-sdk adapter.
