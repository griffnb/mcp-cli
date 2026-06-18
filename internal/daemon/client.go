package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"time"

	"github.com/griffnb/mcp-cli/internal/config"
	"github.com/griffnb/mcp-cli/internal/proto"
)

// Client is a thin RPC client to the unified daemon, implementing
// backend.Backend. It is stateless: every call dials a fresh short-lived
// connection, so concurrent fan-out (list/grep) runs in parallel and the daemon
// serves each connection on its own goroutine.
type Client struct {
	socket string
}

// Connect verifies a daemon is reachable and returns a Client. It does not
// spawn one.
func Connect() (*Client, error) {
	c := &Client{socket: SocketPath()}
	if err := c.Ping(); err != nil {
		return nil, err
	}
	return c, nil
}

// Ensure returns a Client for a running daemon, spawning one if necessary.
// exePath is the mcp-cli binary to exec for the daemon process.
func Ensure(exePath string, idle time.Duration) (*Client, error) {
	if c, err := Connect(); err == nil {
		return c, nil
	}
	if err := spawn(exePath, idle); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if c, err := Connect(); err == nil {
			return c, nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil, fmt.Errorf("daemon did not become ready")
}

// dial opens a fresh connection to the daemon socket.
func (c *Client) dial() (net.Conn, error) {
	return net.DialTimeout("unix", c.socket, time.Second)
}

// spawn launches a detached daemon process.
func spawn(exePath string, idle time.Duration) error {
	cmd := exec.Command(exePath, "daemon", "run", "--idle", idle.String())
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.Env = os.Environ()
	// Detach into its own session so it outlives the spawning CLI.
	cmd.SysProcAttr = detachedSysProcAttr()
	return cmd.Start()
}

func (c *Client) roundtrip(req *proto.Request) (*proto.Response, error) {
	conn, err := c.dial()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return nil, err
	}
	var resp proto.Response
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// Ping checks liveness.
func (c *Client) Ping() error {
	_, err := c.roundtrip(&proto.Request{Method: proto.MethodPing})
	return err
}

// Shutdown asks the daemon to exit.
func (c *Client) Shutdown() error {
	_, err := c.roundtrip(&proto.Request{Method: proto.MethodShutdown})
	return err
}

func (c *Client) ListTools(_ context.Context, s *config.Server) ([]proto.Tool, error) {
	resp, err := c.call(proto.MethodListTools, s, "", "")
	if err != nil {
		return nil, err
	}
	return resp.Tools, nil
}

func (c *Client) Instructions(_ context.Context, s *config.Server) (string, error) {
	resp, err := c.call(proto.MethodInstructions, s, "", "")
	if err != nil {
		return "", err
	}
	return resp.Instructions, nil
}

func (c *Client) CallTool(_ context.Context, s *config.Server, tool, args string) (proto.CallResult, error) {
	resp, err := c.call(proto.MethodCallTool, s, tool, args)
	if err != nil {
		return proto.CallResult{}, err
	}
	if resp.Call == nil {
		return proto.CallResult{}, fmt.Errorf("daemon returned no call result")
	}
	return *resp.Call, nil
}

// call marshals the server spec and performs one RPC, surfacing daemon-side
// errors as Go errors.
func (c *Client) call(method string, s *config.Server, tool, args string) (*proto.Response, error) {
	raw, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	resp, err := c.roundtrip(&proto.Request{
		Method: method,
		Server: raw,
		Tool:   tool,
		Args:   args,
	})
	if err != nil {
		return nil, err
	}
	if resp.Error != "" {
		return nil, fmt.Errorf("%s", resp.Error)
	}
	return resp, nil
}

// Close is a no-op: the stateless client holds no persistent connection. It
// exists to satisfy backend.Backend.
func (c *Client) Close() error { return nil }
