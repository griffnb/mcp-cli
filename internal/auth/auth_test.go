package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fakeAS is an httptest server simulating a Cloudflare-style remote MCP server
// plus its authorization server: 401 challenge, RFC 9728 PRM, RFC 8414 AS
// metadata, RFC 7591 DCR, and an OAuth token endpoint.
type fakeAS struct {
	srv          *httptest.Server
	issuedAccess int64 // counter so each token is distinct
	lastResource string
	lastCodeVer  bool // saw code_verifier on token exchange
	requireAuth  atomic.Bool
}

func newFakeAS() *fakeAS {
	f := &fakeAS{}
	f.requireAuth.Store(true)
	mux := http.NewServeMux()

	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		if f.requireAuth.Load() && r.Header.Get("Authorization") == "" {
			w.Header().Set("WWW-Authenticate",
				fmt.Sprintf(`Bearer resource_metadata="%s/.well-known/oauth-protected-resource", scope="mcp:read"`, f.srv.URL))
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{}}`))
	})

	mux.HandleFunc("/.well-known/oauth-protected-resource", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"resource":              f.srv.URL + "/mcp",
			"authorization_servers": []string{f.srv.URL},
			"scopes_supported":      []string{"mcp:read", "mcp:write"},
		})
	})

	mux.HandleFunc("/.well-known/oauth-authorization-server", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"issuer":                                f.srv.URL,
			"authorization_endpoint":                f.srv.URL + "/authorize",
			"token_endpoint":                        f.srv.URL + "/token",
			"registration_endpoint":                 f.srv.URL + "/register",
			"response_types_supported":              []string{"code"},
			"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
			"code_challenge_methods_supported":      []string{"S256"},
			"token_endpoint_auth_methods_supported": []string{"none"},
		})
	})

	mux.HandleFunc("/register", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]any{"client_id": "dcr-client-123"})
	})

	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		r.ParseForm()
		f.lastResource = r.Form.Get("resource")
		if r.Form.Get("code_verifier") != "" {
			f.lastCodeVer = true
		}
		n := atomic.AddInt64(&f.issuedAccess, 1)
		json.NewEncoder(w).Encode(map[string]any{
			"access_token":  fmt.Sprintf("access-%d", n),
			"token_type":    "Bearer",
			"expires_in":    3600,
			"refresh_token": "refresh-token-xyz",
		})
	})

	f.srv = httptest.NewServer(mux)
	return f
}

func (f *fakeAS) close() { f.srv.Close() }

// memStore is an in-memory TokenStore for tests.
type memStore struct {
	tokens map[string]*Token
}

func newMemStore() *memStore {
	return &memStore{tokens: map[string]*Token{}}
}
func (m *memStore) LoadToken(resource string) (*Token, error) { return m.tokens[resource], nil }
func (m *memStore) SaveToken(t *Token) error                  { m.tokens[t.Resource] = t; return nil }
func (m *memStore) DeleteToken(resource string) error         { delete(m.tokens, resource); return nil }

// browserDriver returns an Open func that drives the loopback callback as a
// browser would, extracting redirect_uri/state from the auth URL.
func browserDriver(issuer string) func(string) error {
	return func(authURL string) error {
		u, err := url.Parse(authURL)
		if err != nil {
			return err
		}
		q := u.Query()
		redirect := q.Get("redirect_uri")
		state := q.Get("state")
		cb, err := url.Parse(redirect)
		if err != nil {
			return err
		}
		cbq := cb.Query()
		cbq.Set("code", "auth-code-abc")
		cbq.Set("state", state)
		cbq.Set("iss", issuer)
		cb.RawQuery = cbq.Encode()
		go func() {
			resp, err := http.Get(cb.String())
			if err == nil {
				resp.Body.Close()
			}
		}()
		return nil
	}
}

func TestFlowLoginHappyPath(t *testing.T) {
	fas := newFakeAS()
	defer fas.close()
	resource := fas.srv.URL + "/mcp"
	store := newMemStore()

	flow := &Flow{
		Resource:   resource,
		Store:      store,
		HTTPClient: fas.srv.Client(),
		Open:       browserDriver(fas.srv.URL),
		Logf:       func(string, ...any) {},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tok, err := flow.Login(ctx)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if tok.AccessToken != "access-1" {
		t.Errorf("access token = %q, want access-1", tok.AccessToken)
	}
	if tok.RefreshToken == "" {
		t.Error("expected refresh token to be stored")
	}
	if !fas.lastCodeVer {
		t.Error("token exchange did not include PKCE code_verifier")
	}
	if fas.lastResource != resource {
		t.Errorf("resource param = %q, want %q (RFC 8707)", fas.lastResource, resource)
	}
	if tok.ClientID != "dcr-client-123" {
		t.Errorf("token client_id = %q, want the dynamically-registered dcr-client-123", tok.ClientID)
	}
}

func TestTransportInjectsAndReauths(t *testing.T) {
	fas := newFakeAS()
	defer fas.close()
	resource := fas.srv.URL + "/mcp"
	store := newMemStore()

	tr := &Transport{
		Base:     fas.srv.Client().Transport,
		Resource: resource,
		Store:    store,
		Flow: &Flow{
			Resource:   resource,
			Store:      store,
			HTTPClient: fas.srv.Client(),
			Open:       browserDriver(fas.srv.URL),
			Logf:       func(string, ...any) {},
		},
	}
	client := &http.Client{Transport: tr}

	// First request: no token -> interactive login -> retried with bearer -> 200.
	resp, err := client.Get(resource)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if store.tokens[resource] == nil {
		t.Error("expected token to be stored after login")
	}
}

func TestTransportRefreshesExpiredToken(t *testing.T) {
	fas := newFakeAS()
	defer fas.close()
	resource := fas.srv.URL + "/mcp"
	store := newMemStore()
	// Seed an expired token that carries a refresh token + endpoint.
	store.tokens[resource] = &Token{
		AccessToken:  "stale",
		RefreshToken: "refresh-token-xyz",
		Expiry:       time.Now().Add(-time.Hour),
		Issuer:       fas.srv.URL,
		Resource:     resource,
		TokenURL:     fas.srv.URL + "/token",
		ClientID:     "dcr-client-123",
	}

	tr := &Transport{
		Base:     fas.srv.Client().Transport,
		Resource: resource,
		Store:    store,
		Flow:     nil, // refresh should succeed without interactive login
	}
	resp, err := (&http.Client{Transport: tr}).Get(resource)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 after refresh", resp.StatusCode)
	}
	if got := store.tokens[resource].AccessToken; got == "stale" {
		t.Error("expected access token to be refreshed, still stale")
	}
}

func TestTransportStepUpScopes(t *testing.T) {
	fas := newFakeAS()
	defer fas.close()
	resource := fas.srv.URL + "/mcp"
	store := newMemStore()

	// /mcp: 401 when unauthenticated; 403 insufficient_scope while the bearer is
	// the first-issued token; 200 once a later token is presented.
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		switch {
		case auth == "":
			w.Header().Set("WWW-Authenticate",
				fmt.Sprintf(`Bearer resource_metadata="%s/.well-known/oauth-protected-resource"`, fas.srv.URL))
			w.WriteHeader(http.StatusUnauthorized)
		case auth == "Bearer access-1":
			w.Header().Set("WWW-Authenticate",
				`Bearer error="insufficient_scope", scope="mcp:write"`)
			w.WriteHeader(http.StatusForbidden)
		default:
			w.WriteHeader(http.StatusOK)
		}
	})
	// Reuse the fakeAS metadata/token/register endpoints for everything else.
	orig := fas.srv.Config.Handler
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		orig.ServeHTTP(w, r)
	})
	fas.srv.Config.Handler = mux

	var seenScopes []string
	open := func(authURL string) error {
		u, _ := url.Parse(authURL)
		seenScopes = append(seenScopes, u.Query().Get("scope"))
		return browserDriver(fas.srv.URL)(authURL)
	}

	tr := &Transport{
		Base:     fas.srv.Client().Transport,
		Resource: resource,
		Store:    store,
		Flow: &Flow{
			Resource:   resource,
			Store:      store,
			HTTPClient: fas.srv.Client(),
			Scopes:     []string{"mcp:read"},
			Open:       open,
			Logf:       func(string, ...any) {},
		},
	}
	resp, err := (&http.Client{Transport: tr}).Get(resource)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 after step-up", resp.StatusCode)
	}
	if len(seenScopes) < 2 {
		t.Fatalf("expected at least two authorize calls (initial + step-up), got %d", len(seenScopes))
	}
	last := seenScopes[len(seenScopes)-1]
	if !strings.Contains(last, "mcp:read") || !strings.Contains(last, "mcp:write") {
		t.Errorf("step-up scope = %q, want union of mcp:read and mcp:write", last)
	}
}

func TestTransportNonInteractiveNoToken(t *testing.T) {
	fas := newFakeAS()
	defer fas.close()
	resource := fas.srv.URL + "/mcp"

	tr := &Transport{
		Base:     fas.srv.Client().Transport,
		Resource: resource,
		Store:    newMemStore(),
		Flow:     nil, // non-interactive
	}
	client := &http.Client{Transport: tr}
	resp, err := client.Get(resource)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (no token, non-interactive)", resp.StatusCode)
	}
}

func TestCanonicalResource(t *testing.T) {
	cases := map[string]string{
		"https://MCP.Example.com/mcp":      "https://mcp.example.com/mcp",
		"https://mcp.example.com/":         "https://mcp.example.com",
		"https://mcp.example.com/mcp#frag": "https://mcp.example.com/mcp",
	}
	for in, want := range cases {
		if got := canonicalResource(in); got != want {
			t.Errorf("canonicalResource(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWellKnown(t *testing.T) {
	cases := []struct{ base, suffix, want string }{
		{"https://as.example.com", "oauth-authorization-server", "https://as.example.com/.well-known/oauth-authorization-server"},
		{"https://as.example.com/tenant", "oauth-authorization-server", "https://as.example.com/.well-known/oauth-authorization-server/tenant"},
	}
	for _, c := range cases {
		if got := wellKnown(c.base, c.suffix); got != c.want {
			t.Errorf("wellKnown(%q,%q) = %q, want %q", c.base, c.suffix, got, c.want)
		}
	}
}
