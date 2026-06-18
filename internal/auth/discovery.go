package auth

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/oauthex"
)

// discovered holds the result of the MCP authorization-server discovery chain.
type discovered struct {
	prm *oauthex.ProtectedResourceMetadata
	as  *oauthex.AuthServerMeta
}

// Discover runs the MCP discovery chain for a resource (the canonical MCP URL):
// probe for a 401 WWW-Authenticate challenge, resolve Protected Resource
// Metadata (RFC 9728), then the Authorization Server metadata (RFC 8414/OIDC).
func Discover(ctx context.Context, resource string, hc *http.Client) (*discovered, error) {
	prmURL := probeResourceMetadataURL(ctx, resource, hc)
	if prmURL == "" {
		prmURL = wellKnown(resource, "oauth-protected-resource")
	}

	prm, err := oauthex.GetProtectedResourceMetadata(ctx, prmURL, resource, hc)
	if err != nil {
		return nil, fmt.Errorf("fetching protected resource metadata (%s): %w", prmURL, err)
	}
	if len(prm.AuthorizationServers) == 0 {
		return nil, fmt.Errorf("protected resource metadata for %s lists no authorization servers", resource)
	}

	issuer := prm.AuthorizationServers[0]
	as, err := fetchAuthServerMeta(ctx, issuer, hc)
	if err != nil {
		return nil, err
	}
	return &discovered{prm: prm, as: as}, nil
}

// probeResourceMetadataURL makes an unauthenticated request and extracts the
// resource_metadata parameter from a 401 Bearer challenge, if present.
func probeResourceMetadataURL(ctx context.Context, resource string, hc *http.Client) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, resource, nil)
	if err != nil {
		return ""
	}
	resp, err := hc.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		return ""
	}
	challenges, err := oauthex.ParseWWWAuthenticate(resp.Header.Values("WWW-Authenticate"))
	if err != nil {
		return ""
	}
	for _, c := range challenges {
		if c.Scheme == "bearer" {
			if v := c.Params["resource_metadata"]; v != "" {
				return v
			}
		}
	}
	return ""
}

// insufficientScope parses a 403 WWW-Authenticate challenge for an
// `error="insufficient_scope"` and returns the required scopes (RFC 6750 §3.1).
func insufficientScope(resp *http.Response) ([]string, bool) {
	challenges, err := oauthex.ParseWWWAuthenticate(resp.Header.Values("WWW-Authenticate"))
	if err != nil {
		return nil, false
	}
	for _, c := range challenges {
		if c.Scheme == "bearer" && c.Params["error"] == "insufficient_scope" {
			return strings.Fields(c.Params["scope"]), true
		}
	}
	return nil, false
}

// fetchAuthServerMeta tries RFC 8414 (oauth-authorization-server) then OIDC
// (openid-configuration) well-known locations for the issuer.
func fetchAuthServerMeta(ctx context.Context, issuer string, hc *http.Client) (*oauthex.AuthServerMeta, error) {
	var lastErr error
	for _, suffix := range []string{"oauth-authorization-server", "openid-configuration"} {
		metaURL := wellKnown(issuer, suffix)
		as, err := oauthex.GetAuthServerMeta(ctx, metaURL, issuer, hc)
		if err == nil {
			return as, nil
		}
		lastErr = err
	}
	return nil, fmt.Errorf("fetching authorization server metadata for %s: %w", issuer, lastErr)
}

// wellKnown builds an RFC 8414 well-known metadata URL, inserting the suffix
// between host and any path component of base.
func wellKnown(base, suffix string) string {
	u, err := url.Parse(base)
	if err != nil {
		return strings.TrimRight(base, "/") + "/.well-known/" + suffix
	}
	path := strings.Trim(u.Path, "/")
	if path == "" {
		u.Path = "/.well-known/" + suffix
	} else {
		u.Path = "/.well-known/" + suffix + "/" + path
	}
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}
