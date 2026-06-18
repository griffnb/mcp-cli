package backend

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sync"
	"time"

	"github.com/griffnb/mcp-cli/internal/config"
	"github.com/griffnb/mcp-cli/internal/mcpclient"
	"github.com/griffnb/mcp-cli/internal/proto"
)

// Pool is an in-process cache of live MCP sessions, keyed by server-spec hash so
// a changed spec transparently yields a fresh session. It implements Backend and
// is also the daemon's internal engine.
type Pool struct {
	interactive bool
	noBrowser   bool
	maxRetries  int
	retryDelay  int64 // milliseconds
	logf        func(string, ...any)

	mu       sync.Mutex
	sessions map[string]*mcpclient.Session
}

// NewPool builds a Pool. logf receives auth/progress messages (stderr).
func NewPool(interactive, noBrowser bool, maxRetries int, retryDelayMS int64, logf func(string, ...any)) *Pool {
	return &Pool{
		interactive: interactive,
		noBrowser:   noBrowser,
		maxRetries:  maxRetries,
		retryDelay:  retryDelayMS,
		logf:        logf,
		sessions:    map[string]*mcpclient.Session{},
	}
}

func specHash(s *config.Server) string {
	b, _ := json.Marshal(s)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// session returns a cached session for s, connecting (with auth + retry) on miss.
func (p *Pool) session(ctx context.Context, s *config.Server) (*mcpclient.Session, error) {
	key := specHash(s)

	p.mu.Lock()
	if sess, ok := p.sessions[key]; ok {
		p.mu.Unlock()
		return sess, nil
	}
	p.mu.Unlock()

	httpClient, err := mcpclient.AuthClient(s, p.interactive, p.noBrowser, p.logf)
	if err != nil {
		return nil, err
	}
	rc := mcpclient.RetryConfig{MaxRetries: p.maxRetries, BaseDelay: time.Duration(p.retryDelay) * time.Millisecond}
	sess, err := mcpclient.Retry(ctx, rc, func(ctx context.Context) (*mcpclient.Session, error) {
		return mcpclient.Connect(ctx, s, httpClient)
	})
	if err != nil {
		return nil, err
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	// Another goroutine may have connected concurrently; keep the first.
	if existing, ok := p.sessions[key]; ok {
		sess.Close()
		return existing, nil
	}
	p.sessions[key] = sess
	return sess, nil
}

func (p *Pool) ListTools(ctx context.Context, s *config.Server) ([]proto.Tool, error) {
	sess, err := p.session(ctx, s)
	if err != nil {
		return nil, err
	}
	return sess.ListToolDTOs(ctx)
}

func (p *Pool) Instructions(ctx context.Context, s *config.Server) (string, error) {
	sess, err := p.session(ctx, s)
	if err != nil {
		return "", err
	}
	return sess.Instructions(), nil
}

func (p *Pool) CallTool(ctx context.Context, s *config.Server, tool, args string) (proto.CallResult, error) {
	sess, err := p.session(ctx, s)
	if err != nil {
		return proto.CallResult{}, err
	}
	return sess.CallToolDTO(ctx, tool, args)
}

// Close tears down all pooled sessions.
func (p *Pool) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for k, s := range p.sessions {
		s.Close()
		delete(p.sessions, k)
	}
	return nil
}
