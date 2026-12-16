package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
)

// Zed's settings.json is JSON with comments and trailing commas, and Zed
// starts a new one with a comment of its own. Reading it as JSON and writing
// it back would drop every comment, so helios edits its text instead: it
// sets or deletes one key and leaves every other byte as it was.

// jsoncMember is one "key": value of an object, by where it is in the text.
type jsoncMember struct {
	key              string
	keyStart         int // the key's opening quote
	valStart, valEnd int
	comma            int // the comma after the value, or -1
}

// jsoncSkip returns the first index at or after i that is neither space nor
// in a comment.
func jsoncSkip(b []byte, i int) int {
	for i < len(b) {
		switch {
		case b[i] == ' ' || b[i] == '\t' || b[i] == '\n' || b[i] == '\r':
			i++
		case bytes.HasPrefix(b[i:], []byte("//")):
			for i < len(b) && b[i] != '\n' {
				i++
			}
		case bytes.HasPrefix(b[i:], []byte("/*")):
			end := bytes.Index(b[i+2:], []byte("*/"))
			if end < 0 {
				return len(b)
			}
			i += end + 4
		default:
			return i
		}
	}
	return i
}

// jsoncString returns the index after the string that starts at i.
func jsoncString(b []byte, i int) (int, error) {
	for j := i + 1; j < len(b); j++ {
		switch b[j] {
		case '\\':
			j++
		case '"':
			return j + 1, nil
		}
	}
	return 0, errors.New(txtNotJSON)
}

// jsoncValue returns the index after the value that starts at i.
func jsoncValue(b []byte, i int) (int, error) {
	if i >= len(b) {
		return 0, errors.New(txtNotJSON)
	}
	switch b[i] {
	case '"':
		return jsoncString(b, i)
	case '{', '[':
		depth := 0
		for j := i; j < len(b); {
			switch c := b[j]; {
			case c == '"':
				end, err := jsoncString(b, j)
				if err != nil {
					return 0, err
				}
				j = end
				continue
			case c == '/':
				if next := jsoncSkip(b, j); next > j {
					j = next
					continue
				}
			case c == '{' || c == '[':
				depth++
			case c == '}' || c == ']':
				if depth--; depth == 0 {
					return j + 1, nil
				}
			}
			j++
		}
		return 0, errors.New(txtNotJSON)
	}
	j := i
	for j < len(b) && !strings.ContainsRune(",}] \t\r\n/", rune(b[j])) {
		j++
	}
	if j == i {
		return 0, errors.New(txtNotJSON)
	}
	return j, nil
}

// jsoncMembers lists the members of the object whose { is at open, and
// returns where its } is.
func jsoncMembers(b []byte, open int) (members []jsoncMember, closing int, err error) {
	if open >= len(b) || b[open] != '{' {
		return nil, 0, errors.New(txtUnknownShape)
	}
	i := jsoncSkip(b, open+1)
	for i < len(b) && b[i] != '}' {
		if b[i] != '"' {
			return nil, 0, errors.New(txtNotJSON)
		}
		m := jsoncMember{keyStart: i, comma: -1}
		keyEnd, err := jsoncString(b, i)
		if err != nil || json.Unmarshal(b[i:keyEnd], &m.key) != nil {
			return nil, 0, errors.New(txtNotJSON)
		}
		if i = jsoncSkip(b, keyEnd); i >= len(b) || b[i] != ':' {
			return nil, 0, errors.New(txtNotJSON)
		}
		m.valStart = jsoncSkip(b, i+1)
		if m.valEnd, err = jsoncValue(b, m.valStart); err != nil {
			return nil, 0, err
		}
		if i = jsoncSkip(b, m.valEnd); i < len(b) && b[i] == ',' {
			m.comma = i
			i = jsoncSkip(b, i+1)
		}
		members = append(members, m)
	}
	if i >= len(b) {
		return nil, 0, errors.New(txtNotJSON)
	}
	return members, i, nil
}

// jsoncFind walks path from the object at the start of the text. It returns
// the member at the end of path, if there is one, else the { of the deepest
// object on the path that exists and how many keys of path led to it.
func jsoncFind(b []byte, path []string) (m *jsoncMember, open, depth int, err error) {
	open = jsoncSkip(b, 0)
	for depth = 0; ; depth++ {
		members, _, err := jsoncMembers(b, open)
		if err != nil {
			return nil, 0, 0, err
		}
		var found *jsoncMember
		for i := range members {
			if members[i].key == path[depth] {
				found = &members[i]
			}
		}
		switch {
		case found == nil:
			return nil, open, depth, nil
		case depth == len(path)-1:
			return found, open, depth, nil
		case b[found.valStart] != '{':
			return nil, 0, 0, errors.New(txtUnknownShape)
		}
		open = found.valStart
	}
}

