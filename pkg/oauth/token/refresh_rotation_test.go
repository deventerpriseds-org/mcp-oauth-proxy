// WHAT:       proves a refresh_token grant hands the client a USABLE token and retires the OLD one.
// WHY:        handleRefreshTokenGrant reassigned `refreshToken` to the NEW value before calling
//
//	RevokeToken(refreshToken), so every refresh revoked the token it had just issued.
//	Measured 2026-12-13 on the live obot_oauth_huddle_pg_mcp_write tokens table: 30 of 30
//	refreshed rows were revoked 0.0s after creation, while every pre-refresh row stayed live.
//	That is the "Claude connector keeps needing a refresh" symptom.
//
// SUPERSEDES: nothing.  SUPERSEDED-BY: nothing -- current.
// EVIDENCE:   nexus-hub db-query.yml run 49138725734 (token_data, revoked_at - created_at = 0.0s).
package token

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/obot-platform/mcp-oauth-proxy/pkg/db"
	"github.com/obot-platform/mcp-oauth-proxy/pkg/tokens"
	"github.com/obot-platform/mcp-oauth-proxy/pkg/types"
)

func TestRefreshGrantKeepsNewTokenAndRevokesOld(t *testing.T) {
	t.Chdir(t.TempDir()) // db.New("") writes ./data/oauth_proxy.db
	store, err := db.New("")
	if err != nil {
		t.Fatalf("db.New: %v", err)
	}
	defer func() { _ = store.Close() }()

	if err := store.StoreClient(&types.ClientInfo{ClientID: "c1", TokenEndpointAuthMethod: "none"}); err != nil {
		t.Fatalf("StoreClient: %v", err)
	}
	now := time.Now()
	if err := store.StoreGrant(&types.Grant{ID: "g1", ClientID: "c1", UserID: "u1", CreatedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix()}); err != nil {
		t.Fatalf("StoreGrant: %v", err)
	}
	oldAccess, oldRefresh := "u1:g1:oldaccess", "u1:g1:oldrefresh"
	if err := store.StoreToken(&types.TokenData{
		AccessToken: oldAccess, RefreshToken: oldRefresh, ClientID: "c1", UserID: "u1", GrantID: "g1",
		ExpiresAt: now.Add(time.Hour), RefreshTokenExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatalf("StoreToken: %v", err)
	}

	form := url.Values{"grant_type": {"refresh_token"}, "client_id": {"c1"}, "refresh_token": {oldRefresh}}
	req := httptest.NewRequest(http.MethodPost, "/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	NewHandler(store).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("refresh grant status %d: %s", rec.Code, rec.Body.String())
	}
	var resp types.TokenResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}

	// The token the client was just given must work.
	issued, err := store.GetToken(resp.AccessToken)
	if err != nil {
		t.Fatalf("new access token not found: %v", err)
	}
	if issued.Revoked {
		t.Fatalf("REFRESH-KILLS-NEW-TOKEN: the freshly issued token is revoked, so the client is logged out on its next call")
	}
	// The refresh token it was given must be usable for the NEXT refresh.
	next, err := store.GetTokenByRefreshToken(resp.RefreshToken)
	if err != nil || next.Revoked {
		t.Fatalf("REFRESH-KILLS-NEW-TOKEN: new refresh token unusable (err=%v)", err)
	}
	// And rotation must retire the old refresh token, so a leaked one cannot be replayed.
	old, err := store.GetTokenByRefreshToken(oldRefresh)
	if err != nil {
		t.Fatalf("old row lookup: %v", err)
	}
	if !old.Revoked {
		t.Fatalf("OLD-REFRESH-NOT-RETIRED: the old refresh token is still live after rotation")
	}
}

// ---- Coverage added 2026-12-14 for the independent AC pass (docs/qc-evidence/AC-refresh-rotation.md,
// branch claude_ac-refresh-rotation). These ACs had only been checked by deleted throwaway tests.

// recordingStore wraps the real store: it records RevokeToken arguments and can fail StoreToken.
type recordingStore struct {
	TokenStore
	revoked   []string
	failStore bool
}

func (s *recordingStore) StoreToken(t *types.TokenData) error {
	if s.failStore {
		return errStoreDown
	}
	return s.TokenStore.StoreToken(t)
}

func (s *recordingStore) RevokeToken(tok string) error {
	s.revoked = append(s.revoked, tok)
	return s.TokenStore.RevokeToken(tok)
}

type storeErr string

func (e storeErr) Error() string { return string(e) }

const errStoreDown = storeErr("store down")

