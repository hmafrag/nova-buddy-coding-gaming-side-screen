package main

import (
	"fmt"
	"math/rand"
	"strings"
	"time"
)

type extendedEntry struct {
	key              string
	aliases, replies []string
}

// Built once. No on-demand model, disk access, or network in the intent path.
var extendedExact = makeExtendedExact()
var extendedReplies = makeExtendedReplies()

func makeExtendedExact() map[string]string {
	out := map[string]string{}
	for _, e := range extendedEntries {
		for _, a := range e.aliases {
			out[normalizeCommand(a)] = e.key
		}
	}
	return out
}

func extendedPolite(s string) string {
	s = strings.TrimSpace(s)
	for _, p := range []string{"hey ", "please ", "could you ", "can you ", "would you ", "nova "} {
		s = strings.TrimPrefix(s, p)
	}
	for _, p := range []string{" please", " for me", " nova", " right now", " boss"} {
		s = strings.TrimSuffix(s, p)
	}
	return strings.TrimSpace(s)
}

func exactExtended(s string) string {
	if k := extendedExact[s]; k != "" {
		return k
	}
	return extendedExact[extendedPolite(s)]
}

// Match longer phrases with word boundaries, not arbitrary substrings or edit distances.
// A single ambiguous word is accepted only when it is the entire command.
func extendedCandidate(s string) string {
	padded := " " + s + " "
	best, score := "", 0
	conflict := false
	for _, e := range extendedEntries {
		if e.key == "hello" || e.key == "joke" {
			continue
		}
		for _, a := range e.aliases {
			a = normalizeCommand(a)
			n := len(strings.Fields(a))
			if n < 2 || !strings.Contains(padded, " "+a+" ") {
				continue
			}
			if n > score {
				best, score, conflict = e.key, n, false
			} else if n == score && best != e.key {
				conflict = true
			}
		}
	}
	if conflict {
		return ""
	}
	return best
}

func makeExtendedReplies() map[string][]string {
	out := map[string][]string{}
	for _, e := range extendedEntries {
		for _, r := range e.replies {
			variants := []string{r, "Well, boss. " + r, "You got it. " + r}
			switch e.key {
			case "comfort", "stress", "apology", "lose":
				variants = []string{r, "Hey, boss. " + r, "Listen, buddy. " + r}
			case "joke", "riddle", "funfact":
				variants = []string{r, "Ready? " + r, "Here goes. " + r}
			case "goodmorning", "goodnight", "welcome", "bye":
				variants = []string{r, "Hey, boss. " + r, "My friend. " + r}
			}
			for _, v := range variants {
				if _, err := validateSpeech(v); err == nil && len(strings.Fields(v)) <= 20 {
					out[e.key] = append(out[e.key], v)
				}
			}
		}
	}
	return out
}

// Listener-owned state: no concurrent access. Avoid repeating a base reply until all
// base replies for that intention have been used; then reshuffle. No persistent history.
type replySelector struct {
	remaining map[string][]int
	lastBase  map[string]int
}

func (r *replySelector) next(key string) string {
	var base []string
	for _, e := range extendedEntries {
		if e.key == key {
			base = e.replies
			break
		}
	}
	chosen := r.pick(key, base)
	if chosen == "" {
		return ""
	}
	candidates := []string{}
	for _, v := range extendedReplies[key] {
		if v == chosen || strings.HasSuffix(v, " "+chosen) {
			candidates = append(candidates, v)
		}
	}
	if len(candidates) == 0 {
		return chosen
	}
	return candidates[rand.Intn(len(candidates))]
}
func (r *replySelector) pick(key string, base []string) string {
	if len(base) == 0 {
		return ""
	}
	if r.remaining == nil {
		r.remaining = map[string][]int{}
		r.lastBase = map[string]int{}
	}
	p := r.remaining[key]
	if len(p) == 0 {
		p = rand.Perm(len(base))
		if last, ok := r.lastBase[key]; ok && len(p) > 1 && p[0] == last {
			p[0], p[1] = p[1], p[0]
		}
	}
	i := p[0]
	r.remaining[key] = p[1:]
	r.lastBase[key] = i
	return base[i]
}
func localTimeReply(key string, now time.Time) string {
	switch key {
	case "time":
		return fmt.Sprintf("It is %s.", now.Format("3:04 PM"))
	case "date":
		return fmt.Sprintf("Today is %s.", now.Format("Monday, January 2, 2006"))
	}
	return ""
}
