// Package settings centralizes the MCP_* runtime knobs carried over from the
// TypeScript tool so every package reads them consistently.
package settings

import (
	"os"
	"strconv"
	"time"
)

type Settings struct {
	Timeout     time.Duration // MCP_TIMEOUT (seconds)
	Concurrency int           // MCP_CONCURRENCY
	MaxRetries  int           // MCP_MAX_RETRIES
	RetryDelay  time.Duration // MCP_RETRY_DELAY (ms)
	NoDaemon    bool          // MCP_NO_DAEMON
	DaemonIdle  time.Duration // MCP_DAEMON_TIMEOUT (seconds)
	Debug       bool          // MCP_DEBUG
	StrictEnv   bool          // MCP_STRICT_ENV
}

// Load reads settings from the environment, applying defaults.
func Load() Settings {
	return Settings{
		Timeout:     time.Duration(envInt("MCP_TIMEOUT", 1800)) * time.Second,
		Concurrency: envInt("MCP_CONCURRENCY", 5),
		MaxRetries:  envInt("MCP_MAX_RETRIES", 3),
		RetryDelay:  time.Duration(envInt("MCP_RETRY_DELAY", 1000)) * time.Millisecond,
		NoDaemon:    envBool("MCP_NO_DAEMON"),
		DaemonIdle:  time.Duration(envInt("MCP_DAEMON_TIMEOUT", 60)) * time.Second,
		Debug:       envBool("MCP_DEBUG"),
		StrictEnv:   envBool("MCP_STRICT_ENV"),
	}
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func envBool(key string) bool {
	v := os.Getenv(key)
	return v != "" && v != "0" && v != "false"
}
