# VERIFY-refresh-rotation-1
# WHAT:       independent verification of branch claude_refresh-rotation-fix (cda56de) vs origin/main (2368c6d)
# WHY:        implementer claims refresh_token grant revoked the token it had just issued; fix + test added
# SUPERSEDES: nothing.  SUPERSEDED-BY: nothing -- current.
# EVIDENCE:   commands and outputs inline below (run 2026-12-13 in an isolated worktree, detached at cda56de)

Diff under test: `pkg/oauth/token/token.go` (handleRefreshTokenGrant: `refreshToken = ...` -> `newRefreshToken := ...`,
used in StoreToken row + response) and new `pkg/oauth/token/refresh_rotation_test.go`.

## C1: CONFIRMED

Observation, `git show origin/main:pkg/oauth/token/token.go | grep -n refreshToken`:
```
262:	refreshToken := r.FormValue("refresh_token")
317:	refreshToken = fmt.Sprintf("%s:%s:%s", tokenData.UserID, tokenData.GrantID, refreshTokenSecret)
343:	if err := p.db.RevokeToken(refreshToken); err != nil {
351:		RefreshToken: refreshToken,
```
Line 317 reassigns the variable to the NEW token before line 343 revokes it.

Ran the new test against main's token.go (`git show origin/main:pkg/oauth/token/token.go > pkg/oauth/token/token.go`,
`go test ./pkg/oauth/token/ -run TestRefreshGrantKeepsNewTokenAndRevokesOld -count=1 -v`):
```
refresh_rotation_test.go:66: REFRESH-KILLS-NEW-TOKEN: the freshly issued token is revoked, so the client is logged out on its next call
--- FAIL: TestRefreshGrantKeepsNewTokenAndRevokesOld (0.04s)
FAIL	github.com/obot-platform/mcp-oauth-proxy/pkg/oauth/token	0.045s
```
Restored with `git checkout -- pkg/oauth/token/token.go`; `git diff HEAD --stat` empty afterwards.
Mechanism (read pkg/db/db.go RevokeToken): hash(newRefresh) matches no access_token, so the second UPDATE
matches the NEW row's refresh_token and revokes it; the OLD row is never touched (also shown live in C5 main run below).

## C2: CONFIRMED

`go test ./... -count=1` on cda56de: every package `ok` or `[no test files]` (root, pkg/db, pkg/oauth/token,
pkg/providers, pkg/proxy, pkg/tokens all `ok`). `go vet ./...; echo rc=$?` -> `vet rc=0`, no output.
`go test ./pkg/oauth/token/ -run TestRefreshGrant -count=1 -v` -> `--- PASS: TestRefreshGrantKeepsNewTokenAndRevokesOld`.

"Usable" was checked beyond the store flag. A throwaway test (C5) passed the new access token through the
proxy's real validator, `tokens.NewTokenManager(store).GetTokenInfo(newAT)`:
`NEW access token accepted by tokens.TokenManager`. Old row: `OLD access token rejected: token has been revoked`,
and replaying the old refresh token returns 401 (C5). Against main's token.go the same check printed
`NEW access token rejected by TokenManager: token has been revoked`.

## C3: CONFIRMED

Code (cda56de token.go): `newRefreshToken := fmt.Sprintf(...)` is used in `newTokenData.RefreshToken` (stored row)
and in `types.TokenResponse{RefreshToken: newRefreshToken}`. `RevokeToken(refreshToken)` now receives the
untouched `r.FormValue("refresh_token")`. Test side: `GetTokenByRefreshToken(resp.RefreshToken)` finds a live row,
so the response token is the one stored. Throwaway test: response refresh token `u1:g1:YXZu...` differs from
`u1:g1:oldrefresh`, and a second refresh with it returned 200.
Mutation 2 (response returns `refreshToken`, the old one) makes the test fail:
`refresh_rotation_test.go:71: REFRESH-KILLS-NEW-TOKEN: new refresh token unusable (err=<nil>)`.
Gap (minor): the committed test does not assert directly that the access-token row and the refresh-token row
are the same row. The code builds both on one struct, so this is a test-strength note, not a defect.

## C4: CONFIRMED

`grep -rn "RevokeToken\|GetTokenByRefreshToken\|StoreToken\|\.GetToken(" --include=*.go . | grep -v _test.go`:
callers are token.go (auth-code grant 236, refresh 265/336/346), callback.go:308 (StoreToken), validate/
validatetoken.go:173/205 (cookie refresh path), revoke/revoke.go:103-123, tokens/manager.go:119 (GetToken), db.go.
The diff touches only lines inside handleRefreshTokenGrant; no interface, signature or db.go change, so no other
consumer's input changes.
db.go RevokeToken: `UPDATE ... WHERE access_token = hash(token)`; only if RowsAffected == 0 does it run the
`refresh_token = hash(token)` UPDATE. For a collision, some row's access_token would have to equal the old
refresh token string. Every token in the codebase is `user:grant:` + `GenerateRandomString(32)` (32 bytes from
crypto/rand, base64url, pkg/encryption/random.go), generated independently for access and refresh. A collision
means a 256-bit random collision, so it is negligible. RefreshToken has `uniqueIndex` (types.go:40), so the
second UPDATE hits at most one row: the OLD row.
Behaviour change worth knowing: revoking the old row also revokes the OLD ACCESS token, because both live on one
row. On main the old access token stayed valid after refresh (its row was never revoked). Shown live:
`OLD access token rejected: token has been revoked`. This is standard rotation, but a client that sends the old
access token while a refresh is in flight will now get a 401.

