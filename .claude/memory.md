# mcp-oauth-proxy (EnterpriseDS fork) — memory

## Feature status
- **Refresh-grant rotation fix — PR #2, VERIFIED, NOT merged/deployed, NOT confirmed live.**
  Upstream `handleRefreshTokenGrant` reassigned `refreshToken` before `RevokeToken(refreshToken)`,
  so every refresh revoked the token it had just issued and the client was logged out on its next call.
  Proven on live `obot_oauth_huddle_pg_mcp_write.token_data` (nexus-hub db-query.yml run 49138725734):
  30/30 refreshed rows revoked 0.0s after creation. Fix: a separate `newRefreshToken` variable.
  Regression test `pkg/oauth/token/refresh_rotation_test.go` (mutation-proved, FIRED control EQUIVALENT).
  Independent verifier 6/6 CONFIRMED: `docs/qc-evidence/VERIFY-refresh-rotation-1.md`.

## Active work
- Awaiting owner go to merge PR #2. On merge: `build.yml` publishes `ghcr.io/deventerpriseds-org/mcp-oauth-proxy:main`;
  the 4 Container Apps (eds-mcp, huddle/nexus/boost-pg-mcp-write) need a new revision to pull it, then each
  connector needs one reconnect in Claude.

## Hardening (learned)
- The 30-day token lifetime never mattered: the FIRST refresh killed the session. When a connector "keeps
  logging out", read `token_data` (`revoked_at - created_at`) before blaming the client.
- Token DB per instance: `obot_oauth_<container_app_name with _>` on eds-postgresql; query via nexus-hub
  `db-query.yml` with `db=` that name.
- Known pre-existing gaps (follow-up, not done): concurrent replay of one old refresh token partly succeeds
  (check-then-revoke not atomic); failed revoke only logged; cookie path `validate.refreshAccessToken` never
  revokes the old row; wrong-client `invalid_grant` is 400 vs 401 elsewhere; UI-flow token 1h.

## 2026-12-14 -- refresh-rotation fix: independent ACs + loop 3
- Independent AC pass (33 ACs, docs/qc-evidence/AC-refresh-rotation.md) found MUST ACs covered only by deleted throwaway tests.
  Added committed tests (chain+replay, identity/scope, wrong client, store-failure-no-revoke, TokenManager validation).
  Mutations M1-M7 all FIRED with control (docs/qc-evidence/MUTATION-refresh-rotation.md). Verifier loop 3: 6/6 claims hold.
- Known behaviour change (G-4): a refresh now also invalidates the PREVIOUS access token (same row). Standard rotation.
- PR #2 head 51ac223, CI green (sqlite, postgres, build). NOT merged, NOT deployed, NOT confirmed live.
- Owner 2026-12-14 asked for the logouts to stop "whatever that option is"; the merge awaits his approval click.

## 2026-12-15 -- MERGED + DEPLOYED (1cd3304)
- PR #2 squash-merged with owner approval; image build run 49455479717; all 4 Container Apps on new revisions, probe 200.
- NOT yet confirmed live by the owner. Follow-up: ACT:refresh-rotation-hardening (concurrent replay, reuse detection, cookie path).
