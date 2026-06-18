// Package auth implements the client side of the MCP OAuth 2.1 flow
// (discovery, dynamic client registration, PKCE, loopback callback, token
// storage and refresh). It works for any spec-compliant remote MCP server,
// including Cloudflare Access-protected Workers and MCP Server Portals.
package auth

import (
	"time"

	"golang.org/x/oauth2"
)

// Token is the persisted form of an OAuth token plus the binding context
// needed to refresh and audience-check it. TokenURL/ClientID/ClientSecret are
// stored so refresh is self-contained (no re-discovery required).
type Token struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	TokenType    string    `json:"token_type,omitempty"`
	Expiry       time.Time `json:"expiry,omitzero"`
	Scopes       []string  `json:"scopes,omitempty"`
	Issuer       string    `json:"issuer"`
	Resource     string    `json:"resource"`
	TokenURL     string    `json:"token_url,omitempty"`
	ClientID     string    `json:"client_id,omitempty"`
	ClientSecret string    `json:"client_secret,omitempty"`
}

// Valid reports whether the access token is present and not within the skew
// window of expiry.
func (t *Token) Valid() bool {
	if t == nil || t.AccessToken == "" {
		return false
	}
	if t.Expiry.IsZero() {
		return true // no expiry advertised
	}
	return time.Now().Before(t.Expiry.Add(-expirySkew))
}

const expirySkew = 60 * time.Second

func (t *Token) oauth2Token() *oauth2.Token {
	return &oauth2.Token{
		AccessToken:  t.AccessToken,
		RefreshToken: t.RefreshToken,
		TokenType:    t.TokenType,
		Expiry:       t.Expiry,
	}
}

func tokenFromOAuth2(o *oauth2.Token, issuer, resource string, scopes []string) *Token {
	return &Token{
		AccessToken:  o.AccessToken,
		RefreshToken: o.RefreshToken,
		TokenType:    o.TokenType,
		Expiry:       o.Expiry,
		Scopes:       scopes,
		Issuer:       issuer,
		Resource:     resource,
	}
}

// TokenStore persists OAuth tokens. The default implementation is FileStore;
// keychain is an opt-in build-tagged backend. Dynamic client registrations are
// intentionally not persisted (servers evict them, so they are re-registered
// per login); the issued client_id lives in the Token for refresh.
type TokenStore interface {
	// LoadToken returns the token for a resource, or (nil,nil) if absent.
	LoadToken(resource string) (*Token, error)
	SaveToken(t *Token) error
	DeleteToken(resource string) error
}
