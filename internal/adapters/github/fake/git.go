package fake

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// route sends /<owner>/<repo>.git/... to Git smart HTTP and the rest to the REST routes.
func (s *Server) route(rest http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 3)
		if len(parts) == 3 && strings.HasSuffix(parts[1], ".git") {
			s.serveGit(w, r, parts[0], strings.TrimSuffix(parts[1], ".git"), parts[2])
			return
		}
		rest.ServeHTTP(w, r)
	})
}

// dir is the bare repository of owner/name, taken from the folder listing under GitRoot so the
// path is one that exists, never one built from a request. ok is false without GitRoot, for an
// unsafe name or when there is no such repository.
func (s *Server) dir(repo string) (string, bool) {
	owner, name, found := strings.Cut(repo, "/")
	if s.GitRoot == "" || !found || !nameRe.MatchString(owner) || !nameRe.MatchString(name) {
		return "", false
	}
	owners, err := os.ReadDir(s.GitRoot)
	if err != nil {
		return "", false
	}
	for _, o := range owners {
		if o.Name() != owner || !o.IsDir() {
			continue
		}
		repos, err := os.ReadDir(filepath.Join(s.GitRoot, o.Name()))
		if err != nil {
			return "", false
		}
		for _, r := range repos {
			if r.Name() == name+".git" && r.IsDir() {
				return filepath.Join(s.GitRoot, o.Name(), r.Name()), true
			}
		}
	}
	return "", false
}

// protocol is the Git-Protocol header reduced to the one value git needs.
func protocol(r *http.Request) string {
	if strings.Contains(r.Header.Get("Git-Protocol"), "version=2") {
		return "version=2"
	}
	return ""
}

// serveGit speaks the smart HTTP protocol with git's own stateless RPC commands, the ones
// `git http-backend` runs, so the twin needs only git itself.
func (s *Server) serveGit(w http.ResponseWriter, r *http.Request, owner, name, rest string) {
	// What trustedgit sends: user x-access-token, the token as the password.
	user, pass, ok := r.BasicAuth()
	if !ok || user != "x-access-token" || subtle.ConstantTimeCompare([]byte(pass), []byte(s.Token)) != 1 {
		w.Header().Set("WWW-Authenticate", `Basic realm="twin"`)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	dir, ok := s.dir(owner + "/" + name)
	if !ok {
		http.Error(w, "repository not found", http.StatusNotFound)
		return
	}
	asked := rest
	if r.Method == http.MethodGet && rest == "info/refs" {
		asked = r.URL.Query().Get("service")
	} else if r.Method != http.MethodPost {
		asked = ""
	}
	// The service becomes one of two constants, never the request's own text.
	var service, sub string
	switch asked {
	case "git-upload-pack":
		service, sub = "git-upload-pack", "upload-pack"
	case "git-receive-pack":
		service, sub = "git-receive-pack", "receive-pack"
	default:
		http.NotFound(w, r)
		return
	}
	args := []string{sub, "--stateless-rpc"}
	w.Header().Set("Cache-Control", "no-cache")
	body := r.Body
	if rest == "info/refs" {
		args = append(args, "--advertise-refs")
		w.Header().Set("Content-Type", "application/x-"+service+"-advertisement")
		if protocol(r) == "" { // protocol 2 has no service line
			line := "# service=" + service + "\n"
			_, _ = fmt.Fprintf(w, "%04x%s0000", len(line)+4, line)
		}
		body = http.NoBody
	} else {
		w.Header().Set("Content-Type", "application/x-"+service+"-result")
		if r.Header.Get("Content-Encoding") == "gzip" {
			gz, err := gzip.NewReader(r.Body)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			body = gz
		}
	}
	cmd := exec.CommandContext(r.Context(), "git", append(args, dir)...) //nolint:gosec // G204: git with a fixed service name and a folder under GitRoot whose name nameRe checked
	cmd.Stdin, cmd.Stdout = body, w
	cmd.Env = append(gitEnv(), "GIT_PROTOCOL="+protocol(r))
	_ = cmd.Run() // a failure after the first byte cannot change the status; the client sees a broken stream
}

// gitEnv is the environment of the git children: the PATH to find git, and a throwaway HOME so
// no user config applies.
func gitEnv() []string {
	return []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.TempDir(), "GIT_CONFIG_NOSYSTEM=1"} //nolint:forbidigo // git must be found on the twin's PATH; nothing else is passed
}

// git runs git in a repository and returns its trimmed output.
func git(dir, stdin string, args ...string) (string, error) { return gitWith(dir, nil, stdin, args...) }

