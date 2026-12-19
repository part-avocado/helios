package sources

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Paseo (paseo.sh) runs coding agents and lets them message each other. It
// hands an agent a message from another agent, a child agent's notice, a
// schedule's prompt, or a change request's update as a prompt, each message
// followed by a marker that says what it is and how long it is:
//
//	text
//
//	<paseo-message kind="agent-message" message-id="…" length="4"/>
//
// A batch joins several such messages with blank lines; a person's message
// in a batch gets kind="user-message". Before Paseo 0.18.1, each message
// was instead wrapped in a <paseo-system> envelope.
var (
	paseoMarker = regexp.MustCompile(`^\n\n<paseo-message((?:\s+[a-z-]+="[^"<>]*")+)/>$`)
	paseoAttr   = regexp.MustCompile(`\s+([a-z-]+)="([^"<>]*)"`)
	paseoLegacy = regexp.MustCompile(`^<paseo-system(\s[^<>]*)?>\n`)
	paseoMine   = regexp.MustCompile(`<paseo-system\s[^<>]*\bkind="user-message"`)
)

// PaseoRelayed reports whether Paseo wrote a prompt for someone other than
// the person: all of it is messages Paseo marked, and none is the person's.
func PaseoRelayed(s string) bool {
	s = strings.TrimRight(s, " \t\r\n")
	if paseoLegacy.MatchString(s) {
		return strings.HasSuffix(s, "</paseo-system>") && !paseoMine.MatchString(s)
	}
	// Read the markers from the end, as Paseo does: each claims the length
	// of text before it, and the next one ends a blank line or two earlier.
	// Codex joins a batch's parts with nothing between them, so a marker
	// may also end right where the next message starts.
	found := false
	for s != "" {
		at := strings.LastIndex(s, "\n\n<paseo-message ")
		if at < 0 {
			return false
		}
		m := paseoMarker.FindStringSubmatch(s[at:])
		if m == nil {
			return false
		}
		attrs := map[string]string{}
		for _, a := range paseoAttr.FindAllStringSubmatch(m[1], -1) {
			attrs[a[1]] = a[2]
		}
		n, err := strconv.Atoi(attrs["length"])
		if err != nil || n < 0 || at < n || attrs["kind"] == "" || attrs["kind"] == "user-message" {
			return false
		}
		body := s[:at]
		// Paseo counts the body in UTF-16 units; for ASCII text that is bytes.
		start := len(body) - utf16Back(body, n)
		if start < 0 {
			return false
		}
		rest := body[:start]
		if rest != "" && !strings.HasSuffix(rest, "\n") && !strings.HasSuffix(rest, "/>") {
			return false
		}
		s, found = strings.TrimRight(rest, "\n"), true
	}
	return found
}

// utf16Back returns how many bytes at the end of s make up its last n UTF-16
// units, or more than len(s) if s is shorter.
func utf16Back(s string, n int) int {
	i := len(s)
	for n > 0 {
		if i == 0 {
			return len(s) + 1
		}
		r, size := utf8.DecodeLastRuneInString(s[:i])
		i -= size
		if r > 0xFFFF {
			n -= 2
		} else {
			n--
		}
	}
	return len(s) - i
}
