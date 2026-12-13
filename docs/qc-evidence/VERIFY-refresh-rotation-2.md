# VERIFY refresh-rotation-fix, loop 2
# WHAT:       independent re-verification (loop 2) of the refresh-grant revoke fix on claude_refresh-rotation-fix
# WHY:        loop 1 confirmed C1-C6 at cda56de; branch moved to 1460b6d (docs/ledger only). Re-check at reduced depth.
# SUPERSEDES: nothing (VERIFY-refresh-rotation-1.md stays valid for cda56de).  SUPERSEDED-BY: nothing -- current.
# EVIDENCE:   branch head 1460b6d, origin/main 2368c6d, commands below.

Base: fetched origin; branch head `1460b6d`, origin/main `2368c6d`.

## C1: CONFIRMED
`git show origin/main:pkg/oauth/token/token.go`, handleRefreshTokenGrant (starts line 261):
- L262 `refreshToken := r.FormValue("refresh_token")`
- L317 `refreshToken = fmt.Sprintf("%s:%s:%s", tokenData.UserID, tokenData.GrantID, refreshTokenSecret)` (reassigned to the NEW value)
- L333 `p.db.StoreToken(newTokenData)`
- L343 `p.db.RevokeToken(refreshToken)` (so it revokes the new token)
`pkg/db/db.go:273 RevokeToken` matches access_token hash first, then refresh_token hash; the new refresh token
hashes to the new row's refresh_token, so the just-issued row is revoked on main.

## C3: CONFIRMED
Branch: L320 `newRefreshToken := fmt.Sprintf(...)`, L326 `RefreshToken: newRefreshToken` (stored row),
L346 `p.db.RevokeToken(refreshToken)` (still the request's old value, never reassigned), L354 response `RefreshToken: newRefreshToken`.

## C4: CONFIRMED
`git diff --stat origin/main...HEAD`: .claude/actions.md, .claude/memory.md, docs/qc-evidence/VERIFY-refresh-rotation-1.md,
pkg/oauth/token/refresh_rotation_test.go, pkg/oauth/token/token.go (+6/-3). The token.go hunk is one hunk at L313-357,
inside handleRefreshTokenGrant only (variable rename + 3 comment lines). `git diff cda56de HEAD --stat` = only the 3 docs/ledger files: no Go change since loop 1.

## C2: CONFIRMED
`go test ./... -count=1`: all packages `ok` (root, pkg/db, pkg/oauth/token, pkg/providers, pkg/proxy, pkg/tokens), TEST_RC=0.
`go vet ./...`: VET_RC=0, no output.
`go test ./pkg/oauth/token/ -run TestRefreshGrantKeepsNewTokenAndRevokesOld -v`: `--- PASS (0.03s)`. The test asserts new access
token not revoked, new refresh token usable, old refresh row revoked.
