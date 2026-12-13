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

## C5: CONFIRMED
Throwaway test `pkg/oauth/token/zz_throwaway_replay_test.go` (written, run, deleted; `git status --short` empty afterwards):
- refresh#1 with r0: 200
- replay r0: 401 `{"error":"invalid_grant","error_description":"Token has been revoked"}`
- refresh#2 with the new refresh token: 200, and its new access token is live (`GetToken` not revoked)
- replay of the gen-1 token after refresh#2: 401 (same body). The chain rotates across two generations, not just one.

## C6: CONFIRMED
`mutate.sh pkg/oauth/token/token.go <anchor> <repl> "go test -v -count=1 ./pkg/oauth/token/" TestRefreshGrantKeepsNewTokenAndRevokesOld`
anchor file: `\tif err := p.db.RevokeToken(refreshToken); err != nil {` (matches exactly once), replacement: same with `newRefreshToken`.
Output: `FIRED (control EQUIVALENT) ... The guard is real.`, `restored: pkg/oauth/token/token.go matches HEAD`, exit 0.

## Radius challenge and ledger check
- No Go source changed since cda56de (`git diff cda56de HEAD --stat` = 3 docs/ledger files), so loop 1's code verdicts carry over; the full suite was still re-run.
- A second refresh producer exists outside the fix: `pkg/oauth/validate` `refreshAccessToken` (StoreToken at ~L205, no RevokeToken).
  It never revokes, so it does NOT have the revoke-the-new-token bug and the fix does not touch it; it leaves the old row live
  (no rotation). That is pre-existing, and memory.md already lists it under Hardening as a follow-up. Not a regression.
- `.claude/memory.md` says "PR #2, VERIFIED, NOT merged/deployed, NOT confirmed live". Checked against GitHub: PR #2 `state=open merged=false head=1460b6d`;
  origin/main is `2368c6d`, without the fix. Check runs on 1460b6d: test-sqlite success, test-postgres success, build success (backs actions.md "CI green").
  Memory's "wrong-client invalid_grant is 400" matches the code (`http.StatusBadRequest`). No false claims found.

## Overall
C1-C6: 6/6 CONFIRMED at 1460b6d. Nothing REFUTED. Not merged, not deployed, not confirmed live by the owner.
