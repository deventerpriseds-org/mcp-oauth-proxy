# VERIFY-refresh-rotation-3
# WHAT:       Verify loop 3 for claude_refresh-rotation-fix at bf6f5be (claims V1-V6)
# WHY:        Independent re-check after committed tests b4c0ef6/f067a96 + mutation table
# SUPERSEDES: nothing (loops 1-2 are prior loops, not superseded)
# SUPERSEDED-BY: nothing -- current
# EVIDENCE:   commands + output inline below

Head verified: bf6f5be (detached, origin/claude_refresh-rotation-fix)

## V1 vet + test -- CONFIRMED
```
$ go vet ./...; echo VET_RC=$?          -> VET_RC=0
$ go test -count=1 ./...; echo TEST_RC=$? -> TEST_RC=0 (all packages ok: root, pkg/db, pkg/oauth/token, pkg/providers, pkg/proxy, pkg/tokens)
$ go test -count=1 ./pkg/oauth/token/ -run Refresh -v
--- PASS: TestRefreshGrantKeepsNewTokenAndRevokesOld (0.02s)
--- PASS: TestRefreshChainCarriesIdentityScopeAndRefusesReplay (0.02s)
--- PASS: TestRefreshWrongClientDoesNotBurnOwnersToken (0.02s)
--- PASS: TestRefreshStoreFailureKeepsOldToken (0.02s)
ok  github.com/obot-platform/mcp-oauth-proxy/pkg/oauth/token 0.089s
```
## V2 only non-test Go change -- CONFIRMED
```
$ git diff --name-only origin/main...HEAD -- '*.go'
pkg/oauth/token/refresh_rotation_test.go
pkg/oauth/token/token.go
$ git diff 1460b6d HEAD --stat -- '*.go'
 pkg/oauth/token/refresh_rotation_test.go | 157 +++-  (only file; no non-test Go change since loop 2)
```
token.go diff (whole): `refreshToken = fmt.Sprintf(...)` becomes `newRefreshToken := fmt.Sprintf(...)`; `newTokenData.RefreshToken`
and `response.RefreshToken` use `newRefreshToken`; `p.db.RevokeToken(refreshToken)` is untouched, so it now receives
`r.FormValue("refresh_token")`, the PRESENTED old token. Plus a 3-line comment. Store-then-revoke order unchanged.
## V3 AC coverage -- CONFIRMED WITH CAVEATS (7 covered, 5 partial, 0 not)
Read from refresh_rotation_test.go at bf6f5be against AC-refresh-rotation.md section 1.

| AC | Verdict | What the test asserts / what it misses |
|---|---|---|
| AC-5 new AT accepted by TokenManager | PARTIAL | Store row `Revoked==false` only; never calls `tokens.TokenManager`, never checks `ExpiresAt`. Proven gap: mutation O2 (new AT issued already expired) is INERT on all 4 tests. |
| AC-6 3-step chain | COVERED | loop i=1..3: 200, new row live, prior AT revoked, replay 401 |
| AC-7 identity + format | PARTIAL (mostly) | row UserID/GrantID/ClientID/Scope and `u1:g1:` prefix + 3 parts asserted; 43-char `[A-Za-z0-9_-]` secret not asserted |
| AC-8 scope carried | PARTIAL (main half covered) | row and response scope == "mcp" with `scope=admin` requested (M2/M3 fire). Empty-scope `omitempty` half not tested |
| AC-11 old AT rejected | PARTIAL | store row `Revoked` (`OLD-ACCESS-NOT-RETIRED`); not via TokenManager. My probe shows TokenManager agrees: `old AT err=token has been revoked` |
| AC-13 replay refused | COVERED (status) | 401 asserted each step; `error_description` and "no new row created" not asserted |
| AC-15 wrong client | COVERED | c2 -> 400, then c1 -> 200 (owner not burned) |
| AC-20 store failure | COVERED | 500, zero RevokeToken calls, old RT still unrevoked |
| AC-28 lost-response retry 401 | COVERED | same replay assertion as AC-13 |
| AC-32 no extra DB calls | PARTIAL | exactly one RevokeToken call with arg == presented RT asserted; total call count not asserted |
| Regression (AC-22/23) | COVERED | real SQLite; M5 fires two tests (below) |
## V4 mutations -- CONFIRMED
Run twice: once with `mutate.sh` (named must-fail test, comment-only control), then by hand (edit token.go,
`go test -count=1 ./pkg/oauth/token/ -run Refresh -v`, `git checkout -- pkg/oauth/token/token.go`).
After every run: `git diff --quiet HEAD -- pkg/ && echo "pkg clean vs HEAD"` -> pkg clean vs HEAD.

