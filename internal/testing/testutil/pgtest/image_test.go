package pgtest

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestImageIsTheComposeImage: tests run on the Postgres that production runs, pgvector included.
func TestImageIsTheComposeImage(t *testing.T) {
	compose, err := os.ReadFile("../../../../deploy/docker-compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(compose), "image: "+Image+"\n") {
		t.Fatalf("deploy/docker-compose.yml does not run %s; keep pgtest.Image equal to its postgres image", Image)
	}
}

// TestImageTagNamesPgvectorAndDebian: a tag such as pg18 hides a pgvector major version or a new
// Debian (a new glibc, so another text order under existing indexes) behind a new digest (#697).
func TestImageTagNamesPgvectorAndDebian(t *testing.T) {
	if !regexp.MustCompile(`^pgvector/pgvector:\d+\.\d+\.\d+-pg\d+-[a-z]+@sha256:[0-9a-f]{64}$`).MatchString(Image) {
		t.Fatalf("%s: pin a tag of the form <pgvector version>-pg<major>-<debian release>", Image)
	}
}
