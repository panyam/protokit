# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- main — #37 — next: #45 (schema fidelity: `$defs`/`$ref` for recursion, flat oneof)
- This run: #49 merged as 87daf9a (closes #43 outputSchema, #44 tool names); mcpkit#1800 merged (adapter); mcpkit#1790 to #1794 transferred here as #43 to #47

## main

- **Last touched**: 2026-12-17 (Srirams-MBP:~/newstack/protokit/main)
- **Ticket**: #37 (phase 1 in #38, leftovers in #41)
- **Why**: move mcpkit's protogen here as a library-neutral generator.
- **Where it stopped**: `mcp/v0.4.2` is tagged and buf.build/protokit/mcp exists. #41 and #49 are on main with no release yet. mcpkit's `ext/protomcp` and bookservice example use v0.4.2.
- **Next action**: #45. Decided: recursion becomes `$defs`/`$ref`, and oneof becomes flat properties (protojson rejects two branches). mcpkit's bookservice buf.gen.yaml still lists `variants=inprocess`, now redundant.
- **Then**: #46, then #47, one PR each. Phase 2 is the go-sdk adapter.
