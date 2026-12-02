package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ilyachakun/nightshift/internal/control/doors"
	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/control/mask"
	"github.com/ilyachakun/nightshift/internal/control/outbox"
	"github.com/ilyachakun/nightshift/internal/customization/config"
	"github.com/ilyachakun/nightshift/internal/experience/mcpdoor"
	"github.com/ilyachakun/nightshift/internal/observability/summary"
)

// doorSource is how the terminal's decisions are recorded in the book (ADR 0006).
const doorSource = "cli"

const doorUsage = `usage:
  nightshift status [--tenant name]                 open tasks
  nightshift status [--tenant name] --task <task>   one task's timeline: moves, jobs, why a run stopped
  nightshift inbox [--tenant name]                  cards waiting for your answer
  nightshift reply [--tenant name] <task> "<text>"  answer Lead's question or add to the thread
  nightshift approve [--tenant name] <task> [card]  approve the spec card (card: its version in inbox)
  nightshift cancel [--tenant name] <task>          cancel a task that must not run any more`

// doorFlags are shared by the commands that talk to the book.
type doorFlags struct {
	fs      *flag.FlagSet
	dir     *string
	secrets *string
	tenant  *string
}

func newDoorFlags(name string, stderr io.Writer) doorFlags {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return doorFlags{
		fs:      fs,
		dir:     fs.String("config", "/etc/nightshift", "directory with instance.yaml"),
		secrets: fs.String("secrets", config.DefaultSecretsDir, "directory with compose secrets"),
		tenant:  fs.String("tenant", "", "tenant name; default the only tenant of the instance"),
	}
}

// pickTenant returns the named tenant, or the only one.
func pickTenant(inst *config.Instance, name string) (config.Tenant, error) {
	if name != "" {
		t, ok := inst.Tenants[name]
		if !ok {
			return config.Tenant{}, fmt.Errorf("instance %s has no tenant %q", inst.Name, name)
		}
		return t, nil
	}
	names := make([]string, 0, len(inst.Tenants))
	for n := range inst.Tenants {
		names = append(names, n)
	}
	sort.Strings(names)
	if len(names) != 1 {
		return config.Tenant{}, fmt.Errorf("the instance has %d tenants (%s): pass --tenant", len(names), strings.Join(names, ", "))
	}
	return inst.Tenants[names[0]], nil
}

// withDoors opens the book as the service role and runs fn with the tenant's doors.
func withDoors(ctx context.Context, f doorFlags, fn func(context.Context, *doors.Doors, config.Tenant) error) error {
	inst, err := config.LoadInstance(config.NewValidator(), *f.dir)
	if err != nil {
		return err
	}
	t, err := pickTenant(inst, *f.tenant)
	if err != nil {
		return err
	}
	sec := config.Secrets{Dir: *f.secrets}
	url, err := sec.Read(secretServiceURL)
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer pool.Close()
	d := &doors.Doors{Pool: pool, Outbox: &outbox.Outbox{Pool: pool, Mask: mask.NewMasker(url)}, Mover: &flow.Mover{Pool: pool}}
	return fn(ctx, d, t)
}

// doorCmd runs status, inbox, reply and approve for a tenant that works without a chat app.
func doorCmd(name string, args []string, stdout, stderr io.Writer) int {
	f := newDoorFlags(name, stderr)
	var task *int64
	if name == "status" {
		task = f.fs.Int64("task", 0, "show this task's timeline instead of the open tasks")
	}
	if err := f.fs.Parse(args); err != nil {
		return exitUsage
	}
	if badTask(f.fs, task) {
		_, _ = fmt.Fprintln(stderr, "nightshift status: --task needs a task id above 0")
		return exitUsage
	}
	rest := f.fs.Args()
	ctx := context.Background()
	var err error
	switch name {
	case "status":
		err = withDoors(ctx, f, func(ctx context.Context, d *doors.Doors, t config.Tenant) error {
			if *task > 0 {
				return printTimeline(ctx, d, t, *task, stdout)
			}
			lines, err := d.Status(ctx, t)
			_, _ = io.WriteString(stdout, renderStatus(lines))
			return err
		})
	case "inbox":
		err = withDoors(ctx, f, func(ctx context.Context, d *doors.Doors, t config.Tenant) error {
			p, err := d.Inbox(ctx, t)
			_, _ = io.WriteString(stdout, renderInbox(p))
			return err
		})
	case "reply":
		id, text, ok := replyArgs(rest)
		if !ok {
			_, _ = fmt.Fprintln(stderr, doorUsage)
			return exitUsage
		}
		err = withDoors(ctx, f, func(ctx context.Context, d *doors.Doors, t config.Tenant) error {
			return d.Reply(ctx, t, id, text, doorSource)
		})
	case "cancel":
		id, err2 := strconv.ParseInt(strings.TrimPrefix(strings.Join(rest, ""), "#"), 10, 64)
		if len(rest) != 1 || err2 != nil {
			_, _ = fmt.Fprintln(stderr, doorUsage)
			return exitUsage
		}
		err = withDoors(ctx, f, func(ctx context.Context, d *doors.Doors, t config.Tenant) error {
			if err := d.Cancel(ctx, t, id, doorSource); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(stdout, "canceled task #%d\n", id)
			return nil
		})
	case "approve":
		id, card, ok := approveArgs(rest)
		if !ok {
			_, _ = fmt.Fprintln(stderr, doorUsage)
			return exitUsage
		}
		err = withDoors(ctx, f, func(ctx context.Context, d *doors.Doors, t config.Tenant) error {
			return d.Approve(ctx, t, id, card, doorSource)
		})
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "nightshift %s: %v\n", name, err)
		return exitFailure
	}
	return exitOK
}