// seed creates clients c1 and c2, grant g1 for c1/u1, and one live token row with scope "mcp".
func seed(t *testing.T) (*db.Store, string) {
	t.Helper()
	t.Chdir(t.TempDir())
	store, err := db.New("")
	if err != nil {
		t.Fatalf("db.New: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	for _, c := range []string{"c1", "c2"} {
		if err := store.StoreClient(&types.ClientInfo{ClientID: c, TokenEndpointAuthMethod: "none"}); err != nil {
			t.Fatalf("StoreClient: %v", err)
		}
	}
	now := time.Now()
	if err := store.StoreGrant(&types.Grant{ID: "g1", ClientID: "c1", UserID: "u1", CreatedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix()}); err != nil {
		t.Fatalf("StoreGrant: %v", err)
	}
	oldRefresh := "u1:g1:seedrefresh"
	if err := store.StoreToken(&types.TokenData{
		AccessToken: "u1:g1:seedaccess", RefreshToken: oldRefresh, ClientID: "c1", UserID: "u1", GrantID: "g1",
		Scope: "mcp", ExpiresAt: now.Add(time.Hour), RefreshTokenExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatalf("StoreToken: %v", err)
	}
	return store, oldRefresh
}

func refresh(t *testing.T, h http.Handler, clientID, rt string, extra url.Values) (int, types.TokenResponse, string) {
	t.Helper()
	form := url.Values{"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {rt}}
	for k, v := range extra {
		form[k] = v
	}
	req := httptest.NewRequest(http.MethodPost, "/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var resp types.TokenResponse
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
	}
	return rec.Code, resp, rec.Body.String()
}

// AC-6 chain, AC-13/AC-28 replay refused, AC-7 identity + format, AC-8 scope carried, AC-5/AC-11 the
// new access token is live and the previous one is revoked, AC-32 exactly one revoke of the OLD token.
func TestRefreshChainCarriesIdentityScopeAndRefusesReplay(t *testing.T) {
	store, rt := seed(t)
	rec := &recordingStore{TokenStore: store}
	h := NewHandler(rec)
	// AC-5/AC-11 through the REAL validator the MCP proxy uses, not only the store flag: catches a
	// refresh that returns a token born expired or otherwise rejected (verifier loop 3, mutation O2).
	tm, err := tokens.NewTokenManager(store)
	if err != nil {
		t.Fatalf("NewTokenManager: %v", err)
	}

	prevAccess := "u1:g1:seedaccess"
	for i := 1; i <= 3; i++ {
		rec.revoked = nil
		code, resp, body := refresh(t, h, "c1", rt, url.Values{"scope": {"admin"}})
		if code != http.StatusOK {
			t.Fatalf("REFRESH-CHAIN-BROKEN: refresh #%d status %d: %s", i, code, body)
		}
		if len(rec.revoked) != 1 || rec.revoked[0] != rt {
			t.Fatalf("REVOKE-WRONG-TOKEN: refresh #%d revoked %v, want exactly [%s]", i, rec.revoked, rt)
		}
		if resp.Scope != "mcp" {
			t.Fatalf("SCOPE-NOT-CARRIED: refresh #%d response scope %q, want original \"mcp\" (requested admin)", i, resp.Scope)
		}
		for name, tok := range map[string]string{"access": resp.AccessToken, "refresh": resp.RefreshToken} {
			if !strings.HasPrefix(tok, "u1:g1:") || len(strings.Split(tok, ":")) != 3 {
				t.Fatalf("TOKEN-FORMAT: refresh #%d %s token %q is not u1:g1:<secret>", i, name, tok)
			}
		}
		row, err := store.GetToken(resp.AccessToken)
		if err != nil || row.Revoked {
			t.Fatalf("REFRESH-KILLS-NEW-TOKEN: refresh #%d new access token unusable (err=%v)", i, err)
		}
		if row.UserID != "u1" || row.GrantID != "g1" || row.ClientID != "c1" || row.Scope != "mcp" {
			t.Fatalf("IDENTITY-NOT-CARRIED: refresh #%d row %+v", i, row)
		}
		if _, err := tm.GetTokenInfo(resp.AccessToken); err != nil {
			t.Fatalf("NEW-ACCESS-REJECTED: refresh #%d new access token fails validation: %v", i, err)
		}
		if _, err := tm.GetTokenInfo(prevAccess); err == nil {
			t.Fatalf("OLD-ACCESS-STILL-VALID: refresh #%d previous access token still validates", i)
		}
		if old, err := store.GetToken(prevAccess); err != nil || !old.Revoked {
			t.Fatalf("OLD-ACCESS-NOT-RETIRED: refresh #%d previous access token still live (err=%v)", i, err)
		}
		// Replaying the refresh token just used must be refused (RFC 6749 §6 rotation).
		if code, _, body := refresh(t, h, "c1", rt, nil); code != http.StatusUnauthorized {
			t.Fatalf("OLD-REFRESH-REPLAYABLE: refresh #%d replay status %d: %s", i, code, body)
		}
		rt, prevAccess = resp.RefreshToken, resp.AccessToken
	}
}

// AC-15: another client presenting c1's refresh token is refused and does NOT burn it for c1.
func TestRefreshWrongClientDoesNotBurnOwnersToken(t *testing.T) {
	store, rt := seed(t)
	h := NewHandler(store)
	if code, _, body := refresh(t, h, "c2", rt, nil); code != http.StatusBadRequest {
		t.Fatalf("WRONG-CLIENT-ACCEPTED: status %d: %s", code, body)
	}
	if code, _, body := refresh(t, h, "c1", rt, nil); code != http.StatusOK {
		t.Fatalf("WRONG-CLIENT-BURNED-OWNER: owner's refresh after the foreign attempt: %d %s", code, body)
	}
}

// AC-20: if the new token cannot be stored, the old one must NOT be revoked, or a DB hiccup logs the
// client out with nothing to replace its token.
func TestRefreshStoreFailureKeepsOldToken(t *testing.T) {
	store, rt := seed(t)
	rec := &recordingStore{TokenStore: store, failStore: true}
	code, _, body := refresh(t, NewHandler(rec), "c1", rt, nil)
	if code != http.StatusInternalServerError {
		t.Fatalf("store failure status %d: %s", code, body)
	}
	if len(rec.revoked) != 0 {
		t.Fatalf("REVOKE-BEFORE-STORE: old token revoked %v although the new one was never stored", rec.revoked)
	}
	if old, err := store.GetTokenByRefreshToken(rt); err != nil || old.Revoked {
		t.Fatalf("REVOKE-BEFORE-STORE: old refresh token no longer usable (err=%v)", err)
	}
}
