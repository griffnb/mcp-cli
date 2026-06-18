package mcpclient

import (
	"fmt"
	"net/http"

	"github.com/griffnb/mcp-cli/internal/auth"
	"github.com/griffnb/mcp-cli/internal/config"
)

// AuthClient builds an HTTP client with the OAuth Transport for a remote
// server, or returns nil when auth does not apply (stdio servers, or auth mode
// "none"/"header"). When interactive is true, a 401 (or absent token) triggers
// a browser login; otherwise only stored/refreshable tokens are used.
//
// logf receives human-facing progress (browser prompts, etc.) and should write
// to stderr so stdout stays clean for piping.
func AuthClient(s *config.Server, interactive, noBrowser bool, logf func(string, ...any)) (*http.Client, error) {
	if !s.IsRemote() {
		return nil, nil
	}
	switch s.AuthMode() {
	case config.AuthNone, config.AuthHeader:
		return nil, nil
	}

	store, err := auth.NewFileStore()
	if err != nil {
		return nil, fmt.Errorf("initializing token store: %w", err)
	}

	var flow *auth.Flow
	if interactive {
		flow = &auth.Flow{
			Resource:  s.URL,
			Store:     store,
			Scopes:    authScopes(s),
			ClientID:  authClientID(s),
			NoBrowser: noBrowser,
			Logf:      logf,
		}
	}

	tr := &auth.Transport{
		Base:     http.DefaultTransport,
		Resource: s.URL,
		Store:    store,
		Flow:     flow,
	}
	return &http.Client{Transport: tr}, nil
}

func authScopes(s *config.Server) []string {
	if s.Auth != nil {
		return s.Auth.Scopes
	}
	return nil
}

func authClientID(s *config.Server) string {
	if s.Auth != nil {
		return s.Auth.ClientID
	}
	return ""
}

// LoginStore returns a token store and a Flow for the explicit `login` command.
func LoginFlow(s *config.Server, noBrowser bool, logf func(string, ...any)) (*auth.Flow, error) {
	store, err := auth.NewFileStore()
	if err != nil {
		return nil, err
	}
	return &auth.Flow{
		Resource:  s.URL,
		Store:     store,
		Scopes:    authScopes(s),
		ClientID:  authClientID(s),
		NoBrowser: noBrowser,
		Logf:      logf,
	}, nil
}

// AuthStatus reports the stored-token state for a remote server.
func AuthStatus(s *config.Server) (status string, err error) {
	if !s.IsRemote() {
		return "n/a (stdio)", nil
	}
	store, err := auth.NewFileStore()
	if err != nil {
		return "", err
	}
	tok, err := store.LoadToken(s.URL)
	if err != nil {
		return "", err
	}
	switch {
	case tok == nil || tok.AccessToken == "":
		return "no token", nil
	case tok.Valid():
		return "valid", nil
	case tok.RefreshToken != "":
		return "expired (refreshable)", nil
	default:
		return "expired", nil
	}
}

// Logout deletes any stored token for a remote server.
func Logout(s *config.Server) error {
	if !s.IsRemote() {
		return nil
	}
	store, err := auth.NewFileStore()
	if err != nil {
		return err
	}
	return store.DeleteToken(s.URL)
}