// approveArgs reads `<task> [card]`; the task may be written #12. No card means the card that
// waits now.
func approveArgs(rest []string) (id int64, card int, ok bool) {
	if len(rest) > 1 && rest[0] == "#" { // `approve # 12` as the shell split it
		rest = append([]string{"#" + rest[1]}, rest[2:]...)
	}
	if len(rest) < 1 || len(rest) > 2 {
		return 0, 0, false
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(rest[0], "#"), 10, 64)
	if err != nil {
		return 0, 0, false
	}
	if len(rest) == 2 {
		if card, err = strconv.Atoi(rest[1]); err != nil || card <= 0 {
			return 0, 0, false
		}
	}
	return id, card, true
}

// replyArgs reads `<task> <text...>`; the task may be written #12.
func replyArgs(rest []string) (int64, string, bool) {
	if len(rest) < 2 {
		return 0, "", false
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(rest[0], "#"), 10, 64)
	text := strings.TrimSpace(strings.Join(rest[1:], " "))
	return id, text, err == nil && text != ""
}

// printTimeline writes one task's timeline (`status --task`).
func printTimeline(ctx context.Context, d *doors.Doors, t config.Tenant, task int64, stdout io.Writer) error {
	entries, err := summary.Timeline(ctx, d.Pool, t.Name, task)
	if err != nil {
		return err
	}
	_, _ = io.WriteString(stdout, summary.FormatTimeline(task, entries, tenantZone(t)))
	return nil
}

// badTask reports a --task flag that was given with an id of 0 or less.
func badTask(fs *flag.FlagSet, task *int64) bool {
	if task == nil || *task > 0 {
		return false
	}
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == "task" })
	return set
}

// tenantZone is the tenant's schedule.timezone, UTC when it is unset or unknown.
func tenantZone(t config.Tenant) *time.Location {
	if t.Schedule.Timezone == "" {
		return time.UTC
	}
	if loc, err := time.LoadLocation(t.Schedule.Timezone); err == nil {
		return loc
	}
	return time.UTC
}

func renderStatus(lines []doors.TaskLine) string {
	if len(lines) == 0 {
		return "no open tasks\n"
	}
	var b strings.Builder
	for _, l := range lines {
		fmt.Fprintf(&b, "#%d  %-13s %s\n", l.ID, l.State, l.Title)
	}
	return b.String()
}

