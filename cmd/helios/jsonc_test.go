package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestJsoncSetAndDelete(t *testing.T) {
	// As Zed writes a new settings file, with what people add to one.
	const file = `// Zed settings
//
// For information on how to configure Zed, see the Zed
// documentation: https://zed.dev/docs/configuring-zed
{
  "theme": "One Dark", // not "//" a comment: "a } in a string"
  /* a block
     comment */
  "log": { "project::lsp_store": "debug" },
  "tab_size": 2,
}
`
	next, err := jsoncSet([]byte(file), []string{"log", "client"}, "trace")
	if err != nil {
		t.Fatal(err)
	}
	next, err = jsoncSet(next, []string{"context_servers", "helios"}, map[string]any{"command": "/bin/helios", "args": []string{"zed"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, kept := range []string{"// Zed settings\n//\n", `"theme": "One Dark", // not "//" a comment: "a } in a string"`, "/* a block\n     comment */", `"tab_size": 2,`} {
		if !strings.Contains(string(next), kept) {
			t.Errorf("the edit lost %q:\n%s", kept, next)
		}
	}
	var got map[string]any
	if err := json.Unmarshal(jsoncPlain(next), &got); err != nil {
		t.Fatalf("the edited file is not JSON with comments: %v\n%s", err, next)
	}
	want := map[string]any{
		"theme": "One Dark", "tab_size": 2.0,
		"log":             map[string]any{"client": "trace", "project::lsp_store": "debug"},
		"context_servers": map[string]any{"helios": map[string]any{"command": "/bin/helios", "args": []any{"zed"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("settings = %v, want %v", got, want)
	}

	// Setting what is there replaces only its value.
	again, err := jsoncSet(next, []string{"log", "client"}, "warn")
	if err != nil || strings.Replace(string(next), `"client": "trace"`, `"client": "warn"`, 1) != string(again) {
		t.Errorf("replacing a value changed more than the value (%v):\n%s", err, again)
	}

	// Deleting both gives back the file, byte for byte.
	back, found, err := jsoncDelete(next, []string{"context_servers"})
	if err != nil || !found {
		t.Fatalf("delete: found=%v err=%v", found, err)
	}
	back, found, err = jsoncDelete(back, []string{"log", "client"})
	if err != nil || !found || string(back) != file {
		t.Errorf("after deleting what was added (found=%v, err=%v):\n%s\nwant:\n%s", found, err, back, file)
	}
	if same, found, _ := jsoncDelete(back, []string{"log", "client"}); found || string(same) != file {
		t.Error("deleting a key that isn't there changed the file")
	}
}

func TestJsoncSetShapes(t *testing.T) {
	for _, c := range []struct {
		name, file string
		path       []string
		want       map[string]any
	}{
		{"no file", "", []string{"log", "client"}, map[string]any{"log": map[string]any{"client": "trace"}}},
		{"an empty object", "{}", []string{"log", "client"}, map[string]any{"log": map[string]any{"client": "trace"}}},
		{"an empty object under the key", `{"log": {}, "a": 1}`, []string{"log", "client"}, map[string]any{"log": map[string]any{"client": "trace"}, "a": 1.0}},
		{"a comment where a member would be", "{\n  // nothing yet\n}", []string{"log", "client"}, map[string]any{"log": map[string]any{"client": "trace"}}},
		{"one line", `{"a": [1, {"b": "}"}], "log": {"x": "y",},}`, []string{"log", "client"}, map[string]any{"a": []any{1.0, map[string]any{"b": "}"}}, "log": map[string]any{"x": "y", "client": "trace"}}},
	} {
		next, err := jsoncSet([]byte(c.file), c.path, "trace")
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		var got map[string]any
		if err := json.Unmarshal(jsoncPlain(next), &got); err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v (%v), want %v, from:\n%s", c.name, got, err, c.want, next)
		}
	}
	// A new member is laid out as its object is, and a comment in an empty object stays.
	for file, want := range map[string]string{
		"{\n  // nothing yet\n}":       "{\n  \"a\": 1\n  // nothing yet\n}",
		`{ "b": 2 }`:                   `{ "a": 1, "b": 2 }`,
		`{"b": 2}`:                     `{"a": 1, "b": 2}`,
		"{\n\t\"b\": 2\n}":             "{\n\t\"a\": 1,\n\t\"b\": 2\n}",
		"{\n    // b\n    \"b\": 2\n}": "{\n    \"a\": 1,\n    // b\n    \"b\": 2\n}",
	} {
		if next, err := jsoncSet([]byte(file), []string{"a"}, 1); err != nil || string(next) != want {
			t.Errorf("%q with a member added (%v):\n%s\nwant:\n%s", file, err, next, want)
		}
	}
	// What helios can't edit safely is refused, not rewritten.
	for _, bad := range []string{`[1, 2]`, `{"log": "off"}`, `{"log": {`, `{"a" 1}`, `{"a": "unclosed}`} {
		if next, err := jsoncSet([]byte(bad), []string{"log", "client"}, "trace"); err == nil {
			t.Errorf("%s was edited to %s", bad, next)
		}
	}
}

func TestJsoncDeleteLast(t *testing.T) {
	// The last member takes the comma before it, so no comma is left dangling for a strict reader.
	next, found, err := jsoncDelete([]byte("{\n  \"a\": 1,\n  \"b\": {\"c\": 2}\n}\n"), []string{"b"})
	if err != nil || !found || string(next) != "{\n  \"a\": 1\n}\n" {
		t.Errorf("found=%v err=%v:\n%q", found, err, next)
	}
	next, found, err = jsoncDelete([]byte(`{"a": {"b": 1, "c": 2}}`), []string{"a", "b"})
	if err != nil || !found || string(next) != `{"a": {"c": 2}}` {
		t.Errorf("found=%v err=%v: %s", found, err, next)
	}
}
