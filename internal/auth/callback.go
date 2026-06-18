package auth

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"
)

// callbackResult carries the parsed authorization response from the loopback
// redirect.
type callbackResult struct {
	code  string
	state string
	iss   string
	err   string
}

// loopbackServer is a one-shot HTTP server bound to an ephemeral localhost port
// that captures the OAuth redirect.
type loopbackServer struct {
	ln     net.Listener
	srv    *http.Server
	result chan callbackResult
	path   string
}

// newLoopbackServer binds 127.0.0.1 on an ephemeral port and starts serving.
func newLoopbackServer() (*loopbackServer, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("binding loopback callback listener: %w", err)
	}
	ls := &loopbackServer{
		ln:     ln,
		result: make(chan callbackResult, 1),
		path:   "/callback",
	}
	mux := http.NewServeMux()
	mux.HandleFunc(ls.path, ls.handle)
	ls.srv = &http.Server{Handler: mux}
	go ls.srv.Serve(ln)
	return ls, nil
}

func (ls *loopbackServer) redirectURI() string {
	return fmt.Sprintf("http://%s%s", ls.ln.Addr().String(), ls.path)
}

func (ls *loopbackServer) handle(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	res := callbackResult{
		code:  q.Get("code"),
		state: q.Get("state"),
		iss:   q.Get("iss"),
		err:   q.Get("error"),
	}
	w.Header().Set("Content-Type", "text/html")
	if res.err != "" || res.code == "" {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprintf(w, callbackHTML, "Authentication failed", "You can close this tab and return to the terminal.")
	} else {
		fmt.Fprintf(w, callbackHTML, "Authentication complete", "You can close this tab and return to the terminal.")
	}
	select {
	case ls.result <- res:
	default:
	}
}

// wait blocks for the redirect or the context/timeout, then shuts down.
func (ls *loopbackServer) wait(ctx context.Context, timeout time.Duration) (callbackResult, error) {
	defer ls.close()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case res := <-ls.result:
		if res.err != "" {
			return res, fmt.Errorf("authorization server returned error: %s", res.err)
		}
		return res, nil
	case <-ctx.Done():
		return callbackResult{}, ctx.Err()
	case <-timer.C:
		return callbackResult{}, fmt.Errorf("timed out waiting for browser authorization after %s", timeout)
	}
}

func (ls *loopbackServer) close() {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = ls.srv.Shutdown(shutdownCtx)
}

const callbackHTML = `<!doctype html><html><head><meta charset="utf-8"><title>mcp-cli</title>
<style>body{font-family:system-ui,sans-serif;text-align:center;padding:4rem;color:#222}
h1{font-size:1.4rem}p{color:#666}</style></head>
<body><h1>%s</h1><p>%s</p></body></html>`
