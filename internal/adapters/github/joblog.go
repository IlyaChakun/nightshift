package github

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ilyachakun/nightshift/internal/control/mask"
)

// What a failing Actions job's log adds to its check run, bounded like the rest of the detail.
// The annotations of an Actions job often say only "Process completed with exit code 2", so
// the names of the failing tests and their error lines come from the log.
const (
	maxLogBytes     = 64 << 20 // read at most this much of one job's log; its end has the failure
	maxLogMarked    = 40       // the last lines that look like a failure
	maxLogBefore    = 25       // the lines right before the first error of the job
	maxLogText      = 3000     // runes of the excerpt
	maxLogLine      = 300      // runes of one line
	maxLogRawLine   = 64 << 10 // bytes of one raw line kept; the rest of a longer line is skipped
	maxLogCacheJobs = 64       // excerpts kept; a finished job's log does not change
	logTimeout      = 20 * time.Second
	logRetryAfter   = 10 * time.Minute // a failed read is tried again after this
)

var (
	// logStamp is the time GitHub writes in front of every line of a job log.
	logStamp = regexp.MustCompile(`^\x{feff}?\d{4}-\d\d-\d\dT[\d:.]+Z ?`)
	ansi     = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
	// failureLine matches what common test runners and compilers print for a failure: Go,
	// pytest, Jest and Vitest, Playwright, tsc, make, and GitHub's own error lines.
	failureLine = regexp.MustCompile(`--- FAIL|^\s*FAIL\b|FAILED|\bFAIL:|^\s*panic:|Error:|error:|error TS\d+|##\[error\]|✕|✗|×|AssertionError|Traceback|^\s*●|make: \*\*\*|_test\.go:\d+:|\.(py|ts|tsx|js|go):\d+`)
)

// logEntry is a cached excerpt; a failed read keeps an empty one until retry.
type logEntry struct {
	excerpt string
	retry   time.Time // zero for a read that succeeded
}

// jobLog returns an excerpt of the log of a failed GitHub Actions job: the last lines that look
// like a failure and the lines right before the job's first error, with token shapes masked.
// The check run of an Actions job has the job's id. The code host answers with a redirect to its
// log storage; net/http does not forward the token to another host. An error gives "".
func (c *Client) jobLog(ctx context.Context, base string, job int64) string {
	c.logMu.Lock()
	e, ok := c.logCache[job]
	c.logMu.Unlock()
	if ok && (e.retry.IsZero() || time.Now().Before(e.retry)) {
		return e.excerpt
	}
	ctx, cancel := context.WithTimeout(ctx, logTimeout)
	defer cancel()
	err := c.stream(ctx, base+"/actions/jobs/"+strconv.FormatInt(job, 10)+"/logs", func(r io.Reader) error {
		var err error
		e.excerpt, err = logExcerpt(io.LimitReader(r, maxLogBytes))
		return err
	})
	e.retry = time.Time{}
	if err != nil {
		e = logEntry{retry: time.Now().Add(logRetryAfter)}
	}
	c.logMu.Lock()
	defer c.logMu.Unlock()
	if c.logCache == nil {
		c.logCache = map[int64]logEntry{}
	}
	for k := range c.logCache {
		if len(c.logCache) < maxLogCacheJobs {
			break
		}
		delete(c.logCache, k) // any one; the order does not matter for a bound
	}
	c.logCache[job] = e
	return e.excerpt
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

// logExcerpt picks the lines of a job log a fix needs; see jobLog. A line longer than
// maxLogRawLine is cut, not fatal, so the lines after it still count.
func logExcerpt(r io.Reader) (string, error) {
	var p logPicker
	br := bufio.NewReaderSize(r, maxLogRawLine)
	for {
		line, err := readLine(br)
		if line != nil {
			p.add(string(line))
		}
		if errors.Is(err, io.EOF) {
			return p.render(), nil
		}
		if err != nil {
			return "", err
		}
	}
}

// readLine returns one line without its end, cut to the reader's buffer; it skips the rest
// of a longer line. At the end it returns the last line, if any, with io.EOF.
func readLine(br *bufio.Reader) ([]byte, error) {
	line, err := br.ReadSlice('\n')
	out := bytes.Clone(line)
	for errors.Is(err, bufio.ErrBufferFull) {
		_, err = br.ReadSlice('\n')
	}
	if errors.Is(err, io.EOF) && len(out) == 0 {
		return nil, io.EOF
	}
	return bytes.TrimRight(out, "\n"), err
}

// logPicker keeps the lines that look like a failure and the lines before the first error.
type logPicker struct {
	marked, recent, before []string
	seenError              bool
	masker                 *mask.Masker
}

func (p *logPicker) add(raw string) {
	line := strings.TrimRight(ansi.ReplaceAllString(logStamp.ReplaceAllString(raw, ""), ""), " \t\r")
	if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "##[group]") || strings.HasPrefix(line, "##[endgroup]") {
		return
	}
	if p.masker == nil {
		p.masker = mask.NewMasker()
	}
	// Masked before it is cut, so a cut cannot leave a token too short to be recognized.
	line = clip(p.masker.String(line), maxLogLine)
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
	before, heading := p.before, "\nlast lines before the first error:"
	if !p.seenError {
		before, heading = p.recent, "\nlast lines of the log:" // a job cut short has no error line
	}
	if len(p.marked) == 0 && len(before) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nfrom the job log:")
	for _, l := range p.marked {
		b.WriteString("\n" + l)
	}
	for _, l := range before {
		if slices.Contains(p.marked, l) {
			continue
		}
		b.WriteString(heading + "\n" + l)
		heading = ""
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
