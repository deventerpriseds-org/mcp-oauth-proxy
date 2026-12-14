# WHAT: Verifier loop 4 for refresh-rotation-fix
# WHY: independent re-check of V1-V6 and full re-derivation of (a) AC-5 O2 gap and (b) M7 row
# SUPERSEDES: VERIFY-refresh-rotation-3.md (loop 3)
# SUPERSEDED-BY: nothing -- current
# EVIDENCE: tested sha 6675ee2 (origin/claude_refresh-rotation-fix)

| claim | result | evidence |
|---|---|---|
| V1 | CONFIRMED | `go vet ./... && go test -count=1 ./...` at 6675ee2: vet clean; ok for root, pkg/db, pkg/oauth/token, pkg/providers, pkg/proxy, pkg/tokens |
| V2 | CONFIRMED | `git diff --name-only origin/main...6675ee2 -- *.go` = token.go + refresh_rotation_test.go. token.go: new var `newRefreshToken` stored + returned; `p.db.RevokeToken(refreshToken)` revokes the presented old token. token.go unchanged since bf6f5be (only test, MUTATION md, VERIFY-3, memory.md changed). |
| V3 | CONFIRMED (improved) | Diff bf6f5be..6675ee2 in the test = only the tokens import + TokenManager setup + 2 assertions. AC-5 moves PARTIAL to COVERED (O2 now FIRES at :200). AC-11 moves PARTIAL to COVERED via the real validator (isolated db mutation FIRES OLD-ACCESS-STILL-VALID at :203). Unchanged partials: AC-7 (secret charset/length), AC-8 (empty-scope half), AC-32 (total call count). Now 9 covered, 3 partial, 0 not. AC-33 (live deploy + owner confirmation) still not covered by anything here. |
| V4 | CONFIRMED | M5 by hand (`RevokeToken(newRefreshToken)`): FAIL TestRefreshGrantKeepsNewTokenAndRevokesOld (REFRESH-KILLS-NEW-TOKEN, :69) and TestRefreshChainCarriesIdentityScopeAndRefusesReplay (REVOKE-WRONG-TOKEN, :182). Restored with git checkout; status clean. |
| V5 | CONFIRMED | Since bf6f5be the test only gained assertions, so no earlier assertion became vacuous. Re-ran V5a (`if false && tokenData.Revoked {`): FAIL :210 OLD-REFRESH-REPLAYABLE (status 200). Restored. |
| V6 | CONFIRMED | token.go is unchanged since bf6f5be, so the loop-3 conclusion stands: G-4 (the old access token is revoked on refresh) is introduced by the diff, and no other new defect. NEW: the test now ASSERTS G-4 (OLD-ACCESS-STILL-VALID). G-4 is locked in as intended behaviour, so reversing that decision would require changing the test. CI on 6675ee2: Tests run 49324843498 (test-sqlite + test-postgres success); Build run 49324843510 success. |
| a  | CONFIRMED | O2 (token.go:331 new row `ExpiresAt: time.Now()`): FAIL :200 NEW-ACCESS-REJECTED "token has expired". Old-access-stays-valid isolated via pkg/db/db.go:291 refresh-branch no-op (`1 = 0 AND`): FAIL :203 OLD-ACCESS-STILL-VALID (+ :82 OLD-REFRESH-NOT-RETIRED). Dropping the handler revoke call: FAIL :182 REVOKE-WRONG-TOKEN + :82. Comment-only control on token.go: ok. All restored; tree clean. TokenManager.validateAccessToken checks Revoked and ExpiresAt (pkg/tokens/manager.go:124-131). |
| b  | CONFIRMED | MUTATION-refresh-rotation.md M7 = born-expired access token, FIRED in TestRefreshChainCarriesIdentityScopeAndRefusesReplay, control EQUIVALENT. My run: same test fails at :200; comment-only control ok. Consistent. |

## Verdict
Tested sha 6675ee2. V1-V6, a, b: all CONFIRMED. 0 REFUTED, 0 NOT REACHED. Repo-unit-level only: no live deploy check (AC-33).
