<!--
WHAT:          independent acceptance criteria + spelling table for the refresh-token rotation fix
               in handleRefreshTokenGrant (pkg/oauth/token/token.go), plus an AC -> coverage map.
WHY:           production: after ChatGPT / Claude refreshed a token the client was logged out; the
               live DB showed every refreshed token row revoked 0.0s after it was created.
SUPERSEDES:    nothing
SUPERSEDED-BY: nothing -- current
EVIDENCE:      diff origin/main..origin/claude_refresh-rotation-fix -- pkg/ (fetched 2026-12-14);
               sections 1-2 written cold from source BEFORE reading the implementer's VERIFY files.
-->

# Acceptance criteria: refresh-token rotation fix (independent, cold)

Status: sections 0-2 written cold; section 3 written after reading the implementer's evidence.

## 0. Sources read (all on `origin/claude_refresh-rotation-fix`)

- `pkg/oauth/token/token.go`: whole file. `ServeHTTP` (client auth, grant switch) and
  `handleRefreshTokenGrant` (lines 261-360).
- `pkg/db/db.go`: `GetClient`, `GetGrant`, `hashToken`, `StoreToken`, `GetToken`,
  `GetTokenByRefreshToken`, `RevokeToken`, `CleanupExpiredTokens`.
- `pkg/types/types.go` (`TokenData`), `pkg/types/oauth_types.go` (`TokenResponse`, `OAuthError`).
- `pkg/tokens/manager.go` `validateAccessToken`: the consumer of the access token this handler issues.
- `pkg/oauth/validate/validatetoken.go` `refreshAccessToken`: a SECOND, cookie-based refresh path.
- `pkg/encryption/random.go` (`GenerateRandomString` = `base64.RawURLEncoding`, so secrets are
  `[A-Za-z0-9_-]`, 43 chars for 32 bytes, never `:` `+` `/` `=`).
- `pkg/handlerutils/handlerutils.go` `JSON` (sets only `Content-Type`).
- `pkg/proxy/proxy.go:214,228` (route `POST <prefix>/token`, wrapped in CORS + rate limit).

### Facts from the code that the ACs depend on

| # | fact | where |
|---|---|---|
| F1 | The refresh token is NEVER parsed into `user:grant:secret` on the refresh path. Lookup is `sha256(whole presented string)` == `refresh_token` column. The new token's user and grant come from the DB row, not the presented string. | `db.go GetTokenByRefreshToken`, `token.go:265,320` |
| F2 | `GetTokenByRefreshToken` filters `refresh_token_expires_at > now` in SQL but does NOT filter `revoked`. So expired => lookup error ("Invalid refresh token"); revoked => row returned, then the handler's `Revoked` check fires. | `db.go` |
| F3 | `RevokeToken(s)` first tries `access_token = sha256(s)`, then `refresh_token = sha256(s)`, and flips `revoked`/`revoked_at` on the WHOLE ROW. Revoking the old refresh token therefore also revokes the old ACCESS token. It returns nil when 0 rows match. | `db.go RevokeToken` |
| F4 | Order in the handler: lookup -> revoked -> expired -> client match -> `GetGrant` -> mint -> `StoreToken` -> `RevokeToken(old)` -> 200. A `RevokeToken` error is only logged; the 200 still goes out. | `token.go:261-360` |
| F5 | The defect: upstream reassigned `refreshToken` to the NEW string before `RevokeToken(refreshToken)`, so the NEW row was revoked and the OLD row stayed live. That exactly matches the production row data ("revoked 0.0s after creation"). | diff |
| F6 | Error codes this handler returns: unknown/expired/revoked => **401** `invalid_grant`; wrong client => **400** `invalid_grant`; grant missing => **400** `invalid_grant`; store failure => **500** `server_error`. RFC 6749 §5.2 says `invalid_grant` is a 400. The 401s are PRE-EXISTING. | `token.go` |
| F7 | Parameters come from `r.FormValue`, which merges the POST body AND the URL query string (body first). Client auth reads only the form `client_secret`; HTTP Basic is not read. | `token.go ServeHTTP` |
| F8 | The request `scope` parameter is ignored. The response and new row copy `tokenData.Scope`. `TokenData` has no resource/audience column, so there is nothing to carry for RFC 8707 `resource`. | `token.go`, `types.go` |
| F9 | Read-check-write is not atomic: no transaction, no conditional `UPDATE ... WHERE revoked=false`. | `token.go`, `db.go` |
| F10 | The access-token consumer (`tokens/manager.go`) splits the access token on `:`, requires exactly 3 parts, then checks `GetToken` + `Revoked` + `ExpiresAt` + `GetGrant`. That is where "logged out" becomes visible to a client. | `manager.go:70-148` |
| F11 | **A parallel refresh path exists**: `validate.refreshAccessToken` (cookie flow) mints a new row and NEVER revokes the old refresh token. The diff does not touch it. | `validatetoken.go:160-245` |
| F12 | No `Cache-Control: no-store` / `Pragma: no-cache` on the token response (RFC 6749 §5.1). Pre-existing. | `handlerutils.JSON` |

