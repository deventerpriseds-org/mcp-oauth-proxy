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
