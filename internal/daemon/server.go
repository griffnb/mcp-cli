package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"sync"
	"time"

	"github.com/griffnb/mcp-cli/internal/backend"
	"github.com/griffnb/mcp-cli/internal/config"
	"github.com/griffnb/mcp-cli/internal/proto"
)

// Server is the unified daemon: it owns one in-process Pool and serves RPC
// requests over a Unix socket, shutting down after an idle period.
type Server struct {
	pool     *backend.Pool
	idle     time.Duration
	ln       net.Listener
	mu       sync.Mutex
	lastSeen time.Time
	done     chan struct{}
}

// Serve binds the socket and serves until idle-timeout or shutdown. It is the
// entry point for the hidden `daemon run` command. The daemon is always
// non-interactive (it cannot open a browser); interactive login happens in the
// foreground via `mcp-cli login`, writing tokens the daemon then reads.
func Serve(idle time.Duration, maxRetries int, retryDelayMS int64) error {
	if _, err := ensureRuntimeDir(); err != nil {
		return err
	}
	return serveOn(SocketPath(), idle, maxRetries, retryDelayMS)
}

// serveOn binds the given socket and serves until idle-timeout or shutdown.
func serveOn(sock string, idle time.Duration, maxRetries int, retryDelayMS int64) error {
	// Remove a stale socket from a crashed daemon.
	_ = os.Remove(sock)

	ln, err := net.Listen("unix", sock)
	if err != nil {
		return err
	}

	s := &Server{
		pool:     backend.NewPool(false, true, maxRetries, retryDelayMS, func(string, ...any) {}),
		idle:     idle,
		ln:       ln,
		lastSeen: time.Now(),
		done:     make(chan struct{}),
	}
	defer s.pool.Close()
	defer os.Remove(sock)

	go s.idleWatch()

	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-s.done:
				return nil // intentional shutdown
			default:
				if errors.Is(err, net.ErrClosed) {
					return nil
				}
				continue
			}
		}
		go s.handleConn(conn)
	}
}

// idleWatch shuts the daemon down once no request has arrived for s.idle.
func (s *Server) idleWatch() {
	ticker := time.NewTicker(s.idle / 2)
	defer ticker.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-ticker.C:
			s.mu.Lock()
			idleFor := time.Since(s.lastSeen)
			s.mu.Unlock()
			if idleFor >= s.idle {
				s.shutdown()
				return
			}
		}
	}
}

func (s *Server) shutdown() {
	select {
	case <-s.done:
	default:
		close(s.done)
		s.ln.Close()
	}
}

func (s *Server) touch() {
	s.mu.Lock()
	s.lastSeen = time.Now()
	s.mu.Unlock()
}

func (s *Server) handleConn(conn net.Conn) {
	defer conn.Close()
	dec := json.NewDecoder(conn)
	enc := json.NewEncoder(conn)
	for {
		var req proto.Request
		if err := dec.Decode(&req); err != nil {
			return // client closed
		}
		s.touch()
		resp := s.dispatch(&req)
		if err := enc.Encode(resp); err != nil {
			return
		}
		if req.Method == proto.MethodShutdown {
			s.shutdown()
			return
		}
	}
}

func (s *Server) dispatch(req *proto.Request) *proto.Response {
	ctx := context.Background()
	switch req.Method {
	case proto.MethodPing, proto.MethodShutdown:
		return &proto.Response{}

	case proto.MethodListTools:
		srv, err := decodeServer(req.Server)
		if err != nil {
			return errResp(err)
		}
		tools, err := s.pool.ListTools(ctx, srv)
		if err != nil {
			return errResp(err)
		}
		return &proto.Response{Tools: tools}

	case proto.MethodInstructions:
		srv, err := decodeServer(req.Server)
		if err != nil {
			return errResp(err)
		}
		instr, err := s.pool.Instructions(ctx, srv)
		if err != nil {
			return errResp(err)
		}
		return &proto.Response{Instructions: instr}

	case proto.MethodCallTool:
		srv, err := decodeServer(req.Server)
		if err != nil {
			return errResp(err)
		}
		res, err := s.pool.CallTool(ctx, srv, req.Tool, req.Args)
		if err != nil {
			return errResp(err)
		}
		return &proto.Response{Call: &res}

	default:
		return &proto.Response{Error: "unknown method: " + req.Method, Code: 1}
	}
}

func decodeServer(raw json.RawMessage) (*config.Server, error) {
	var s config.Server
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func errResp(err error) *proto.Response {
	return &proto.Response{Error: err.Error(), Code: 3}
}
