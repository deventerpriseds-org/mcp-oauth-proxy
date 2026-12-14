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
| a  | PENDING | |
| b  | PENDING | |
