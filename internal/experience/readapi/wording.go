package readapi

import (
	"regexp"
	"strconv"
	"strings"
)

// escalatedAsk is what the "Decision needed" card of an escalated task asks the owner.
const escalatedAsk = "It waits for your decision: continue with a fresh budget, send the spec back to Lead, or cancel."

// mergedAsk replaces it for a merged change whose release failed with nothing to roll back to.
const mergedAsk = "The change is merged and its release failed: production needs a fix by hand or a revert pull request."

// payloadStart finds where an event line turns from its kind into the raw payload.
var payloadStart = regexp.MustCompile(`^([a-z][a-z0-9_.]*) [{\[]`)

// sayingOf finds the first sentence-like field of a raw payload, even one cut short by the clip.
var sayingOf = regexp.MustCompile(`"(?:text|note|reason|why)":\s*"((?:[^"\\]|\\.)*)`)

// doorActor is an actor id of a person who used a door (source, colon, user id); no screen shows
// it. The bare door names stay: card text speaks of them as words.
var doorActor = regexp.MustCompile(`\bmcp-(?:remote|local):[\w-]+`)

// tidy words one timeline or activity line for a reader. It reports false for lines that only
// describe a worker's inner steps (setup, turns, checks) or the context handed to a job: they
// would repeat every job as noise. A line with a raw payload keeps its kind, in words, and loses
// the payload; a kind with a whole text (a spec, a reply) shows it on request instead.
func tidy(what string) (string, bool) {
	kind, _, _ := strings.Cut(what, " ")
	if strings.HasPrefix(kind, "worker.") || strings.HasPrefix(kind, "context.") {
		return "", false
	}
	if m := payloadStart.FindStringSubmatch(what); m != nil {
		words := strings.NewReplacer(".", " ", "_", " ").Replace(m[1])
		if q := sayingOf.FindStringSubmatch(what); q != nil && q[1] != "" {
			// The clip may have cut the string: unescape it when it is whole, else keep it as is.
			text := q[1]
			if u, err := strconv.Unquote(`"` + text + `"`); err == nil {
				text = u
			}
			return words + ": " + text, true
		}
		return words, true
	}
	return what, true
}

// noDoorIDs replaces an actor id of a door user by "owner (door)".
func noDoorIDs(text string) string {
	return doorActor.ReplaceAllString(text, "owner (door)")
}
