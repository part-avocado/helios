package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestZedThreadFolders(t *testing.T) {
	// Written by Zed 1.32.0 after three turns with its own agent in /tmp/zedtest/proj.
	got, err := zedThreadFolders(filepath.Join("testdata", "zed-threads.db"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "/tmp/zedtest/proj"; len(got) != 1 || got["8eff2617-213c-4680-8df3-906db05f7390"] != want {
		t.Errorf("folders = %v, want the one thread in %s", got, want)
	}

	// Zed's schema with 512-byte pages, so 123 threads spread the index over
	// interior pages, and a 1500-character title overflows its page.
	got, err = zedThreadFolders(filepath.Join("testdata", "zed-threads-many.db"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"two-folders": "/work/beta", "long-title": "/work/long"}
	for i := 1; i <= 120; i++ {
		want[fmt.Sprintf("thread-%03d", i)] = fmt.Sprintf("/work/project-%d", i)
	}
	if len(got) != len(want) {
		t.Errorf("read %d threads with folders, want %d", len(got), len(want))
	}
	for id, folder := range want {
		if got[id] != folder {
			t.Errorf("thread %s is in %q, want %q", id, got[id], folder)
		}
	}
	if _, ok := got["no-folder"]; ok {
		t.Error("a thread with no folder got one")
	}
}

func TestZedThreadFoldersBroken(t *testing.T) {
	whole, err := os.ReadFile(filepath.Join("testdata", "zed-threads-many.db"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	// Cut short, and with every page after the first filled with 0xff: an
	// error or fewer threads, never a panic or a loop.
	cut := filepath.Join(dir, "cut.db")
	os.WriteFile(cut, whole[:len(whole)/2], 0o600)
	junk := append([]byte{}, whole...)
	for i := 512; i < len(junk); i++ {
		junk[i] = 0xff
	}
	filled := filepath.Join(dir, "junk.db")
	os.WriteFile(filled, junk, 0o600)
	notDB := filepath.Join(dir, "text.db")
	os.WriteFile(notDB, []byte("not a database"), 0o600)
	for _, path := range []string{cut, filled, notDB, filepath.Join(dir, "missing.db")} {
		if got, err := zedThreadFolders(path); err == nil && len(got) >= 123 {
			t.Errorf("%s: read %d threads from a broken file", filepath.Base(path), len(got))
		}
	}
}
