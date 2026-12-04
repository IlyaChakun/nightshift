package main

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ilyachakun/nightshift/internal/control/mask"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/experience/mcpdoor"
	"github.com/ilyachakun/nightshift/internal/experience/readapi"
	"github.com/ilyachakun/nightshift/internal/experience/webdoor"
)

// Secrets of the read API: its bearer token, and the connection string of its SELECT-only role.
const (
	secretUIToken   = "ui_token"
	secretReadAPIDB = "readapi_url"   //nolint:gosec // the name of a secret file, not a credential
	secretDoorToken = "ui_door_token" //nolint:gosec // the name of a secret file, not a credential
)

// startReadAPI serves the read-only JSON API of the web UI (ADR 0034, 0035) on a loopback
// address. It stays off without --ui-listen or without the ui_token secret, and a failure shuts
// only the API, never the factory.
func startReadAPI(ctx context.Context, wg *sync.WaitGroup, log *slog.Logger, inst *config.Instance, sec config.Secrets, door webdoor.Backend, rolesDir, standardsDir, listen, host string, known ...string) {
	if listen == "" {
		return
	}
	raw, err := sec.Read(secretUIToken)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err == nil {
		err = mcpdoor.ValidateListen(listen)
	}
	var h http.Handler
	var pool *pgxpool.Pool
	if err == nil {
		var url string
		if url, err = sec.Read(secretReadAPIDB); err == nil {
			if pool, err = pgxpool.New(ctx, url); err == nil {
				b := &readapi.Book{
					Pool: pool, Version: version, CodeHostURL: cmp.Or(inst.CodeHost.GitURL, config.DefaultGitURL), Config: inst.Tenants, Roles: os.DirFS(rolesDir), Standards: os.DirFS(standardsDir), Mask: mask.NewMasker(append(slices.Clone(known), url)...),
					Subscription: subscriptionProviders(inst.Providers),
					DoorOpen:     func(tenant string) bool { return inst.Tenants[tenant].MCP.Remote.Listen != "" },
				}
				h, err = readapi.New(b, strings.TrimSpace(raw))
			}
		}
	}
	if err != nil {
		log.ErrorContext(ctx, "read API stays shut", "error", err)
		if pool != nil {
			pool.Close()
		}
		return
	}
	h = withWebDoor(ctx, log, h, door, inst, sec)
	if host != "" {
		if listen, err = onHostAddr(ctx, listen, host, lookupIPv4); err != nil {
			log.ErrorContext(ctx, "read API cannot bind", "host", host, "error", err)
			pool.Close()
			return
		}
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", listen)
	if err != nil {
		log.ErrorContext(ctx, "read API cannot listen", "addr", listen, "error", err)
		pool.Close()
		return
	}
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second}
	wg.Go(func() {
		if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			log.ErrorContext(ctx, "read API stopped", "error", err)
		}
	})
	wg.Go(func() {
		<-ctx.Done()
		_ = srv.Shutdown(context.WithoutCancel(ctx))
		pool.Close()
	})
	log.InfoContext(ctx, "read API listening", "addr", listen)
}

// withWebDoor serves the web UI's chat door (ADR 0039) under /door/ beside the read API, when the
// ui_door_token secret exists; without it, or with a token too short, only the read API answers.
// The door has its own sign-in; the read API's bearer token never opens it.
func withWebDoor(ctx context.Context, log *slog.Logger, api http.Handler, door webdoor.Backend, inst *config.Instance, sec config.Secrets) http.Handler {
	raw, err := sec.Read(secretDoorToken)
	if errors.Is(err, fs.ErrNotExist) {
		return api
	}
	var wd http.Handler
	if err == nil {
		wd, err = webdoor.New(door, inst.Tenants, strings.TrimSpace(raw))
	}
	if err != nil {
		log.ErrorContext(ctx, "web chat door stays shut", "error", err)
		return api
	}
	mux := http.NewServeMux()
	mux.Handle("/door/", wd)
	mux.Handle("/", api)
	log.InfoContext(ctx, "web chat door open", "tenants", writeTenants(inst.Tenants))
	return mux
}

// writeTenants names the tenants whose browser may write.
func writeTenants(all map[string]config.Tenant) []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(all)) {
		if all[name].Web.Write {
			out = append(out, name)
		}
	}
	return out
}

// onHostAddr is listen's port on the one private address of host: a container network the UI proxy
// shares with this service. A public address never qualifies.
func onHostAddr(ctx context.Context, listen, host string, lookup func(context.Context, string) ([]net.IP, error)) (string, error) {
	ls, err := onDoorHost(ctx, []remoteListener{{addr: listen}}, host, lookup)
	if err != nil {
		return "", err
	}
	return ls[0].addr, nil
}

// subscriptionProviders names the providers whose cost is an API-price estimate, not a charge.
func subscriptionProviders(all map[string]config.Provider) map[string]bool {
	out := map[string]bool{}
	for name, p := range all {
		out[name] = p.Auth == "subscription" || p.Auth == "chatgpt"
	}
	return out
}
