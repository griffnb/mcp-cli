package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"golang.org/x/oauth2"
)

// browserTimeout bounds how long Login waits for the user to complete the
// browser flow.
const browserTimeout = 3 * time.Minute

// Flow performs an interactive OAuth 2.1 login for a single MCP resource.
type Flow struct {
	Resource   string       // canonical MCP server URL (RFC 8707 resource)
	Store      TokenStore   // where tokens + client registrations are persisted
	HTTPClient *http.Client // unauthenticated client for discovery/registration/token
	Scopes     []string     // configured/pre-request scopes (may be empty)
	ClientID   string       // optional pre-registered client_id (skips DCR)
	NoBrowser  bool         // print the URL instead of opening a browser
	Logf       func(format string, a ...any)
	// Open opens the authorization URL; defaults to the system browser. Injected
	// in tests to drive the loopback callback without a real browser.
	Open func(url string) error
}

func (f *Flow) open(url string) error {
	if f.Open != nil {
		return f.Open(url)
	}
	return openBrowser(url)
}

func (f *Flow) logf(format string, a ...any) {
	if f.Logf != nil {
		f.Logf(format, a...)
	}
}

// Login runs discovery, client registration, PKCE, the browser handshake, and
// the token exchange, persisting and returning the resulting token.
func (f *Flow) Login(ctx context.Context) (*Token, error) {
	resource := canonicalResource(f.Resource)
	hc := f.HTTPClient
	if hc == nil {
		hc = http.DefaultClient
	}

	f.logf("Discovering authorization server for %s ...", resource)
	disc, err := Discover(ctx, resource, hc)
	if err != nil {
		return nil, err
	}

	// Start the loopback server first so the registered redirect_uri matches the
	// exact ephemeral-port URI used in the authorize request — Cloudflare's
	// OAuth provider requires an exact match.
	ls, err := newLoopbackServer()
	if err != nil {
		return nil, err
	}
	redirectURI := ls.redirectURI()

	clientID, clientSecret, err := f.clientCredentials(ctx, disc, hc, redirectURI)
	if err != nil {
		return nil, err
	}

	scopes := f.resolveScopes(disc)

	conf := &oauth2.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Endpoint: oauth2.Endpoint{
			AuthURL:  disc.as.AuthorizationEndpoint,
			TokenURL: disc.as.TokenEndpoint,
		},
		RedirectURL: redirectURI,
		Scopes:      scopes,
	}

	verifier := oauth2.GenerateVerifier()
	state, err := randomState()
	if err != nil {
		return nil, err
	}
	resourceParam := oauth2.SetAuthURLParam("resource", resource)
	authURL := conf.AuthCodeURL(state,
		oauth2.S256ChallengeOption(verifier),
		resourceParam,
	)

	if f.NoBrowser {
		f.logf("Open this URL to authorize:\n\n  %s\n", authURL)
	} else {
		f.logf("Opening browser to authorize ...")
		if err := f.open(authURL); err != nil {
			f.logf("Could not open a browser (%v). Open this URL manually:\n\n  %s\n", err, authURL)
		}
	}

	res, err := ls.wait(ctx, browserTimeout)
	if err != nil {
		return nil, err
	}
	if res.state != state {
		return nil, fmt.Errorf("authorization state mismatch (possible CSRF); aborting")
	}
	if err := validateIssuer(disc.as, res.iss); err != nil {
		return nil, err
	}

	oauthTok, err := conf.Exchange(ctx, res.code,
		oauth2.VerifierOption(verifier),
		resourceParam,
	)
	if err != nil {
		return nil, fmt.Errorf("token exchange failed: %w", err)
	}

	tok := tokenFromOAuth2(oauthTok, disc.as.Issuer, resource, scopes)
	tok.TokenURL = disc.as.TokenEndpoint
	tok.ClientID = clientID
	tok.ClientSecret = clientSecret
	if err := f.Store.SaveToken(tok); err != nil {
		return nil, fmt.Errorf("saving token: %w", err)
	}
	f.logf("Authenticated. Token stored for %s.", resource)
	return tok, nil
}

// clientCredentials resolves the client_id/secret: an explicit configured
// override, otherwise a fresh RFC 7591 dynamic registration scoped to the exact
// loopback redirect_uri.
//
// We deliberately do NOT reuse a previously persisted DCR client: authorization
// servers like Cloudflare's portal evict dynamic clients, so a stored client_id
// goes stale and the authorize endpoint returns invalid_client. Re-registering
// per interactive login is cheap and always valid; the issued client_id is
// stored in the token for subsequent refreshes.
func (f *Flow) clientCredentials(ctx context.Context, disc *discovered, hc *http.Client, redirectURI string) (string, string, error) {
	if f.ClientID != "" {
		return f.ClientID, "", nil
	}
	issuer := disc.as.Issuer
	if disc.as.RegistrationEndpoint == "" {
		return "", "", fmt.Errorf("authorization server %s does not support dynamic client registration and no clientId was configured", issuer)
	}

	f.logf("Registering OAuth client with %s ...", issuer)
	meta := &oauthex.ClientRegistrationMetadata{
		ClientName:              "mcp-cli",
		RedirectURIs:            []string{redirectURI},
		TokenEndpointAuthMethod: "none",
		GrantTypes:              []string{"authorization_code", "refresh_token"},
		ResponseTypes:           []string{"code"},
		Scope:                   strings.Join(f.resolveScopes(disc), " "),
	}
	resp, err := oauthex.RegisterClient(ctx, disc.as.RegistrationEndpoint, meta, hc)
	if err != nil {
		return "", "", fmt.Errorf("dynamic client registration failed: %w", err)
	}
	return resp.ClientID, resp.ClientSecret, nil
}

// resolveScopes picks request scopes: configured scopes first, else the
// resource's advertised scopes_supported.
func (f *Flow) resolveScopes(disc *discovered) []string {
	if len(f.Scopes) > 0 {
		return f.Scopes
	}
	if disc.prm != nil && len(disc.prm.ScopesSupported) > 0 {
		return disc.prm.ScopesSupported
	}
	return nil
}

// validateIssuer applies RFC 9207 issuer validation to the authorization
// response.
func validateIssuer(as *oauthex.AuthServerMeta, iss string) error {
	if iss == "" {
		// Absent iss is tolerated unless the AS advertised support; the SDK's
		// metadata does not expose that flag uniformly, so accept absence.
		return nil
	}
	if iss != as.Issuer {
		return fmt.Errorf("issuer mismatch in authorization response: got %q, expected %q", iss, as.Issuer)
	}
	return nil
}

func randomState() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// canonicalResource normalizes a resource URL per RFC 8707 guidance: lowercase
// scheme+host, drop fragment, and drop a bare trailing slash.
func canonicalResource(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.Fragment = ""
	if u.Path == "/" {
		u.Path = ""
	}
	return u.String()
}
