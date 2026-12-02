package mcpdoor

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"net/http"
	"path"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Source names of the doors in the book.
const (
	SourceStdio  = "mcp"
	SourceRemote = "mcp-remote"
)

// Door is one tenant's tools behind its own bearer token. Name, when set, is the path segment of
// its own URL, `/mcp/<name>`.
type Door struct {
	Backend Backend
	Token   string
	Name    string
	// Off names the tools this door does not offer, besides Options.Off.
	Off []string
}

// RemoteHandler serves one tenant's tools over streamable HTTP; see RemoteMux.
func RemoteHandler(b Backend, token string, o Options) (http.Handler, error) {
	return RemoteMux([]Door{{Backend: b, Token: token}}, o)
}

// RemoteMux serves the tools over streamable HTTP for a claude.ai project, which cannot reach a
// local process. Several tenants may share one listener, and so one tunnel address: the bearer
// token of a request picks the tenant, so a connector reaches only the tenant whose token it
// holds. Every request needs `Authorization: Bearer <token>`; two doors with the same token are
// refused. A path `/mcp/<name>/...` must name the token's own door, so each tenant can have its own
// URL (claude.ai refuses two connectors with one URL); a bare `/mcp` stays valid. The caller picks the tools (Options.Allowed) and binds the listener to loopback; see
// ValidateListen.
func RemoteMux(doors []Door, o Options) (http.Handler, error) {
	if len(doors) == 0 {
		return nil, errors.New("mcp remote: no door to serve")
	}
	type route struct {
		hash  [sha256.Size]byte
		name  string
		inner http.Handler
	}
	routes := make([]route, 0, len(doors))
	for i, d := range doors {
		if err := CheckToken(d.Token); err != nil {
			return nil, err
		}
		h := sha256.Sum256([]byte(d.Token))
		if err := unique(doors[:i], h, d.Name); err != nil {
			return nil, fmt.Errorf("mcp remote: door %d: %w", i+1, err)
		}
		own := o
		own.Off = append(slices.Clip(o.Off), d.Off...)
		srv := New(d.Backend, own)
		routes = append(routes, route{hash: h, name: d.Name, inner: mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, nil)})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		got := sha256.Sum256([]byte(strings.TrimPrefix(auth, "Bearer ")))
		var match *route
		for i := range routes { // every route is compared, so the time does not tell which one matched
			if subtle.ConstantTimeCompare(got[:], routes[i].hash[:]) == 1 {
				match = &routes[i]
			}
		}
		if !strings.HasPrefix(auth, "Bearer ") || match == nil || !pathFits(r.URL.Path, match.name) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="nightshift"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		match.inner.ServeHTTP(w, r)
	}), nil
}

// unique refuses a door whose token or name an earlier door already has.
func unique(earlier []Door, hash [sha256.Size]byte, name string) error {
	for _, e := range earlier {
		if sha256.Sum256([]byte(e.Token)) == hash {
			return errors.New("shares a token with another door; give each tenant its own")
		}
		if name != "" && e.Name == name {
			return fmt.Errorf("another door is named %q", name)
		}
	}
	return nil
}

// pathFits: a named door answers only on `/mcp` and `/mcp/<its name>[/...]`, after cleaning the
// path; an unnamed door answers on any path. A wrong name gets the same 401 as a wrong token, so
// the path does not tell which tenants exist.
func pathFits(p, name string) bool {
	if name == "" {
		return true
	}
	p = path.Clean("/" + p)
	rest, ok := strings.CutPrefix(p, "/mcp/"+name)
	return p == "/mcp" || (ok && (rest == "" || strings.HasPrefix(rest, "/")))
}

// minTokenLen keeps a guessable token out; `openssl rand -hex 32` gives 64.
const minTokenLen = 32

// CheckToken refuses a token too short to be a secret.
func CheckToken(token string) error {
	if len(token) < minTokenLen {
		return fmt.Errorf("mcp remote: the token must be at least %d characters", minTokenLen)
	}
	return nil
}

// ValidateListen accepts only a loopback address: the person exposes the door with an outbound
// tunnel of their choice, so the host itself opens no port (ADR 0006).
func ValidateListen(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("mcp remote: listen %q: %w", addr, err)
	}
	ip := net.ParseIP(host)
	if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return fmt.Errorf("mcp remote: listen %q is not a loopback address; use 127.0.0.1 and a tunnel", addr)
	}
	return nil
}
