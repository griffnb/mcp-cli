// Package daemon implements the single multiplexing daemon: one background
// process holding all MCP sessions, reached over a Unix socket, with the CLI as
// a thin RPC client that falls back to a direct in-process connection.
package daemon

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
)

// maxSocketPath is a conservative cap below the OS sun_path limit (104 on
// macOS/BSD, 108 on Linux). Beyond it, bind() fails with EINVAL, so we fall
// back to a short hashed path under TempDir.
const maxSocketPath = 100

// runtimeDir returns a per-user directory for the socket, preferring
// XDG_RUNTIME_DIR and falling back to <tmp>/mcp-cli-<uid>.
func runtimeDir() string {
	if x := os.Getenv("XDG_RUNTIME_DIR"); x != "" {
		return filepath.Join(x, "mcp-cli")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("mcp-cli-%d", os.Getuid()))
}

// SocketPath returns the daemon's Unix socket path for the current user,
// falling back to a short hashed path if the preferred one is too long for the
// platform's socket-path limit.
func SocketPath() string {
	preferred := filepath.Join(runtimeDir(), "daemon.sock")
	if len(preferred) <= maxSocketPath {
		return preferred
	}
	sum := sha256.Sum256([]byte(preferred))
	return filepath.Join(os.TempDir(), fmt.Sprintf("mcp-%d-%s.sock", os.Getuid(), hex.EncodeToString(sum[:])[:12]))
}

func ensureRuntimeDir() (string, error) {
	dir := runtimeDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}
