//go:build twins

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ilyachakun/nightshift/internal/adapters/github/fake"
)

// The twin command exists only in a build with the tag `twins` (ADR 0033): the production
// binary has no way to start a fake code host.
func twinCommand() func(args []string, stdout, stderr io.Writer) int { return twinMain }

func twinMain(args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if len(args) == 0 || args[0] != "github" {
		_, _ = fmt.Fprintln(stderr, "usage: nightshift twin github [--listen addr] [--root dir] [--repos owner/name,...] [--branch name] [--token t]")
		return exitUsage
	}
	return twinGitHub(ctx, args[1:], stdout, stderr)
}

// twinGitHub serves the code host's twin with Git smart HTTP until ctx ends. It prints
// "listening on <addr>" once the port is open.
func twinGitHub(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("twin github", flag.ContinueOnError)
	fs.SetOutput(stderr)
	listen := fs.String("listen", ":8080", "address to listen on")
	root := fs.String("root", "/twin", "folder of the bare repositories")
	repos := fs.String("repos", "", "comma-separated owner/name repositories to create with one commit")
	branch := fs.String("branch", "main", "default branch of the created repositories")
	seed := fs.String("seed", "", "folder whose files are the first commit of every created repository; empty makes a README")
	ci := fs.String("ci-check", "ci", "name of the check every commit passes at once; empty reports no check")
	token := fs.String("token", "twin-token", "the token the twin accepts (a synthetic value, never a real credential)")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	srv := fake.NewServer(*token)
	srv.GitRoot, srv.AutoCI = *root, *ci
	for repo := range strings.SplitSeq(*repos, ",") {
		if repo = strings.TrimSpace(repo); repo == "" {
			continue
		}
		if err := srv.Seed(repo, *branch, *seed); err != nil {
			_, _ = fmt.Fprintln(stderr, "nightshift twin github:", err)
			return exitFailure
		}
	}
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", *listen)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "nightshift twin github:", err)
		return exitFailure
	}
	_, _ = fmt.Fprintln(stdout, "listening on", ln.Addr())
	hs := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shut, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = hs.Shutdown(shut)
	}()
	if err := hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		_, _ = fmt.Fprintln(stderr, "nightshift twin github:", err)
		return exitFailure
	}
	return exitOK
}
