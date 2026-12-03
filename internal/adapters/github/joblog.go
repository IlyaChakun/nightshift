package github

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// What a failing Actions job's log adds to its check run, bounded like the rest of the detail.
// The annotations of an Actions job often say only "Process completed with exit code 2", so
// the names of the failing tests and their error lines come from the log.
const (
	maxLogBytes     = 16 << 20 // read at most this much of one job's log
	maxLogMarked    = 40       // the last lines that look like a failure
	maxLogBefore    = 25       // the lines right before the first error of the job
	maxLogText      = 3000     // runes of the excerpt
	maxLogLine      = 300      // runes of one line
	maxLogCacheJobs = 64       // excerpts kept; a finished job's log does not change
)

var (
	// logStamp is the time GitHub writes in front of every line of a job log.
	logStamp = regexp.MustCompile(`^\x{feff}?\d{4}-\d\d-\d\dT[\d:.]+Z ?`)
	ansi     = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
	// failureLine matches what common test runners and compilers print for a failure: Go,
	// pytest, Jest and Vitest, Playwright, tsc, make, and GitHub's own error lines.
	failureLine = regexp.MustCompile(`--- FAIL|^\s*FAIL\b|FAILED|\bFAIL:|^\s*panic:|Error:|error:|error TS\d+|##\[error\]|✕|✗|×|AssertionError|Traceback|^\s*●|make: \*\*\*|_test\.go:\d+:|\.(py|ts|tsx|js|go):\d+`)
)

// jobLog returns an excerpt of the log of a failed GitHub Actions job: the last lines that look
// like a failure and the lines right before the job's first error. The check run of an Actions
// job has the job's id. The code host answers with a redirect to its log storage; Go drops the
// token on a redirect to another host. An error or an empty log gives "".
func (c *Client) jobLog(ctx context.Context, base string, job int64) string {
	c.logMu.Lock()
	cached, ok := c.logCache[job]
	c.logMu.Unlock()
	if ok {
		return cached
	}
	var excerpt string
	err := c.stream(ctx, base+"/actions/jobs/"+strconv.FormatInt(job, 10)+"/logs", func(r io.Reader) error {
		var err error
		excerpt, err = logExcerpt(io.LimitReader(r, maxLogBytes))
		return err
	})
	if err != nil {
		return ""
	}
	c.logMu.Lock()
	defer c.logMu.Unlock()
	if c.logCache == nil || len(c.logCache) >= maxLogCacheJobs {
		c.logCache = map[int64]string{}
	}
	c.logCache[job] = excerpt
	return excerpt
}

// stream sends a GET about the repository its path names and hands the body of a 2xx answer
// to read; the token never appears in an error.
func (c *Client) stream(ctx context.Context, path string, read func(io.Reader) error) error {
	base := c.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(base, "/")+path, nil)
	if err != nil {
		return fmt.Errorf("github: %w", err)
	}
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	var repo string
	if parts := strings.SplitN(path, "/", 5); len(parts) >= 4 && parts[1] == "repos" {
		repo = parts[2] + "/" + parts[3]
	}
	token, err := c.token(ctx, repo)
	if err != nil {
		return err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http().Do(req)
	if err != nil {
		return fmt.Errorf("github: GET %s: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		return &Error{Status: resp.StatusCode, Path: path}
	}
	return read(resp.Body)
}

// logExcerpt picks the lines of a job log a fix needs; see jobLog.
func logExcerpt(r io.Reader) (string, error) {
	var p logPicker
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		p.add(sc.Text())
	}
	if err := sc.Err(); err != nil && len(p.marked) == 0 && len(p.recent) == 0 {
		return "", err
	}
	return p.render(), nil
}

// logPicker keeps the lines that look like a failure and the lines before the first error.
type logPicker struct {
	marked, recent, before []string
	seenError              bool
}

func (p *logPicker) add(raw string) {
	line := strings.TrimRight(ansi.ReplaceAllString(logStamp.ReplaceAllString(raw, ""), ""), " \t\r")
	if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "##[group]") || strings.HasPrefix(line, "##[endgroup]") {
		return
	}
	line = clip(line, maxLogLine)
	if strings.HasPrefix(line, "##[error]") && !p.seenError {
		p.seenError = true
		p.before = p.recent
	}
	if failureLine.MatchString(line) {
		p.marked = appendLast(p.marked, line, maxLogMarked)
	}
	if !p.seenError {
		p.recent = appendLast(p.recent, line, maxLogBefore)
	}
}

func (p *logPicker) render() string {
	before := p.before
	if !p.seenError {
		before = p.recent // a job cut short has no error line; its end is the best guess
	}
	if len(p.marked) == 0 && len(before) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nfrom the job log:")
	for _, l := range p.marked {
		b.WriteString("\n" + l)
	}
	header := false
	for _, l := range before {
		if slices.Contains(p.marked, l) {
			continue
		}
		if !header {
			b.WriteString("\nlast lines before the first error:")
			header = true
		}
		b.WriteString("\n" + l)
	}
	return clip(b.String(), maxLogText)
}

// appendLast appends line and keeps only the last n lines.
func appendLast(lines []string, line string, n int) []string {
	lines = append(lines, line)
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}
