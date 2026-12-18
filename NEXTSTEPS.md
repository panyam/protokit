# Next steps

Where each line of work left off. Work items live in GitHub issues; this file points at them.
Maintained by /checkpoint: one thread per branch, pruned when the branch merges.

## At a glance

- main (#37). Next: release v0.6.0, then mcpkit's `Supports`, then the go-sdk adapter
- This run: capability checks merged (#62), half of phase 2

## main

- **Last touched**: 2026-12-17 (Srirams-MBP:~/newstack/protokit/main)
- **Ticket**: #37 (phase 1 in #38, leftovers in #41)
- **Why**: move mcpkit's protogen here as a library-neutral generator.
- **Where it stopped**: v0.5.4 holds everything through #58. #62 adds `FeatureServer`, `Tool.Needs` and `SkipUnsupported`. It breaks adapters: one without `Supports` supports no feature.
- **Next action**: release v0.6.0 (minor, breaking for adapters). Then mcpkit's `ext/protomcp` adds `Supports` for elicitation and sampling. Then the go-sdk adapter in `mcp/runtime/gosdk`, the rest of phase 2. Prompt arguments still use the generator's old required rule, with no ticket yet.
- **Then**: phase 3 (#59). #61 needs a call on property names (proto vs protojson) before it.
