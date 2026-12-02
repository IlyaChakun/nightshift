package lessons_test

import (
	"errors"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/ilyachakun/nightshift/internal/knowledge/lessons"
)

const good = `id: slow-start
title: A slow start
symptom: The first job waits.
cause: The image is pulled.
fix: Pull it before.
notice: A first job that waits.
status: active
`

// T1 for K6: the card format, as a reviewed pull request must keep it.
func TestCardFormat(t *testing.T) {
	t.Parallel()
	if cards, err := lessons.Load(fstest.MapFS{"slow-start.yaml": {Data: []byte(good)}}); err != nil || len(cards) != 1 {
		t.Fatalf("a good card: %v %v", cards, err)
	}
	for name, c := range map[string]struct{ file, body string }{
		"missing fix":       {"slow-start.yaml", strings.Replace(good, "fix: Pull it before.\n", "", 1)},
		"unknown field":     {"slow-start.yaml", good + "tenant: example-solo\n"},
		"file and id":       {"other.yaml", good},
		"bad id":            {"Slow_Start.yaml", strings.Replace(good, "slow-start", "Slow_Start", 1)},
		"bad status":        {"slow-start.yaml", strings.Replace(good, "active", "draft", 1)},
		"names a repo":      {"slow-start.yaml", strings.Replace(good, "The image is pulled.", "The image of acme/shop is pulled.", 1)},
		"names a site":      {"slow-start.yaml", strings.Replace(good, "Pull it before.", "See https://example.test.", 1)},
		"over the word cap": {"slow-start.yaml", strings.Replace(good, "The first job waits.", strings.Repeat("word ", lessons.MaxWords), 1)},
	} {
		if _, err := lessons.Load(fstest.MapFS{c.file: {Data: []byte(c.body)}}); err == nil {
			t.Errorf("%s: accepted", name)
		} else if !errors.Is(err, lessons.ErrCard) && name != "unknown field" {
			t.Errorf("%s: %v is not ErrCard", name, err)
		}
	}
}

// The cards of this repository load, and none names a tenant of the test data or an owner.
func TestTheRepositoryCardsAreNeutral(t *testing.T) {
	t.Parallel()
	cards, err := lessons.Load(os.DirFS("../../../lessons"))
	if err != nil || len(cards) == 0 {
		t.Fatalf("cards %d, err %v", len(cards), err)
	}
	tenants, err := os.ReadDir("../../../testdata/tenants")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cards {
		text := strings.ToLower(c.Title + " " + c.Body())
		for _, tn := range tenants {
			if strings.Contains(text, tn.Name()) {
				t.Errorf("%s names tenant %s", c.ID, tn.Name())
			}
		}
		for _, word := range []string{"nightshift", "@"} {
			if strings.Contains(text, word) {
				t.Errorf("%s names %q", c.ID, word)
			}
		}
	}
}
