//go:build !twins

package main

import (
	"bytes"
	"strings"
	"testing"
)

// The production build has no twin command (ADR 0033).
func TestNoTwinWithoutTheTag(t *testing.T) {
	var stderr bytes.Buffer
	if code := run([]string{"twin", "github"}, &bytes.Buffer{}, &stderr); code != exitUsage || !strings.Contains(stderr.String(), "unknown command") {
		t.Fatalf("twin ran or was not refused as unknown: code %d, %q", code, stderr.String())
	}
}
