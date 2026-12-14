# WHAT: Verifier loop 4 for refresh-rotation-fix
# WHY: independent re-check of V1-V6 and full re-derivation of (a) AC-5 O2 gap and (b) M7 row
# SUPERSEDES: VERIFY-refresh-rotation-3.md (loop 3)
# SUPERSEDED-BY: nothing -- current
# EVIDENCE: tested sha 6675ee2 (origin/claude_refresh-rotation-fix)

| claim | result | evidence |
|---|---|---|
| V1 | CONFIRMED | `go vet ./... && go test -count=1 ./...` at 6675ee2: vet clean; ok for root, pkg/db, pkg/oauth/token, pkg/providers, pkg/proxy, pkg/tokens |
| V2 | CONFIRMED | `git diff --name-only origin/main...6675ee2 -- *.go` = token.go + refresh_rotation_test.go. token.go: new var `newRefreshToken` stored + returned; `p.db.RevokeToken(refreshToken)` revokes the presented old token. token.go unchanged since bf6f5be (only test, MUTATION md, VERIFY-3, memory.md changed). |
| V3 | PENDING | |
| V4 | CONFIRMED | M5 by hand (`RevokeToken(newRefreshToken)`): FAIL TestRefreshGrantKeepsNewTokenAndRevokesOld (REFRESH-KILLS-NEW-TOKEN, :69) and TestRefreshChainCarriesIdentityScopeAndRefusesReplay (REVOKE-WRONG-TOKEN, :182). Restored with git checkout; status clean. |
| V5 | PENDING | |
| V6 | PENDING | |
| a  | CONFIRMED | O2 (token.go:331 new row `ExpiresAt: time.Now()`): FAIL :200 NEW-ACCESS-REJECTED "token has expired". Old-access-stays-valid isolated via pkg/db/db.go:291 refresh-branch no-op (`1 = 0 AND`): FAIL :203 OLD-ACCESS-STILL-VALID (+ :82 OLD-REFRESH-NOT-RETIRED). Dropping the handler revoke call: FAIL :182 REVOKE-WRONG-TOKEN + :82. Comment-only control on token.go: ok. All restored; tree clean. TokenManager.validateAccessToken checks Revoked and ExpiresAt (pkg/tokens/manager.go:124-131). |
| b  | CONFIRMED | MUTATION-refresh-rotation.md M7 = born-expired access token, FIRED in TestRefreshChainCarriesIdentityScopeAndRefusesReplay, control EQUIVALENT. My run: same test fails at :200; comment-only control ok. Consistent. |
