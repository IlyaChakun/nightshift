package github

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestLogExcerpt(t *testing.T) {
	t.Parallel()
	var noisy []string
	for i := range 5000 {
		noisy = append(noisy, "2026-12-03T16:10:00.0000000Z step output line "+strings.Repeat("x", i%400))
	}
	cases := []struct {
		name      string
		log       string
		want, not []string
	}{
		{
			name: "go test",
			log:  "=== RUN   TestExport\n    export_test.go:31: want header row\n--- FAIL: TestExport (0.00s)\nFAIL\tex/app\t0.01s\n##[error]Process completed with exit code 1.\n",
			want: []string{"export_test.go:31: want header row", "--- FAIL: TestExport", "##[error]Process completed"},
		},
		{
			name: "no error line keeps the end of the job",
			log:  "starting\nstep one\nstep two\n",
			want: []string{"last lines of the log:", "step two"},
			not:  []string{"before the first error"},
		},
		{
			name: "only the lines before the first error",
			log:  "build ok\nboom happened\n##[error]first\nafter the error\n##[error]second\n",
			want: []string{"boom happened", "##[error]first", "##[error]second"},
			not:  []string{"after the error"},
		},
		{name: "empty", log: ""},
		{
			// Review of #619: masking in the adapter covers every caller of CI, and a token is
			// masked before its line is cut.
			name: "a token in the log is masked",
			log:  strings.Repeat("y", 290) + " token ghp_" + strings.Repeat("a", 36) + "\nFAIL: x\n",
			want: []string{"FAIL: x"},
			not:  []string{"ghp_aaaa"},
		},
		{
			// Review of #619: a line longer than the reader's buffer once ended the scan.
			name: "a huge line does not hide the failure after it",
			log:  "start\n" + strings.Repeat("z", 3<<20) + "\n--- FAIL: TestAfter\n##[error]exit 1\n",
			want: []string{"--- FAIL: TestAfter", "##[error]exit 1"},
		},
		{
			name: "a long noisy log is bounded",
			log:  strings.Join(noisy, "\n") + "\nFAIL: the one that matters\n##[error]exit 1\n",
			want: []string{"FAIL: the one that matters"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := logExcerpt(strings.NewReader(tc.log))
			if err != nil {
				t.Fatal(err)
			}
			if tc.log == "" && got != "" {
				t.Fatalf("empty log gave %q", got)
			}
			checkExcerpt(t, got, tc.want, tc.not)
		})
	}
}

func FuzzLogExcerpt(f *testing.F) {
	f.Add("--- FAIL: TestX\n##[error]exit 1\n")
	f.Add("\x1b[31mFAILED\x1b[0m a.py::t\n")
	f.Fuzz(func(t *testing.T, log string) {
		got, err := logExcerpt(strings.NewReader(log))
		if err == nil && utf8.RuneCountInString(got) > maxLogText+1 {
			t.Fatalf("excerpt of %d runes", utf8.RuneCountInString(got))
		}
	})
}

func checkExcerpt(t *testing.T, got string, want, not []string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("lacks %q: %q", w, got)
		}
	}
	for _, n := range not {
		if strings.Contains(got, n) {
			t.Errorf("has %q: %q", n, got)
		}
	}
	if n := utf8.RuneCountInString(got); n > maxLogText+1 {
		t.Errorf("excerpt of %d runes", n)
	}
}