// gitWith is git with more environment variables.
func gitWith(dir string, env []string, stdin string, args ...string) (string, error) {
	cmd := exec.CommandContext(context.Background(), "git", append([]string{"-C", dir}, args...)...) //nolint:gosec // G204: fixed git subcommands in a twin
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Env = append(append(gitEnv(), env...), "GIT_AUTHOR_NAME=twin", "GIT_AUTHOR_EMAIL=twin@example.test", "GIT_COMMITTER_NAME=twin", "GIT_COMMITTER_EMAIL=twin@example.test")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(errb.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

// Seed creates the bare repository owner/name under GitRoot with one commit on branch and makes
// the repository document name that branch as its default. The commit holds the files of the
// folder from, or a README when from is empty. A repository that already has the branch is left
// as it is.
func (s *Server) Seed(repo, branch, from string) error {
	owner, name, found := strings.Cut(repo, "/")
	if s.GitRoot == "" || !found || !nameRe.MatchString(owner) || !nameRe.MatchString(name) || !nameRe.MatchString(branch) {
		return fmt.Errorf("fake: cannot seed %q on %q with GitRoot %q", repo, branch, s.GitRoot)
	}
	d := filepath.Join(s.GitRoot, owner, name+".git")
	if s.branchHead(repo, branch) != "" { // a restart on the same root keeps the work already there
		s.SetDefaultBranch(repo, branch)
		return nil
	}
	if err := os.MkdirAll(d, 0o750); err != nil {
		return err
	}
	if _, err := git(d, "", "init", "--bare", "--quiet", "--initial-branch="+branch); err != nil {
		return err
	}
	tree, err := seedTree(d, repo, from)
	if err != nil {
		return err
	}
	commit, err := git(d, "", "commit-tree", tree, "-m", "Initial commit")
	if err != nil {
		return err
	}
	if _, err := git(d, "", "update-ref", "refs/heads/"+branch, commit); err != nil {
		return err
	}
	s.SetDefaultBranch(repo, branch)
	return nil
}

// branches lists the branches of a bare repository as name and commit, as git reports them.
func branches(dir string) map[string]string {
	out, err := git(dir, "", "for-each-ref", "--format=%(refname:short) %(objectname)", "refs/heads")
	if err != nil {
		return nil
	}
	list := map[string]string{}
	for line := range strings.SplitSeq(out, "\n") {
		if name, commit, ok := strings.Cut(line, " "); ok {
			list[name] = commit
		}
	}
	return list
}

// seedTree writes the tree of the first commit: the folder's files, or a README.
func seedTree(d, repo, from string) (string, error) {
	if from == "" {
		blob, err := git(d, "# "+repo+"\n", "hash-object", "-w", "--stdin")
		if err != nil {
			return "", err
		}
		return git(d, "100644 blob "+blob+"\tREADME.md\n", "mktree")
	}
	abs, err := filepath.Abs(from)
	if err != nil {
		return "", err
	}
	idx := filepath.Join(d, "seed.index")
	defer os.Remove(idx) //nolint:errcheck // a leftover scratch index is harmless
	env := []string{"GIT_INDEX_FILE=" + idx}
	if _, err := gitWith(d, env, "", "--work-tree="+abs, "add", "--all"); err != nil {
		return "", err
	}
	return gitWith(d, env, "", "write-tree")
}

// branchHead is where a branch of the bare repository points ("" without one).
func (s *Server) branchHead(repo, branch string) string {
	d, ok := s.dir(repo)
	if !ok {
		return ""
	}
	return branches(d)[branch]
}

// ownName is the branch's name as the repository lists it: the text git reported, not the
// request's.
func ownName(dir, branch string) (string, bool) {
	for name := range branches(dir) {
		if name == branch {
			return name, true
		}
	}
	return "", false
}

// markMerged squashes the pull request into its base branch when the twin holds the repository,
// as GitHub does, and then marks it merged. It changes nothing on an error. The caller holds the
// lock.
func (s *Server) markMerged(p *PR, login string) error {
	if d, ok := s.dir(p.Repo); ok {
		base, head := s.branchHead(p.Repo, p.Base), s.branchHead(p.Repo, p.Head)
		baseName, ok := ownName(d, p.Base)
		if base == "" || head == "" || !ok {
			return errors.New("the base or head branch is not in the repository")
		}
		tree, err := git(d, "", "merge-tree", "--write-tree", base, head)
		if err != nil {
			return err
		}
		commit, err := git(d, "", "commit-tree", strings.SplitN(tree, "\n", 2)[0], "-p", base, "-m", fmt.Sprintf("%s (#%d)", p.Title, p.Number))
		if err != nil {
			return err
		}
		if _, err := git(d, "", "update-ref", "refs/heads/"+baseName, commit, base); err != nil {
			return err
		}
		p.mergeSHA = commit
	}
	p.Merged, p.State, p.MergedBy = true, "closed", login
	return nil
}

// commitOn adds a commit that changes nothing to a branch of the bare repository, as a new push
// would, and returns it ("" when the twin does not hold the branch).
func (s *Server) commitOn(repo, branch, message string) string {
	d, ok := s.dir(repo)
	head := s.branchHead(repo, branch)
	name, named := "", false
	if ok {
		name, named = ownName(d, branch)
	}
	if !ok || !named || head == "" {
		return ""
	}
	commit, err := git(d, "", "commit-tree", head+"^{tree}", "-p", head, "-m", message)
	if err != nil {
		return ""
	}
	if _, err := git(d, "", "update-ref", "refs/heads/"+name, commit, head); err != nil {
		return ""
	}
	return commit
}