Existing system this extends (not duplicates): the single refresh grant in `handleRefreshTokenGrant`.
The fix is a one-variable rename inside it, with no new store or path. Note F11: a second refresh
implementation already exists in `validatetoken.go`, and it does no rotation at all. The diff neither
reconciles it nor makes it worse.

## 1. Acceptance criteria

Legend. **MUST** = this diff must satisfy it. **PRE** = pre-existing behaviour; the diff must not make
it worse (the AC records today's verdict so a change shows up). Setup for all ACs: a SQLite `db.Store`
(or a `TokenStore` fake where stated), one registered public client `C1` (`token_endpoint_auth_method=none`),
a second registered client `C2`, a grant `G1` for user `U1` owned by `C1`, and one token row `R0`
issued through the authorization-code path (so its format and hashing are real), plaintext refresh
token `RT0` and access token `AT0`.

### Happy path

| # | Given / When / Then | Tag | Observed via |
|---|---|---|---|
| AC-1 | Given `R0` live, when `C1` POSTs `grant_type=refresh_token&client_id=C1&refresh_token=RT0`, then status is **200**, body has non-empty `access_token` `AT1` and `refresh_token` `RT1`, `token_type=="Bearer"`, `expires_in==2592000`. | MUST | httptest recorder, JSON decode |
| AC-2 | Same request: `RT1 != RT0`, `AT1 != AT0`, `AT1 != RT1`. | MUST | string compare. **Kills F5 directly: under the bug the response already carried a fresh RT1, so this alone does NOT detect the bug; it is necessary, not sufficient.** |
| AC-3 | After AC-1, the DB row found by `GetTokenByRefreshToken(RT1)` has `Revoked==false` and `RevokedAt==nil`. | MUST | `db.GetTokenByRefreshToken`. **The regression assertion: under the bug this row had `Revoked==true`.** |
| AC-4 | After AC-1, the row for `RT0` has `Revoked==true` and `RevokedAt != nil`, with `RevokedAt` no earlier than the request start. | MUST | `db.GetTokenByRefreshToken(RT0)` (it returns revoked rows, F2). **Under the bug this row stayed `Revoked==false`.** |
| AC-5 | After AC-1, `tokens.TokenManager` validates `AT1` with no error, and the returned `UserID==U1`, `GrantID==G1`. | MUST | `TokenManager.GetTokenInfo(AT1)`. This is the client-visible "still logged in" check (F10), not a DB proxy. |
| AC-6 | **Chain**: using `RT1`, a second refresh returns 200 with `RT2`. A third, using `RT2`, returns 200 with `RT3`. After each step exactly one row in the chain is live (the newest) and every earlier one is revoked. | MUST | 3 sequential handler calls, then a row-state scan. This is the production scenario end to end: under the bug, step 2 fails with 401 "Token has been revoked". |
| AC-7 | The new row copies `UserID`, `GrantID` and `Scope` from the OLD ROW, and `ClientID==C1`. `AT1` and `RT1` both start with `U1 + ":" + G1 + ":"` and have exactly 3 `:`-separated parts, with a 43-char `[A-Za-z0-9_-]` secret. | MUST (carried over; the rename must not change it) | row fields + regex `^U1:G1:[A-Za-z0-9_-]{43}$` |
| AC-8 | Response `scope` == old row `Scope` byte for byte. When the old row's scope is empty, `scope` is absent from the JSON (`omitempty`), not `""`. | MUST (carried) | JSON decode into `map[string]any` |
| AC-9 | New row `ExpiresAt` and `RefreshTokenExpiresAt` are each within [now+30d-5s, now+30d+5s]. | PRE (sliding refresh lifetime: every rotation restarts the 30-day clock, so a session never ends while it is used) | row fields |
| AC-10 | The DB holds hashes, not plaintext: no row has `refresh_token == RT1` or `access_token == AT1` as a raw column value. | PRE | raw `SELECT` via gorm |
| AC-11 | Old ACCESS token `AT0` is REJECTED by `TokenManager` after the refresh, with "token has been revoked" (F3, row-level revoke). | MUST, **as a stated consequence**; this was not true under the bug (AT0 stayed valid). See Gaps G-4: the owner should confirm it is wanted. | `TokenManager.GetTokenInfo(AT0)` returns an error |

### Error states

| # | Given / When / Then | Tag | Observed via |
|---|---|---|---|
| AC-12 | Unknown refresh token (well-formed `U1:G1:<43 random>`, never issued) => **401** `{"error":"invalid_grant"}`. No row created, none revoked. | PRE | status, body, row count before = after |
| AC-13 | Revoked refresh token (`RT0` after AC-1) presented again => **401** `invalid_grant`, `error_description` "Token has been revoked". No new row is created. | MUST (now reachable on the old token; before the fix the OLD token was never revoked, so it kept succeeding) | status, body, row count |
| AC-14 | Expired refresh token (row with `RefreshTokenExpiresAt` = now-1s) => **401** `invalid_grant`. Description is "Invalid refresh token", because the SQL filter hides the row (F2). No row created, none revoked. | PRE | status, body |
| AC-15 | `RT0` presented with `client_id=C2` (registered, public) => **400** `invalid_grant` "Token does not belong to the requesting client". `R0` remains `Revoked==false` and `RT0` still refreshes for `C1` afterwards. | MUST (no revocation may happen before the client check, so another client cannot burn the owner's token) | status, then a follow-up AC-1 call succeeds |
| AC-16 | `client_id` missing => **401** `invalid_client`. `client_id` unregistered => **401** `invalid_client`. Confidential client with a missing or wrong `client_secret` => **401** `invalid_client`. In all three, `R0` is untouched. | PRE | status, body, `R0.Revoked==false` |
| AC-17 | `refresh_token` parameter absent or empty => **401** `invalid_grant` (hash of "" matches nothing). RFC 6749 §5.2 would call this `invalid_request`/400. | PRE | status, body |
| AC-18 | Malformed token, any spelling in section 2 rows S-6..S-16 => **401** `invalid_grant`. No row created, none revoked. | PRE | per-row table test |
| AC-19 | Grant deleted (or `GetGrant` errors) while the token row is live => **400** `invalid_grant` "Grant not found". No new row, and `R0` NOT revoked. | PRE | fake store, or delete the grant row |
| AC-20 | `StoreToken` fails => **500** `server_error`, and `RevokeToken` is NOT called, so `R0` stays live and `RT0` still works on retry. | MUST (store-then-revoke order is load-bearing: had the fix moved the revoke above the store, a DB hiccup would log the user out) | fake `TokenStore` recording call order |
| AC-21 | `RevokeToken` returns an error => response is still **200** with `AT1`/`RT1`, `RT1` is live, and the old row stays unrevoked (logged only). | PRE (a fail-open window: the old token stays usable until expiry). Diff must not turn this into a 500 that strands the client after `RT1` was already stored. | fake `TokenStore` |
| AC-22 | `RevokeToken` is called with exactly the PRESENTED string `RT0`, never the newly minted refresh token, the new access token, or an empty string. | MUST (the narrowest statement of the fix) | fake `TokenStore` captures the argument |

### Regression guard (the exact production failure)

| # | Given / When / Then | Tag | Observed via |
|---|---|---|---|
| AC-23 | Against the REAL `db.Store` (not a fake), after one refresh: the row created by the refresh has `revoked=false` and `revoked_at IS NULL`, and the predecessor row has `revoked=true`. Run the same test against the pre-fix `token.go`: it must FAIL on this assertion. | MUST | real SQLite; mutation-prove by restoring the `refreshToken = fmt.Sprintf(...)` reassignment |
| AC-24 | The new test fails if the fix is reverted (mutation: replace `newRefreshToken :=` with `refreshToken =` and its 2 uses). `scripts/mutate.sh` verdict `FIRED (control EQUIVALENT)`, not `INERT`/`NOT-APPLIED`. | MUST | `mutate.sh` output and exit code |
| AC-25 | Existing suites stay green: `go test ./...`, in particular `pkg/db`, `pkg/oauth/...`, `pkg/proxy`, `pkg/tokens` and `main_test.go`. | MUST | test runner exit 0 |

### Concurrency and replay

| # | Given / When / Then | Tag | Observed via |
|---|---|---|---|
| AC-26 | Two refresh requests with the same `RT0` race in parallel. TODAY both can pass the `Revoked` check before either revokes (F9), giving two live token families. Recorded verdict: **both may return 200**. | PRE (not fixed by this diff). The diff must not add a window, for example by moving the revoke later than the store. | parallel goroutines with a barrier; count live rows |
| AC-27 | Sequential replay of the revoked `RT0` after `RT1` was issued => 401 (AC-13). TODAY it does NOT revoke `RT1` (no reuse detection; OAuth 2.1 rotation guidance says the AS should revoke the active token on replay). Recorded verdict: **`RT1` stays live**. | PRE gap | row state after the replay |
| AC-28 | Client retry after a lost response: the client sends `RT0` again after the server already rotated it => 401 `invalid_grant`, so the client must re-auth. This is the intended cost of strict rotation (there is no grace window). | MUST, as a stated consequence. Before the fix the retry SUCCEEDED, because RT0 was never revoked. | sequential call |

### Parallel paths and scope

| # | Given / When / Then | Tag | Observed via |
|---|---|---|---|
| AC-29 | The cookie refresh path (`validate.refreshAccessToken`) still behaves as before: it mints a new row and does not revoke the old one. | PRE; out of this diff's scope, listed so nobody assumes the fix covers it (G-5) | read and test that file |
| AC-30 | A request `scope` broader than granted (`scope=admin`) => **200** with the ORIGINAL scope. No escalation, and no `invalid_scope` either (RFC 6749 §6). | PRE | response `scope` |
| AC-31 | RFC 8707 `resource=` in the refresh request is ignored. There is no resource column to carry (F8). | PRE / not applicable | response 200, row fields |

### Performance

No latency bound was stated. Proposed default for the owner to confirm: one refresh does 1 SELECT
(token) + 1 SELECT (client) + 1 SELECT (grant) + 1 INSERT + at most 2 UPDATEs, so it is
O(1) queries. The diff adds no query. AC-32: the handler issues no more DB calls than on `origin/main`
(fake-store call count equal before and after). Tag: MUST, cheap.


## 2. Spelling table (refresh-token request inputs)

**Citation caveat, stated first:** this session's network proxy refused `www.rfc-editor.org` and
`www.ietf.org` (HTTP 403 CONNECT, 2026-12-14), so I could NOT open RFC 6749, RFC 3986, RFC 9700 or the
OAuth 2.1 draft. The section numbers below are cited from memory and must be checked by someone who can
open them (G-1). The **Expected verdict column is NOT from memory**: it is what THIS code returns,
derived by reading `token.go`/`db.go` (facts F1-F9), and every row is mechanically testable. Where the
code's verdict departs from what the spec asks, the "Spec says" column records the departure.

Defaults for each row: `POST <prefix>/token`, `Content-Type: application/x-www-form-urlencoded`,
`grant_type=refresh_token`, `client_id=C1` (public), and `refresh_token=` the value shown. `RT0` is a
live token of `U1:G1:<secret>` owned by `C1`. "No side effect" means no row created and none revoked.

| # | Input spelling | Documented by | Expected verdict (this code) | Spec says | Wrong answer would be |
|---|---|---|---|---|---|
| S-1 | `RT0` exactly | RFC 6749 §6 | 200, rotation as in AC-1..AC-4 | 200 | FALSE REFUSAL |
| S-2 | `RT0` with `:` percent-encoded as `%3A` | RFC 6749 App. B (form encoding) | 200 (decodes to RT0) | 200 | FALSE REFUSAL |
| S-3 | `RT0` with `%3a` (lowercase hex) | RFC 3986 §2.1 (hex digits case-insensitive) | 200 | 200 | FALSE REFUSAL |
| S-4 | `RT0` with raw, unencoded `:` | Go `url.ParseQuery` tolerance; RFC 6749 App. B | 200 | 200 (lenient) | FALSE REFUSAL |
| S-5 | `RT0` + trailing space (`%20`) | over-match negative (whitespace axis) | 401 `invalid_grant`, no side effect | 400 `invalid_grant` | FALSE PASS |
| S-6 | `RT0` + trailing `%0A` (newline) | over-match negative | 401 `invalid_grant`, no side effect | 400 `invalid_grant` | FALSE PASS |
| S-7 | leading space + `RT0` | over-match negative | 401 `invalid_grant` | 400 `invalid_grant` | FALSE PASS |
| S-8 | `RT0 + ":extra"` (4 segments) | over-match negative (colon axis) | 401 `invalid_grant` (F1: full-string hash) | 400 `invalid_grant` | FALSE PASS |
| S-9 | `U1::<secret>` (empty grant segment) | over-match negative (empty-segment axis) | 401 `invalid_grant` | 400 `invalid_grant` | FALSE PASS |
| S-10 | `:` / `::` / `` (empty string) | over-match negative; RFC 6749 §6 (`refresh_token` REQUIRED) | 401 `invalid_grant` | empty => 400 `invalid_request` (§5.2) | FALSE PASS |
| S-11 | `<secret of RT0>` alone, no `U1:G1:` prefix | over-match negative | 401 `invalid_grant` | 400 `invalid_grant` | FALSE PASS |
| S-12 | `U2:G2:<secret of RT0>` (another user's ids, real secret) | over-match negative (identity-swap axis) | 401 `invalid_grant`. The new token's ids must never come from the presented string (F1) | 400 `invalid_grant` | FALSE PASS (would mint U2 tokens) |
| S-13 | `U1:G1:<secret of a U2 token>` | over-match negative | 401 `invalid_grant` | 400 `invalid_grant` | FALSE PASS |
| S-14 | `RT0` with one secret char's case flipped | base64url is case-sensitive (RFC 4648 §5) | 401 `invalid_grant` | 400 `invalid_grant` | FALSE PASS |
| S-15 | `u1:G1:<secret>` (user segment case-flipped) | over-match negative | 401 `invalid_grant` | 400 `invalid_grant` | FALSE PASS |
| S-16 | `AT0` (the ACCESS token) sent as `refresh_token` | over-match negative (token-type confusion) | 401 `invalid_grant`: lookup is on the `refresh_token` column only | 400 `invalid_grant` | FALSE PASS |
| S-17 | the stored hash `base64(sha256(RT0))` sent as `refresh_token` | over-match negative (DB-leak axis) | 401 `invalid_grant` | 400 `invalid_grant` | FALSE PASS |
| S-18 | `RT0` after it was rotated (replay) | OAuth 2.1 draft §4.3.1 rotation; RFC 9700 §4.14.2 | 401 `invalid_grant` "Token has been revoked". The active `RT1` is NOT revoked (AC-27) | 400 `invalid_grant` AND revoke the active token | FALSE PASS (before the fix: 200) |
| S-19 | `RT0` past `RefreshTokenExpiresAt` | RFC 6749 §5.2 | 401 `invalid_grant` "Invalid refresh token" | 400 `invalid_grant` | FALSE PASS |
| S-20 | `RT0` with `client_id=C2` (registered other client) | RFC 6749 §6 (token bound to client) | 400 `invalid_grant`, no side effect, RT0 still usable by C1 | 400 `invalid_grant` | FALSE PASS |
| S-21 | a `C2`-owned refresh token with `client_id=C1` | RFC 6749 §6 | 400 `invalid_grant`, no side effect | 400 `invalid_grant` | FALSE PASS |
| S-22 | `RT0` with `client_id=unknown` | RFC 6749 §5.2 `invalid_client` | 401 `invalid_client` | 401 `invalid_client` | FALSE PASS |
| S-23 | `RT0`, no `client_id` in the form, client sent only via HTTP Basic | RFC 6749 §2.3.1 (AS MUST support Basic for password clients) | 401 `invalid_client` "Client ID is required" | 200 for a Basic-authenticated client | FALSE REFUSAL (pre-existing) |
| S-24 | `refresh_token=RT0` in the URL QUERY, `grant_type` and `client_id` in the body | RFC 6749 §3.2, §6 (form body, POST) | 200: `r.FormValue` merges the query (F7) | parameters belong in the body | FALSE PASS (lenient; token lands in access logs) |
| S-25 | `refresh_token=BOGUS&refresh_token=RT0` (duplicate, bogus first) | RFC 6749 §3.2 (params MUST NOT repeat) | 401 `invalid_grant` (first value wins) | 400 `invalid_request` | FALSE PASS if 200 |
| S-26 | `refresh_token=RT0&refresh_token=BOGUS` (duplicate, real first) | RFC 6749 §3.2 | 200 (first value wins) | 400 `invalid_request` | FALSE PASS (pre-existing) |
| S-27 | `grant_type=Refresh_Token` (case variant) + `RT0` | RFC 6749 §6 (value is exactly `refresh_token`) | 400 `unsupported_grant_type`, no side effect | 400 `unsupported_grant_type` | FALSE PASS |
| S-28 | `grant_type` absent + `RT0` | RFC 6749 §5.2 | 400 `unsupported_grant_type` | 400 `invalid_request` | FALSE PASS if 200 |
| S-29 | JSON body `{"grant_type":"refresh_token",...}` | RFC 6749 §6 (form-encoded) | 401 `invalid_client` (form not parsed, so `client_id` is empty) | 400 | FALSE PASS if 200 |
| S-30 | `GET /token?grant_type=refresh_token&...` | RFC 6749 §3.2 (POST required) | 405 from the mux pattern `POST <prefix>/token` | not served | FALSE PASS |
| S-31 | `RT0` + `scope=admin` (broader than granted) | RFC 6749 §6 (scope MUST NOT exceed the original) | 200 with the ORIGINAL scope (param ignored, F8) | 400 `invalid_scope` OR the original scope | FALSE PASS if scope widens |
| S-32 | `RT0` + `scope=` (empty) | RFC 6749 §3.2 (empty = omitted) | 200 with the original scope | 200, original scope | FALSE REFUSAL |
| S-33 | `RT0` + `resource=https://other.example/mcp` | RFC 8707 §2 | 200; ignored (no resource column) | `invalid_target` if not allowed | FALSE PASS (pre-existing, no audience binding) |
| S-34 | 64 KiB random string | over-match negative (size axis) | 401 `invalid_grant`, no panic, no side effect | 400 | crash / 500 |

Axes covered: colon/segment count (S-8..S-11), identity swap (S-12, S-13), case (S-3, S-14, S-15,
S-27), whitespace (S-5..S-7), encoding (S-2..S-4), transport location (S-24, S-29, S-30), parameter
repetition (S-25, S-26), token-type confusion (S-16, S-17), client binding (S-20..S-23), lifecycle
(S-18, S-19), scope/resource (S-31..S-33), size (S-34).

**The rows the DIFF itself moves** are S-1 (the chain now holds past one step) and S-18 (the old
token now returns 401 instead of 200). Every other row should produce the same verdict on
`origin/main` and on the branch. A changed verdict on any other row is a regression.


## 3. Coverage map (written only after 1-2)
(pending)

## 4. Gaps
(pending)
