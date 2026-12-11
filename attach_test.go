package main

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

func TestAttachPastes(t *testing.T) {
	cases := []struct {
		picks []string
		want  []string
	}{
		{[]string{"/h/a.go"}, []string{" @/h/a.go "}},
		{[]string{"/h/shot.PNG", "/h/b.jpg"}, []string{"/h/shot.PNG /h/b.jpg"}},
		// Images come first, in a paste of their own, even when picked after other files.
		{[]string{"/h/a.go", "/h/shot.png", "/h/my notes.md"}, []string{"/h/shot.png", ` @/h/a.go @"/h/my notes.md" `}},
		{nil, nil},
	}
	for _, c := range cases {
		if got := attachPastes(c.picks); !reflect.DeepEqual(got, c.want) {
			t.Errorf("attachPastes(%q) = %q, want %q", c.picks, got, c.want)
		}
	}
}

func TestAttachSkips(t *testing.T) {
	got := attachSkips("/h", "/h/p/T-1-x", "/h/p/main", []string{"/h/p/T-1-x", "/h/p/T-2-y"})
	want := map[string]bool{"/h/p/T-1-x": true, "/h/p/main": true, "/h/p/T-2-y": true, "/h/go": true, "/h/snap": true, "/h/Android": true}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("attachSkips = %v, want %v", got, want)
	}
}

func TestWalkFiles(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	for _, f := range []string{"a.txt", "sub/b.md", ".hidden/c", "sub/node_modules/d.js", "other/e", "sub/.env"} {
		p := filepath.Join(dir, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out := make(chan string, 100)
	walkFiles(dir, map[string]bool{filepath.Join(dir, "other"): true}, out)
	close(out)
	var got []string
	for p := range out {
		got = append(got, p)
	}
	sort.Strings(got)
	// Hidden files are kept; hidden directories, junk and skipped directories aren't.
	want := []string{"~/a.txt", "~/sub/.env", "~/sub/b.md"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("walkFiles = %q, want %q", got, want)
	}
}
