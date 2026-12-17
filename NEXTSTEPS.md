# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- main (#37). Next: a mcpkit PR so `ext/protomcp` passes `Tool.Annotations` and `Tool.Meta`
- This run: #54 (#47), #56 (#55) and #58 (#57) merged. v0.5.3 holds #54 and #56. #58 is unreleased.

## main

- **Last touched**: 2026-12-17 (Srirams-MBP:~/newstack/protokit/main)
- **Ticket**: #37 (phase 1 in #38, leftovers in #41)
- **Why**: move mcpkit's protogen here as a library-neutral generator.
- **Where it stopped**: v0.5.3 is out with #53's strict profiles and hints, #54's golden and fuzz tests, and #56's enum checks. #58 is on main, unreleased: one import block in generated code, no empty file when nothing generates, and a gofmt step in CI. mcpkit's `ext/protomcp` and bookservice example use v0.5.1.
- **Next action**: a mcpkit PR so `ext/protomcp` passes `Tool.Annotations` and `Tool.Meta` to mcpkit's `ToolDef`, after bumping it to the release that holds #58. Prompt arguments still use the generator's old required rule, with no ticket yet.
- **Then**: phase 2 (go-sdk adapter, capability checks), phase 3 (conformance, mcpkit#1795), phase 4 (deprecate mcpkit's protogen).
