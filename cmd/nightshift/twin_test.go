//go:build twins

package main

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/ilyachakun/nightshift/internal/adapters/github"
	"github.com/ilyachakun/nightshift/internal/control/codehost"
	"github.com/ilyachakun/nightshift/internal/control/trustedgit"
)

// syncBuf lets the test read the twin's output while the twin writes it.
type syncBuf struct {
	mu chan struct{}
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu <- struct{}{}
	defer func() { <-s.mu }()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu <- struct{}{}
	defer func() { <-s.mu }()
	return s.b.String()
}

// T6: the twin process serves a repository to the service's own clients: clone, push of a task
// branch, a pull request and its merge through the REST client, then a fetch that sees the merge.
func TestTwinGitHubServesTheServicesClients(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	out, done := &syncBuf{mu: make(chan struct{}, 1)}, make(chan int, 1)
	go func() {
		done <- twinGitHub(ctx, []string{"--listen", "127.0.0.1:0", "--root", t.TempDir(), "--repos", "example/app", "--token", "tw"}, out, io.Discard)
	}()
	var addr string
	for deadline := time.Now().Add(10 * time.Second); addr == "" && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if _, a, ok := strings.Cut(out.String(), "listening on "); ok {
			addr = strings.TrimSpace(a)
		}
	}
	if addr == "" {
		t.Fatal("the twin did not start")
	}
	base := "http://" + addr
	auth := trustedgit.Auth{Token: "tw"}
	g := &trustedgit.Git{}
	g.Dir = t.TempDir()

	mirror, err := g.EnsureMirror(ctx, "example/app", base+"/example/app.git", auth)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.EnsureMirror(ctx, "bad/app", base+"/example/app.git", trustedgit.Auth{Token: "wrong"}); err == nil {
		t.Fatal("a wrong token cloned")
	}
	mainSHA := mustRun(t, g, mirror, "rev-parse", "refs/heads/main")
	tree := mustRun(t, g, mirror, "rev-parse", "main^{tree}")
	commit := mustRun(t, g, mirror, "-c", "user.name=t", "-c", "user.email=t@example.test", "commit-tree", tree, "-p", mainSHA, "-m", "task")
	mustRun(t, g, mirror, "update-ref", "refs/heads/ns/t1", commit)
	if err := g.Push(ctx, mirror, base+"/example/app.git", "ns/t1", auth); err != nil {
		t.Fatal(err)
	}

	forge := &github.Client{BaseURL: base, Token: "tw"}
	ref, err := forge.OpenPR(ctx, codehost.OpenPR{Repo: "example/app", Head: "ns/t1", Base: "main", Title: "task"})
	if err != nil {
		t.Fatal(err)
	}
	if ref.HeadSHA != commit {
		t.Fatalf("the pull request head is %s, the pushed commit is %s", ref.HeadSHA, commit)
	}
	merged, err := forge.Merge(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.EnsureMirror(ctx, "example/app", base+"/example/app.git", auth); err != nil {
		t.Fatal(err)
	}
	if got := mustRun(t, g, mirror, "rev-parse", "refs/heads/main"); got != merged || got == mainSHA {
		t.Fatalf("main is %s after the merge, want the merge commit %s (was %s)", got, merged, mainSHA)
	}
	if got := mustRun(t, g, mirror, "log", "-1", "--format=%P", "main"); got != mainSHA {
		t.Fatalf("the merge commit's parent is %s, want %s", got, mainSHA)
	}

	stop()
	select {
	case code := <-done:
		if code != exitOK {
			t.Fatalf("the twin exited with %d", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the twin did not stop")
	}
}

// The production build has no twin command: without the tag, `nightshift twin` is an unknown
// command. This test file runs with the tag, so it checks the other half: the tagged build
// does have it, and the command table of the design does not list it.
func TestTwinIsNotInTheCommandTable(t *testing.T) {
	for _, c := range commands {
		if c.name == "twin" {
			t.Fatal("twin is listed in commands; it must stay out of the production usage")
		}
	}
	if twinCommand() == nil {
		t.Fatal("the tagged build lost its twin command")
	}
}

func mustRun(t *testing.T, g *trustedgit.Git, dir string, args ...string) string {
	t.Helper()
	out, err := g.Run(t.Context(), dir, nil, nil, args...)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out)
}
