//go:build !twins

package main

import "io"

// twinCommand is nil in the production build: it has no twin (ADR 0033).
func twinCommand() func(args []string, stdout, stderr io.Writer) int { return nil }
