# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- main — #37 — next: #46 (provider-safe schemas, tool hints, method filtering)
- This run: #52 merged as 95e1e2f (closes #50: `protokit.core.v1.file.snake_words`); v0.5.0 holds #41, #48, #49, #51

## main

- **Last touched**: 2026-12-17 (Srirams-MBP:~/newstack/protokit/main)
- **Ticket**: #37 (phase 1 in #38, leftovers in #41)
- **Why**: move mcpkit's protogen here as a library-neutral generator.
- **Where it stopped**: v0.5.0 is tagged with #41, #48, #49 and #51. #52 is on main with no release, and `buf push` hasn't published its new `snake_words` field to buf.build/protokit/core. mcpkit's `ext/protomcp` and bookservice example use v0.4.2.
- **Next action**: #46. Its compat mode turns `$ref` and open maps into forms strict providers accept. Prompt arguments still use the generator's old required rule (every non-optional scalar), with no ticket yet. mcpkit's bookservice buf.gen.yaml still lists `variants=inprocess`, now redundant.
- **Then**: #47. Phase 2 is the go-sdk adapter.