func renderInbox(pending []doors.Pending) string {
	if len(pending) == 0 {
		return "nothing waits for you\n"
	}
	var b strings.Builder
	for _, p := range pending {
		fmt.Fprintf(&b, "#%d  %s\n%s\n", p.TaskID, p.Title, p.Text)
		if len(p.Buttons) > 0 {
			labels := make([]string, 0, len(p.Buttons))
			for _, btn := range p.Buttons {
				labels = append(labels, btn.Action)
			}
			hint := fmt.Sprintf("nightshift approve %d %d", p.TaskID, p.Version)
			if p.Version == 0 {
				hint = fmt.Sprintf("nightshift approve %d", p.TaskID)
			}
			fmt.Fprintf(&b, "  buttons: %s (%s)\n", strings.Join(labels, ", "), hint)
		} else {
			fmt.Fprintf(&b, "  answer with: nightshift reply %d \"...\"\n", p.TaskID)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// mcpCmd serves the doors over stdio for a Claude client (ADR 0006): the client starts it, for
// example `claude mcp add nightshift -- docker compose exec -T nightshift nightshift mcp`.
// Nothing but protocol may reach stdout.
func mcpCmd(args []string, stderr io.Writer) int {
	f := newDoorFlags("mcp", stderr)
	if err := f.fs.Parse(args); err != nil {
		return exitUsage
	}
	err := withDoors(context.Background(), f, func(ctx context.Context, d *doors.Doors, t config.Tenant) error {
		return mcpdoor.Serve(ctx, mcpdoor.New(mcpdoor.Doors{Doors: d, Tenant: t, Source: "mcp"}, mcpdoor.Options{Version: version, Off: t.MCP.ToolsOff}))
	})
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "nightshift mcp: %v\n", err)
		return exitFailure
	}
	return exitOK
}

// secretMCPToken is the file that holds a remote door's token: tenants/<name>/mcp_token for one
// tenant, or mcp_token in the secrets directory when only one tenant opens the door.
const secretMCPToken = "mcp_token"

// remoteListener is one loopback address and the tenants served on it, each with its own token.
type remoteListener struct {
	addr    string
	tenants []config.Tenant
	tokens  []string
}

// planRemoteDoors groups the tenants that open the remote door by listen address, so tenants
// on one address share one tunnel and the token picks the tenant. A tenant's token is its own
// tenants/<name>/mcp_token; the instance's mcp_token serves only when a single tenant opens the
// door and has no file of its own, so one connector never reaches two tenants. A tenant whose
// token is missing, unreadable or shared with another tenant keeps its door shut and is named in
// skipped, as a tenant without a GitHub credential is; the other tenants' doors still open. A
// listen address that is not loopback is a config error (the schema refuses it too) and stops the start.
func planRemoteDoors(tenants map[string]config.Tenant, sec config.Secrets) (out []remoteListener, skipped map[string]error, err error) {
	var open []config.Tenant
	for _, name := range slices.Sorted(maps.Keys(tenants)) {
		if t := tenants[name]; t.MCP.Remote.Listen != "" {
			open = append(open, t)
		}
	}
	skipped = map[string]error{}
	addrs, tokens := map[string]string{}, map[string]string{}
	holders := map[string][]string{} // token -> the tenants that hold it
	for _, t := range open {
		addr, err := canonicalListen(t.MCP.Remote.Listen)
		if err != nil {
			return nil, nil, fmt.Errorf("tenant %s: %w", t.Name, err)
		}
		token, err := remoteToken(t.Name, sec, len(open) == 1)
		if err != nil {
			skipped[t.Name] = err
			continue
		}
		addrs[t.Name], tokens[t.Name] = addr, token
		holders[token] = append(holders[token], t.Name)
	}
	byAddr := map[string]int{}
	for _, t := range open {
		token, ok := tokens[t.Name]
		if !ok {
			continue
		}
		if h := holders[token]; len(h) > 1 { // every holder stays shut: no connector reaches two tenants
			skipped[t.Name] = fmt.Errorf("tenants %s share one %s; give each tenant its own", strings.Join(h, " and "), secretMCPToken)
			continue
		}
		addr := addrs[t.Name]
		i, ok := byAddr[addr]
		if !ok {
			i = len(out)
			byAddr[addr] = i
			out = append(out, remoteListener{addr: addr})
		}
		out[i].tenants = append(out[i].tenants, t)
		out[i].tokens = append(out[i].tokens, token)
	}
	return out, skipped, nil
}

// remoteToken reads a tenant's door token. Only a missing tenant file falls back to the
// instance's mcp_token, and only when alone: a file with a bad mode or no content is an error,
// so a token the owner meant to set never yields silently to the shared one.
func remoteToken(tenant string, sec config.Secrets, alone bool) (string, error) {
	ts, err := sec.Tenant(tenant)
	if err != nil {
		return "", err
	}
	token, err := ts.Read(secretMCPToken)
	if errors.Is(err, fs.ErrNotExist) && alone {
		token, err = sec.Read(secretMCPToken)
	}
	if err != nil {
		return "", fmt.Errorf("the remote MCP door needs tenants/%s/%s (or %s when only one tenant opens the door): %w",
			tenant, secretMCPToken, secretMCPToken, err)
	}
	token = strings.TrimSpace(token)
	if err := mcpdoor.CheckToken(token); err != nil {
		return "", fmt.Errorf("tenants/%s/%s: %w", tenant, secretMCPToken, err)
	}
	return token, nil
}

// canonicalListen checks a listen address and spells it one way, so `localhost:8765` and
// `127.0.0.1:8765` are one listener and not two that race for the port.
func canonicalListen(addr string) (string, error) {
	if err := mcpdoor.ValidateListen(addr); err != nil {
		return "", err
	}
	host, port, _ := net.SplitHostPort(addr)
	if host == "localhost" {
		host = "127.0.0.1"
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 {
		return "", fmt.Errorf("mcp remote: listen %q: the port must be 1 to 65535", addr)
	}
	return net.JoinHostPort(net.ParseIP(host).String(), strconv.FormatUint(n, 10)), nil
}

// onDoorHost moves every listener to the address of host (in compose the name `nightshift-door`,
// an alias on the internal door network that only the tunnel shares), keeping its port. Tenants
// that end up on one port share one listener, as on one loopback address; lookup resolves host.
func onDoorHost(ctx context.Context, listeners []remoteListener, host string, lookup func(context.Context, string) ([]net.IP, error)) ([]remoteListener, error) {
	ips, err := lookup(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("remote door host %s: %w", host, err)
	}
	if len(ips) != 1 {
		return nil, fmt.Errorf("remote door host %s: want one address, got %v", host, ips)
	}
	if !ips[0].IsPrivate() && !ips[0].IsLoopback() { // a container network, never a public address
		return nil, fmt.Errorf("remote door host %s: %s is not a private address", host, ips[0])
	}
	var out []remoteListener
	byAddr := map[string]int{}
	for _, l := range listeners {
		_, port, _ := net.SplitHostPort(l.addr)
		addr := net.JoinHostPort(ips[0].String(), port)
		i, ok := byAddr[addr]
		if !ok {
			i = len(out)
			byAddr[addr] = i
			out = append(out, remoteListener{addr: addr})
		}
		out[i].tenants = append(out[i].tenants, l.tenants...)
		out[i].tokens = append(out[i].tokens, l.tokens...)
	}
	return out, nil
}

// lookupIPv4 resolves a host name to its IPv4 addresses.
func lookupIPv4(ctx context.Context, host string) ([]net.IP, error) {
	return net.DefaultResolver.LookupIP(ctx, "ip4", host)
}

// startRemoteDoors serves the remote MCP door of every tenant that names a listen address in
// its tenant.yaml. It is off by default; the address must be loopback and each tenant has its
// own token (planRemoteDoors). With doorHost (compose sets it) the door binds the tenant's port
// on that name's address instead of loopback (onDoorHost). A door that cannot open is logged and
// stays shut; the factory runs on.
func startRemoteDoors(ctx context.Context, wg *sync.WaitGroup, log *slog.Logger, pool *pgxpool.Pool, inst *config.Instance, sec config.Secrets, ob *outbox.Outbox, doorHost string) error {
	d := &doors.Doors{Pool: pool, Outbox: ob, Mover: &flow.Mover{Pool: pool}}
	listeners, skipped, err := planRemoteDoors(inst.Tenants, sec)
	if err != nil {
		return err
	}
	if doorHost != "" && len(listeners) > 0 {
		if listeners, err = onDoorHost(ctx, listeners, doorHost, lookupIPv4); err != nil {
			log.ErrorContext(ctx, "remote mcp door stays shut", "error", err)
			listeners = nil
		}
	}
	for _, name := range slices.Sorted(maps.Keys(skipped)) {
		log.ErrorContext(ctx, "remote mcp door stays shut for this tenant", "tenant", name, "error", skipped[name])
	}
	for _, l := range listeners {
		names := make([]string, 0, len(l.tenants))
		ds := make([]mcpdoor.Door, 0, len(l.tenants))
		for i, t := range l.tenants {
			names = append(names, t.Name)
			ds = append(ds, mcpdoor.Door{Backend: mcpdoor.Doors{Doors: d, Tenant: t, Source: mcpdoor.SourceRemote}, Token: l.tokens[i], Name: t.Name, Off: t.MCP.ToolsOff})
		}
		h, err := mcpdoor.RemoteMux(ds, mcpdoor.Options{Version: version})
		if err != nil {
			return fmt.Errorf("tenants %s: %w", strings.Join(names, ", "), err)
		}
		ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", l.addr)
		if err != nil { // a port taken by another process shuts these doors, not the factory
			log.ErrorContext(ctx, "remote mcp door cannot listen", "tenants", names, "addr", l.addr, "error", err)
			continue
		}
		srv := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second}
		wg.Go(func() {
			if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
				log.ErrorContext(ctx, "remote mcp door stopped", "tenants", names, "error", err)
			}
		})
		wg.Go(func() {
			<-ctx.Done()
			_ = srv.Shutdown(context.WithoutCancel(ctx))
		})
		log.InfoContext(ctx, "remote mcp door listening", "tenants", names, "addr", l.addr)
	}
	return nil
}