// jsoncSet returns the text with the value at path set to value, which is
// JSON. Objects on the path that are missing are added.
func jsoncSet(text []byte, path []string, value any) ([]byte, error) {
	if len(bytes.TrimSpace(text)) == 0 {
		text = []byte("{\n}\n")
	}
	m, open, depth, err := jsoncFind(text, path)
	if err != nil {
		return nil, err
	}
	if m != nil {
		v, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		return splice(text, m.valStart, m.valEnd, v), nil
	}
	// The keys of path that are missing, as one new member of the deepest object there is.
	for i := len(path) - 1; i > depth; i-- {
		value = map[string]any{path[i]: value}
	}
	members, closing, err := jsoncMembers(text, open)
	if err != nil {
		return nil, err
	}
	key, _ := json.Marshal(path[depth])
	// It goes first, laid out as the object is: on a line of its own, indented
	// as the member after it, or on the object's one line.
	first := closing
	if len(members) > 0 {
		first = members[0].keyStart
	}
	lead := text[open+1 : first]
	if nl := bytes.LastIndexByte(lead, '\n'); nl >= 0 || len(members) == 0 {
		indent := strings.Repeat("  ", depth+1)
		if len(members) > 0 {
			indent = string(lead[nl+1:])
			if strings.TrimLeft(indent, " \t") != "" {
				indent = strings.Repeat("  ", depth+1) // a comment is before the first member, on its line
			}
		}
		unit := "  "
		if strings.Contains(indent, "\t") {
			unit = "\t"
		}
		v, err := json.MarshalIndent(value, indent, unit)
		if err != nil {
			return nil, err
		}
		add := "\n" + indent + string(key) + ": " + string(v)
		switch {
		case len(members) > 0:
			add += ","
		case nl < 0:
			// An empty object on one line: the new member is all of it.
			return splice(text, open+1, closing, []byte(add+"\n"+strings.Repeat("  ", depth))), nil
		}
		return splice(text, open+1, open+1, []byte(add)), nil
	}
	v, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	space := lead[:len(lead)-len(bytes.TrimLeft(lead, " \t"))]
	add := string(space) + string(key) + ": " + string(v) + ","
	if len(space) == 0 {
		add += " "
	}
	return splice(text, open+1, open+1, []byte(add)), nil
}

// jsoncDelete returns the text without the member at path, and whether it
// was there.
func jsoncDelete(text []byte, path []string) ([]byte, bool, error) {
	if len(bytes.TrimSpace(text)) == 0 {
		return text, false, nil
	}
	m, open, _, err := jsoncFind(text, path)
	if err != nil || m == nil {
		return text, false, err
	}
	from, to := m.keyStart, m.valEnd
	if m.comma >= 0 {
		to = m.comma + 1
	} else if members, _, _ := jsoncMembers(text, open); len(members) > 1 {
		// The last member: the comma before it goes with it.
		if prev := members[len(members)-2]; prev.comma >= 0 {
			from = prev.comma
		}
	}
	// With its line, when nothing else is on it; else with the spaces after its comma.
	line, end := from, to
	for line > 0 && (text[line-1] == ' ' || text[line-1] == '\t') {
		line--
	}
	for end < len(text) && (text[end] == ' ' || text[end] == '\t') {
		end++
	}
	if line > 0 && text[line-1] == '\n' && end < len(text) && (text[end] == '\n' || text[end] == '\r') {
		from, to = line, end+bytes.IndexByte(text[end:], '\n')+1
	} else if m.comma >= 0 {
		to = end
	}
	return splice(text, from, to, nil), true, nil
}

func splice(b []byte, from, to int, with []byte) []byte {
	out := make([]byte, 0, len(b)-(to-from)+len(with))
	return append(append(append(out, b[:from]...), with...), b[to:]...)
}

// jsoncPlain returns the text as JSON: without comments, and without the
// comma that may follow an object's or array's last member.
func jsoncPlain(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); {
		switch c := b[i]; {
		case c == '"':
			end, err := jsoncString(b, i)
			if err != nil {
				return append(out, b[i:]...)
			}
			out = append(out, b[i:end]...)
			i = end
		case c == '/' && jsoncSkip(b, i) > i:
			i = jsoncSkip(b, i)
			out = append(out, ' ')
		case c == ',':
			if next := jsoncSkip(b, i+1); next < len(b) && (b[next] == '}' || b[next] == ']') {
				i++ // a trailing comma
				continue
			}
			out = append(out, c)
			i++
		default:
			out = append(out, c)
			i++
		}
	}
	return out
}
