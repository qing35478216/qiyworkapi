package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/qing35478216/qiyworkapi/internal/auth"
	"github.com/qing35478216/qiyworkapi/internal/livecfg"
	"github.com/qing35478216/qiyworkapi/internal/upstream"
)

// TestWithAuthMultiKey 多站点密钥：任一命中即放行，并把站点标识写进 context；
// 主 api_key 仍然有效（标识 default），错 key/缺头一律 401。
func TestWithAuthMultiKey(t *testing.T) {
	h := NewHandler(Config{
		Pool:         testPoolWith(&auth.Auth{UID: "u1", AccessToken: "at", ExpiresAt: 9999999999}),
		Upstream:     upstream.New(),
		APIKey:       "sk-main",
		APIKeyValues: []string{"sk-main", "sk-a", "sk-b"},
		APIKeys: []livecfg.APIKey{
			{Key: "sk-main", Name: "default"},
			{Key: "sk-a", Name: "site-a"},
			{Key: "sk-b", Name: "site-b"},
		},
	})

	cases := []struct {
		name       string
		token      string
		wantTenant string
		wantCode   int
	}{
		{"站点 A", "sk-a", "site-a", http.StatusOK},
		{"站点 B", "sk-b", "site-b", http.StatusOK},
		{"主 key 兼容", "sk-main", "default", http.StatusOK},
		{"未登记的 key", "sk-x", "", http.StatusUnauthorized},
		{"缺 Authorization", "", "", http.StatusUnauthorized},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got string
			wrapped := h.withAuth(func(w http.ResponseWriter, r *http.Request) {
				got = TenantFromContext(r.Context())
				w.WriteHeader(http.StatusOK)
			})
			req := httptest.NewRequest("GET", "/v1/models", nil)
			if c.token != "" {
				req.Header.Set("Authorization", "Bearer "+c.token)
			}
			rec := httptest.NewRecorder()
			wrapped(rec, req)
			if rec.Code != c.wantCode {
				t.Fatalf("code = %d want %d", rec.Code, c.wantCode)
			}
			if got != c.wantTenant {
				t.Errorf("tenant = %q want %q", got, c.wantTenant)
			}
		})
	}
}

// TestWithAuthSingleKeyUnchanged 未配置多 key 时维持原语义（含「空 key 不鉴权」）。
func TestWithAuthSingleKeyUnchanged(t *testing.T) {
	h := NewHandler(Config{
		Pool:     testPoolWith(&auth.Auth{UID: "u1", AccessToken: "at", ExpiresAt: 9999999999}),
		Upstream: upstream.New(),
		APIKey:   "sk-main",
	})
	called := false
	wrapped := h.withAuth(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if got := TenantFromContext(r.Context()); got != "" {
			t.Errorf("single-key tenant should be empty, got %q", got)
		}
	})
	req := httptest.NewRequest("GET", "/v1/models", nil)
	req.Header.Set("Authorization", "Bearer sk-main")
	wrapped(httptest.NewRecorder(), req)
	if !called {
		t.Error("valid single key should pass")
	}

	// 空 key = 未启用鉴权。
	h2 := NewHandler(Config{
		Pool:     testPoolWith(&auth.Auth{UID: "u1", AccessToken: "at", ExpiresAt: 9999999999}),
		Upstream: upstream.New(),
	})
	called = false
	h2.withAuth(func(w http.ResponseWriter, r *http.Request) { called = true })(httptest.NewRecorder(), httptest.NewRequest("GET", "/v1/models", nil))
	if !called {
		t.Error("empty key must disable auth")
	}
}