## C5: CONFIRMED (with one residual race, pre-existing)

Throwaway external test `pkg/oauth/token/zz_adversarial_tmp_test.go` (package token_test; deleted afterwards,
`git status --short` then showed only `?? docs/qc-evidence/`). Output on cda56de:
```
refresh#1: 200 access=true refresh=u1:g1:YXZuzuXa2BKzuG4uiZD8FCPsYKnXXs_tQ4M3RHu8cH8
NEW access token accepted by tokens.TokenManager
OLD access token rejected: token has been revoked
replay OLD refresh: 401 map[error:invalid_grant error_description:Token has been revoked]
refresh#2 with NEW refresh: 200 hasAT=true
replay refresh#1's token after refresh#2: 401 map[error:invalid_grant error_description:Token has been revoked]
cross-client c2 using c1 token: 400 map[error:invalid_grant error_description:Token does not belong to the requesting client]
c1 after c2's failed attempt: 200
garbage token: 401 map[error:invalid_grant error_description:Invalid refresh token]
--- PASS: TestAdvReplayAndChain
```
- Replaying the old token gives 401 invalid_grant: yes.
- Second refresh with the new token gives 200, and its access token is accepted by TokenManager: yes.
- Cross-client is refused (400 invalid_grant, the pre-existing status for that branch), and the refused attempt
  does not burn the owner's token (c1 then refreshes with 200).

**RESIDUAL DEFECT: concurrent replay (TOCTOU).** 20 goroutines refreshing with the SAME old token at once:
```
cda56de runs: 200:2/401:18, 200:4, 200:3, 200:7, 200:3, 200:8  (of 20)
origin/main : 200:20  (old token never revoked, so unlimited replay)
```
The flow is check `Revoked` -> StoreToken -> RevokeToken, with no transaction and no conditional
`UPDATE ... WHERE revoked = false` that has to affect exactly one row. Several requests racing on one refresh token
each mint a valid token pair. The branch is strictly better than main (main allowed every replay, at any time),
but single-use is not enforced under concurrency. This was found on SQLite (`db.New("")`); Postgres is not tested
here and is likely the same or worse, since nothing serialises the requests.

## C6: CONFIRMED

`/usr/local/bin/mutate.sh` (symlink to eds-claude-skills scripts/mutate.sh). Anchor
`	if err := p.db.RevokeToken(refreshToken); err != nil {` (1 match) -> `RevokeToken(newRefreshToken)`:
```
mutation run: 'TestRefreshGrantKeepsNewTokenAndRevokesOld' failed with the defect reinstated.
FIRED (control EQUIVALENT): ... failed with the defect reinstated and passed with a comment-only edit,
        so the FIRED is about behaviour, not the file's identity. The guard is real.
restored: pkg/oauth/token/token.go matches HEAD
mutate rc=0
```
(A first attempt that passed the failure message as the pattern returned UNDETERMINED rc=4. That was a pattern-argument
mistake on my side and nothing was concluded from it; it was re-run with the test name.)
Extra mutations (--no-control), both FIRED and restored to HEAD:
- M2, response returns the old token: `REFRESH-KILLS-NEW-TOKEN: new refresh token unusable`
- M3, revoke call removed: `OLD-REFRESH-NOT-RETIRED: the old refresh token is still live after rotation`
`git diff HEAD --stat` afterwards: empty.

## Extra findings in the refresh path (none introduced by this diff)

1. **Concurrent replay race (C5)**: one refresh token can be redeemed several times in parallel (2 to 8 of 20 here).
   It needs an atomic consume, for example a conditional revoke whose RowsAffected must be 1 before issuing.
2. **Revoke failure fails open**: `if err := p.db.RevokeToken(refreshToken); err != nil { log.Printf(...) }`. The
   new pair is already stored and returned, so on a DB error the old refresh token stays live with no signal to the client.
3. **Cookie refresh path never retires the old token**: `pkg/oauth/validate/validatetoken.go refreshAccessToken`
   (lines ~157-245) stores a new pair and sets cookies, but never calls RevokeToken on the old refresh token, so
   every cookie-refreshed session leaves a live, replayable refresh token behind. It does not have the
   "revokes the new one" bug, but rotation is not enforced there. The diff does not touch it.
4. Status inconsistency: invalid_grant is returned as 401 (revoked/expired/unknown) and as 400 (wrong client).
   RFC 6749 §5.2 specifies 400 for invalid_grant. This is pre-existing; clients key on the `error` field, so it is low impact.
5. callback.go:301 still sets `ExpiresAt: time.Now().Add(time.Hour)` for UI-flow tokens, while token.go uses the
   fork's 30-day AccessTokenLifetime. This is pre-existing and outside the diff; noted only.

## Overall

C1 CONFIRMED, C2 CONFIRMED, C3 CONFIRMED, C4 CONFIRMED, C5 CONFIRMED (sequential replay refused, chain works,
cross-client refused; concurrent replay still partly succeeds, pre-existing and improved vs main), C6 CONFIRMED.
Verdict on the diff: the fix is correct and its test is real. Recommended follow-ups before calling refresh
"hardened": atomic single-use consume (finding 1), and rotation in the cookie path (finding 3).
Backend-only change; there are no UI claims.