| # | Mutation | mutate.sh | Observed failure (hand run) |
|---|---|---|---|
| M1 | insert `_ = p.db.RevokeToken(refreshToken)` before `StoreToken` | FIRED (control EQUIVALENT), exit 0, for TestRefreshStoreFailureKeepsOldToken | `REVOKE-BEFORE-STORE: old token revoked [u1:g1:seedrefresh] although the new one was never stored`; also the chain test: `REVOKE-WRONG-TOKEN ... revoked [u1:g1:seedrefresh u1:g1:seedrefresh]` |
| M5 | `RevokeToken(refreshToken)` -> `RevokeToken(newRefreshToken)` (the original bug) | FIRED (control EQUIVALENT), exit 0, for BOTH TestRefreshChain... and TestRefreshGrantKeeps... | `REFRESH-KILLS-NEW-TOKEN: the freshly issued token is revoked...` and `REVOKE-WRONG-TOKEN: refresh #1 revoked [u1:g1:-BhF5...], want exactly [u1:g1:seedrefresh]` |
| O1 (mine) | revoke removed: `if err := error(nil); err != nil {` | FIRED (control EQUIVALENT), exit 0, for TestRefreshGrantKeeps... and TestRefreshChain... | `OLD-REFRESH-NOT-RETIRED`; `REVOKE-WRONG-TOKEN: refresh #1 revoked []` |
| O2 (mine) | refresh path's new row `ExpiresAt: time.Now()` (access token born expired) | **INERT**, exit 1 | all 4 PASS. Real coverage gap (AC-5): a refresh that hands back a dead access token passes the suite. Not a defect in this diff. |

Note: a first `mutate.sh` pass with must-fail pattern `FAIL` returned UNDETERMINED (exit 4) for M1/M5/O1. It needs a test name. Those runs were discarded, not counted.
## V5 non-vacuous -- CONFIRMED
| Mutation | mutate.sh | Hand-run failure |
|---|---|---|
| V5a: `if false && tokenData.Revoked {` (replay returns 200) | FIRED (control EQUIVALENT) for TestRefreshChain... | `OLD-REFRESH-REPLAYABLE: refresh #1 replay status 200: {"access_token":"u1:g1:Cbw...","scope":"mcp"}` |
| V5b: inside the wrong-client branch, `_ = p.db.RevokeToken(refreshToken)` before the 400 (foreign client burns owner's token, still refused) | FIRED (control EQUIVALENT) for TestRefreshWrongClientDoesNotBurnOwnersToken | `WRONG-CLIENT-BURNED-OWNER: owner's refresh after the foreign attempt: 401 {"error":"invalid_grant","error_description":"Token has been revoked"}` |
| M1, M5, O1 above | FIRED | the store-failure, regression and rotation assertions each fail on their own defect |
The one vacuity found is O2 / AC-5: nothing checks that the issued access token validates or is unexpired.
## V6 new defects / G-4 -- G-4 CONFIRMED as introduced by the diff; no other new defect found
Probe (throwaway `zz_probe_test.go`, deleted after; validates through the real `tokens.NewTokenManager(store).GetTokenInfo`):
```
--- BRANCH token.go
before refresh: old AT err=<nil>
refresh code=200; old AT err=token has been revoked; new AT err=<nil>
--- MAIN token.go (git show origin/main:pkg/oauth/token/token.go)
before refresh: old AT err=<nil>
refresh code=200; old AT err=<nil>; new AT err=token has been revoked
```
- **Introduced by the diff?** Yes, relative to main: on main the OLD access token survived a refresh. Cause: `db.RevokeToken`
  flips `revoked` on the whole ROW (access and refresh hashes live in the same row, db.go:273-297). The diff now revokes the
  old row instead of the new one. This is what upstream's code intended ("Revoke the old refresh token") and it is standard
  for rotation. On main the new access token was dead instead, which is the production bug.
- **Could it break a real client?** Inference, not measured against a real client. Only in a narrow window: a client that
  refreshes while other requests are still in flight on AT0 gets 401 on those. If its 401 handler then refreshes again with
  RT0 because it has not saved RT1 yet, it gets 401 `invalid_grant` ("Token has been revoked") and must re-auth. The same
  applies to a lost refresh response retried with RT0 (AC-28): on main that retry succeeded, now it is a 401. A client that
  saves the new token pair before reusing it is unaffected. Access and refresh lifetimes are both 30 days
  (token.go:22,24), so clients that only refresh on expiry should rarely hold a live AT0. Net: lower risk than main, where
  every refresh logged out. Only AC-33 (live, owner-confirmed) settles it.
- **Other gap-list items** (G-2 race, G-3 reuse detection, G-5 cookie path, G-6 revoke fail-open, G-7..G-11): pre-existing.
  `git diff origin/main...HEAD -- '*.go'` touches only the 3 lines in handleRefreshTokenGrant, with no change to order,
  queries, db.go, validatetoken.go or handlerutils. G-2 is unchanged in kind. AC-28 retry-now-401 is a behaviour change
  of the same nature as G-4.

## Verdict
V1 CONFIRMED | V2 CONFIRMED | V3 CONFIRMED with caveats (AC-5, AC-7, AC-8, AC-11, AC-32 partial; AC-5 gap proven by INERT O2)
| V4 CONFIRMED (M1, M5 FIRED; own O1 FIRED, own O2 INERT = coverage gap) | V5 CONFIRMED | V6 G-4 introduced-by-diff CONFIRMED, intended rotation semantics, low client risk (inference).
Not live: AC-33 (deploy + owner confirmation) is not covered by anything here.
