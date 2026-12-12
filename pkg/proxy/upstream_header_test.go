package proxy

// WHAT:  tests for the EnterpriseDS fork's optional static upstream header (UPSTREAM_HEADER_NAME/VALUE).
// WHY:   the EDS MCP hub's upstream (a Huddle route on the public internet) must be able to tell the
//        proxy's calls from anyone else's; the proxy adds the shared secret. Unset must be a no-op so
//        the three live Postgres connectors built from this image are unchanged.

import (
	"net/http"
	"testing"

	"github.com/obot-platform/mcp-oauth-proxy/pkg/types"
	"github.com/stretchr/testify/assert"
)

func TestValidateUpstreamHeader(t *testing.T) {
	ok := []struct{ name, value string }{
		{"", ""},
		{"x-webhook-secret", "s3cret"},
		{"X-Webhook-Secret", "s3cret"},
	}
	for _, c := range ok {
		assert.NoError(t, validateUpstreamHeader(c.name, c.value), "%q", c.name)
	}
	bad := []struct{ name, value string }{
		{"x-webhook-secret", ""},    // name without value
		{"x-webhook-secret", "   "}, // blank value
		{"", "s3cret"},              // value without name
		{"x webhook", "v"},          // not a token
		{"x-webhook-secret:", "v"},  // not a token
		{"Authorization", "v"},      // reserved
		{"authorization", "v"},      // reserved, any case
		{"x-forwarded-email", "v"},  // identity header is the proxy's own
		{"X-FORWARDED-USER", "v"},
		{"Host", "v"},
		{"x-webhook-secret", "a\r\nX-Evil: 1"}, // header injection
	}
	for _, c := range bad {
		assert.Error(t, validateUpstreamHeader(c.name, c.value), "%q=%q should be refused", c.name, c.value)
	}
}

func TestSetUpstreamHeader(t *testing.T) {
	t.Run("unset is a no-op", func(t *testing.T) {
		h := http.Header{}
		h.Set("X-Webhook-Secret", "from-client")
		setUpstreamHeader(h, "", "")
		assert.Equal(t, "from-client", h.Get("X-Webhook-Secret"))
		assert.Len(t, h, 1)
	})
	t.Run("overwrites a client-sent value of the same name", func(t *testing.T) {
		h := http.Header{}
		h.Add("x-webhook-secret", "guess-1")
		h.Add("X-Webhook-Secret", "guess-2")
		setUpstreamHeader(h, "x-webhook-secret", "real")
		assert.Equal(t, []string{"real"}, h.Values("X-Webhook-Secret"))
	})
}

func TestNewOAuthProxyRefusesBadUpstreamHeader(t *testing.T) {
	_, err := NewOAuthProxy(&types.Config{
		Mode:                ModeProxy,
		MCPServerURL:        "http://localhost:8081",
		OAuthClientID:       "id",
		OAuthClientSecret:   "secret",
		OAuthAuthorizeURL:   "https://accounts.google.com",
		ScopesSupported:     "openid",
		UpstreamHeaderName:  "Authorization",
		UpstreamHeaderValue: "x",
	})
	assert.ErrorContains(t, err, "reserved")
}

func TestPrepareUpstreamRequest(t *testing.T) {
	props := map[string]any{"email": "owner@example.com", "user_id": "u1"}

	t.Run("adds the configured header and the verified identity, drops the bearer", func(t *testing.T) {
		p := &OAuthProxy{config: &types.Config{UpstreamHeaderName: "x-webhook-secret", UpstreamHeaderValue: "real"}}
		req, _ := http.NewRequest("POST", "https://proxy.example/api/public/mcp", nil)
		req.Header.Set("Authorization", "Bearer client-token")
		req.Header.Set("X-Webhook-Secret", "client-guess")
		req.Header.Set("X-Forwarded-Email", "spoofed@example.com")
		p.prepareUpstreamRequest(req, "https://upstream.example/api/public/mcp", props)
		assert.Equal(t, "real", req.Header.Get("X-Webhook-Secret"))
		assert.Equal(t, "owner@example.com", req.Header.Get("X-Forwarded-Email"))
		assert.Empty(t, req.Header.Get("Authorization"))
		assert.Equal(t, "upstream.example", req.URL.Host)
		assert.Equal(t, "/api/public/mcp", req.URL.Path)
	})

	t.Run("unset leaves no upstream header (existing deployments unchanged)", func(t *testing.T) {
		p := &OAuthProxy{config: &types.Config{}}
		req, _ := http.NewRequest("POST", "https://proxy.example/sse", nil)
		p.prepareUpstreamRequest(req, "http://localhost:8000/sse", props)
		assert.Empty(t, req.Header.Get("X-Webhook-Secret"))
		assert.Equal(t, "localhost:8000", req.URL.Host)
	})
}
