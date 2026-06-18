package daemon

import (
	"encoding/json"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/griffnb/mcp-cli/internal/proto"
)

// dialRPC sends one request to a socket and returns the response.
func dialRPC(t *testing.T, sock string, req *proto.Request) *proto.Response {
	t.Helper()
	conn, err := net.DialTimeout("unix", sock, time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		t.Fatalf("encode: %v", err)
	}
	var resp proto.Response
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return &resp
}

func waitForSocket(t *testing.T, sock string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if c, err := net.Dial("unix", sock); err == nil {
			c.Close()
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("socket never came up")
}

func TestDaemonRPCLifecycle(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "d.sock")
	go func() { _ = serveOn(sock, time.Minute, 1, 10) }()
	waitForSocket(t, sock)

	// ping
	if resp := dialRPC(t, sock, &proto.Request{Method: proto.MethodPing}); resp.Error != "" {
		t.Errorf("ping error: %s", resp.Error)
	}

	// unknown method
	if resp := dialRPC(t, sock, &proto.Request{Method: "bogus"}); resp.Error == "" {
		t.Error("expected error for unknown method")
	}

	// shutdown stops the daemon
	dialRPC(t, sock, &proto.Request{Method: proto.MethodShutdown})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := net.Dial("unix", sock); err != nil {
			return // socket gone => daemon stopped
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("daemon did not shut down after shutdown request")
}

func TestDaemonIdleTimeout(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "d.sock")
	go func() { _ = serveOn(sock, 200*time.Millisecond, 1, 10) }()
	waitForSocket(t, sock)

	// No requests; the daemon should exit on its own.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := net.Dial("unix", sock); err != nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Error("daemon did not idle-timeout")
}
