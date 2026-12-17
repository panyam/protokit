# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- main — #37 — next: release #53, then pass Annotations and Meta through mcpkit's ext/protomcp
- This run: #53 merged as 2da9020 (closes #46: strict profiles, tool hints, method filtering); mcpkit#1801 merged (protokit v0.5.1)

## main

- **Last touched**: 2026-12-17 (Srirams-MBP:~/newstack/protokit/main)
- **Ticket**: #37 (phase 1 in #38, leftovers in #41)
- **Why**: move mcpkit's protogen here as a library-neutral generator.
- **Where it stopped**: #53 is on main with no release yet. mcpkit's `ext/protomcp` and bookservice example use v0.5.1. #47 runs in another session.
- **Next action**: release #53, then a mcpkit PR so `ext/protomcp` passes `Tool.Annotations` and `Tool.Meta` to mcpkit's `ToolDef`. Prompt arguments still use the generator's old required rule, with no ticket yet.
- **Then**: phase 2 (go-sdk adapter, capability checks), phase 3 (conformance, mcpkit#1795), phase 4 (deprecate mcpkit's protogen).
