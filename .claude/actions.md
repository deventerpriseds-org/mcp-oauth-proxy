# Actions

- [ ] ACT:connector-refresh-fix (2026-12-13) — owner: "Will this have the same problem as the postgres where after a
  minute or two it is logged and needing a refresh?" Root cause proven (refresh revoked the new token).
  Fix + test + verifier 6/6 + CI green: https://github.com/deventerpriseds-org/mcp-oauth-proxy/pull/2
  Evidence: docs/qc-evidence/VERIFY-refresh-rotation-1.md (loop 1, 6/6) and -2.md (loop 2, 6/6). Remaining: owner go → merge → restart 4 apps →
  owner reconnects → owner confirms no logout for a day.
- [ ] ACT:refresh-rotation-hardening (2026-12-13, follow-up) — gaps listed in memory.md "Hardening". Not started.
