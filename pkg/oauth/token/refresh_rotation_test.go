// WHAT:       proves a refresh_token grant hands the client a USABLE token and retires the OLD one.
// WHY:        handleRefreshTokenGrant reassigned `refreshToken` to the NEW value before calling
//             RevokeToken(refreshToken), so every refresh revoked the token it had just issued.
//             Measured 2026-12-13 on the live obot_oauth_huddle_pg_mcp_write tokens table: 30 of 30
//             refreshed rows were revoked 0.0s after creation, while every pre-refresh row stayed live.
//             That is the "Claude connector keeps needing a refresh" symptom.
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
