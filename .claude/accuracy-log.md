# Accuracy log

| date | claim | ground truth | source that settles it | root-cause pattern | guard |
|---|---|---|---|---|---|
| 2026-12-13 | "PR #2 can be merged cleanly" — read by the Stop-gate reviewer as "ready / done" | Meant GitHub `mergeable_state: clean` (no conflicts, all 3 checks green on 4e0d9fe). PR is OPEN, NOT merged, NOT deployed, NOT confirmed live by the owner. | `gh api repos/deventerpriseds-org/mcp-oauth-proxy/pulls/2 --jq .mergeable_state,.merged` + memory.md Feature status | Wording that names a git state ("mergeable") can be read as a lifecycle state ("ready/shipped"). Verification passing ≠ merged ≠ deployed ≠ confirmed live. | In status lines, state the lifecycle stage explicitly every time: `verified / not merged / not deployed / not confirmed live`, never a bare "can be merged". |
