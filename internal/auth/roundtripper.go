package auth

import (
	"context"
	"fmt"
	"net/http"
	"sync"

	"golang.org/x/oauth2"
)

// Transport is an http.RoundTripper that injects a Bearer token for an MCP
// resource, refreshing proactively and (when Flow is set) running an
// interactive login on demand. It is the sole integration point between the
// auth subsystem and the go-sdk's HTTP transport.
type Transport struct {
	Base     http.RoundTripper
	Resource string
	Store    TokenStore
	// Flow, when non-nil, enables interactive (browser) login when no valid
	// token is available or the server rejects the current one. When nil, the
	// transport is non-interactive: it sends whatever token it has (if any).
	Flow *Flow

	mu sync.Mutex
}

func (t *Transport) base() http.RoundTripper {
	if t.Base != nil {
		return t.Base
	}
	return http.DefaultTransport
}

// RoundTrip injects the bearer token, refreshing or logging in as needed.
func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	tok, err := t.ensureToken(req.Context())
	if err != nil {
		return nil, err
	}

	resp, err := t.do(req, tok)
	if err != nil {
		return resp, err
	}

	if t.Flow == nil {
		return resp, nil
	}

	// Re-auth path: token rejected server-side. Retry once with a fresh login.
	if resp.StatusCode == http.StatusUnauthorized {
		resp.Body.Close()
		fresh, lerr := t.login(req.Context())
		if lerr != nil {
			return nil, lerr
		}
		return t.do(req, fresh)
	}

	// Step-up path: token valid but lacks scopes. Re-login with the union of
	// previously-granted and newly-required scopes, then retry once.
	if resp.StatusCode == http.StatusForbidden {
		if scopes, ok := insufficientScope(resp); ok {
			resp.Body.Close()
			fresh, lerr := t.loginWithScopes(req.Context(), scopes)
			if lerr != nil {
				return nil, lerr
			}
			return t.do(req, fresh)
		}
	}
	return resp, nil
}

// do sends a clone of req with the bearer token applied, replaying the body
// from GetBody when available (needed for POST retries).
func (t *Transport) do(req *http.Request, tok *Token) (*http.Response, error) {
	r := req.Clone(req.Context())
	if req.GetBody != nil {
		body, err := req.GetBody()
		if err != nil {
			return nil, err
		}
		r.Body = body
	}
	if tok != nil && tok.AccessToken != "" {
		r.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	}
	return t.base().RoundTrip(r)
}

// ensureToken loads the stored token, refreshing it if expired, or runs an
// interactive login when none is available and Flow is set.
func (t *Transport) ensureToken(ctx context.Context) (*Token, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	tok, _ := t.Store.LoadToken(t.Resource)
	if tok.Valid() {
		return tok, nil
	}
	if tok != nil && tok.RefreshToken != "" && tok.TokenURL != "" {
		if refreshed, err := t.refresh(ctx, tok); err == nil {
			return refreshed, nil
		}
		// fall through to interactive login on refresh failure
	}
	if t.Flow != nil {
		return t.loginLocked(ctx)
	}
	return tok, nil // may be nil/invalid; request proceeds unauthenticated
}

// refresh exchanges the refresh token for a new access token and persists any
// rotation back to the store.
func (t *Transport) refresh(ctx context.Context, tok *Token) (*Token, error) {
	conf := &oauth2.Config{
		ClientID:     tok.ClientID,
		ClientSecret: tok.ClientSecret,
		Endpoint:     oauth2.Endpoint{TokenURL: tok.TokenURL},
		Scopes:       tok.Scopes,
	}
	src := conf.TokenSource(ctx, tok.oauth2Token())
	newOauth, err := src.Token()
	if err != nil {
		return nil, fmt.Errorf("refreshing token: %w", err)
	}
	updated := *tok
	updated.AccessToken = newOauth.AccessToken
	updated.Expiry = newOauth.Expiry
	updated.TokenType = newOauth.TokenType
	if newOauth.RefreshToken != "" {
		updated.RefreshToken = newOauth.RefreshToken // persist rotation
	}
	if err := t.Store.SaveToken(&updated); err != nil {
		return nil, err
	}
	return &updated, nil
}

// login runs an interactive login under the lock.
func (t *Transport) login(ctx context.Context) (*Token, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.loginLocked(ctx)
}

func (t *Transport) loginLocked(ctx context.Context) (*Token, error) {
	if t.Flow == nil {
		return nil, fmt.Errorf("authentication required for %s but no interactive login is available (run `mcp-cli login`)", t.Resource)
	}
	return t.Flow.Login(ctx)
}

// loginWithScopes re-runs login with the union of the configured scopes, any
// previously-granted scopes, and the newly-challenged ones (step-up flow).
func (t *Transport) loginWithScopes(ctx context.Context, required []string) (*Token, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.Flow == nil {
		return nil, fmt.Errorf("server requires additional scopes %v for %s but no interactive login is available (run `mcp-cli login`)", required, t.Resource)
	}
	prior := t.Flow.Scopes
	if tok, _ := t.Store.LoadToken(t.Resource); tok != nil {
		prior = unionScopes(prior, tok.Scopes)
	}
	f := *t.Flow // shallow copy; preserves Open/Store/etc.
	f.Scopes = unionScopes(prior, required)
	return f.Login(ctx)
}

// unionScopes returns the de-duplicated union of two scope lists, preserving
// first-seen order.
func unionScopes(a, b []string) []string {
	seen := make(map[string]bool, len(a)+len(b))
	out := make([]string, 0, len(a)+len(b))
	for _, list := range [][]string{a, b} {
		for _, s := range list {
			if s != "" && !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	return out
}
