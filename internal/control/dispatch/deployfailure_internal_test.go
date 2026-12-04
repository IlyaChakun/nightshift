package dispatch

import (
	"strings"
	"testing"
)

// The deploy output a task carries is masked before it is cut, so a key whose first line falls
// outside the excerpt is still hidden, and no escape or control code survives (review of #646).
func TestDeployLogMasksBeforeItCuts(t *testing.T) {
	t.Parallel()
	key := "-----BEGIN " + "RSA PRIVATE KEY-----\n" + strings.Repeat("MIIEowIBAAKCAQEAsecretbody0123456789abcdef\n", 45) + "-----END RSA PRIVATE KEY-----"
	raw := "\x1b]0;deploy title\x07step 1\r\x1b[31mred\x1b[0m \x1b(Bdone\n" + key + "\nhealthcheck failed"
	got := deployLog(raw)
	if strings.Contains(got, "secretbody") || strings.Contains(got, "END RSA PRIVATE KEY") {
		t.Fatalf("the key survived the excerpt: %q", got)
	}
	if strings.ContainsAny(got, "\x1b\r\x07") || strings.Contains(got, "deploy title") {
		t.Fatalf("an escape or control code survived: %q", got)
	}
	if !strings.HasSuffix(got, "healthcheck failed") {
		t.Fatalf("the end of the output is lost: %q", got)
	}
	if got := deployLog(strings.Repeat("é", 5000)); !strings.HasPrefix(got, "…") || len(got) > maxLogBytes+len("…") {
		t.Fatalf("a long log is not cut to the end: %d bytes", len(got))
	}
}
