package main

import (
	"bytes"
	"compress/gzip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestRepoStatus(t *testing.T) {
	dir := t.TempDir()
	up, sub := filepath.Join(dir, "up"), filepath.Join(dir, "sub")
	run := func(d string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", d, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.MkdirAll(up, 0o755); err != nil {
		t.Fatal(err)
	}
	run(up, "init", "-q", "-b", "main")
	run(up, "commit", "-q", "--allow-empty", "-m", "init")
	run(dir, "clone", "-q", up, sub)

	if got := repoStatus(sub).summary(); got != "no changes" {
		t.Errorf("fresh clone: %q", got)
	}
	run(sub, "checkout", "-q", "-b", "PROJ-1-x")
	run(sub, "commit", "-q", "--allow-empty", "-m", "a")
	run(sub, "commit", "-q", "--allow-empty", "-m", "b")
	if err := os.WriteFile(filepath.Join(sub, "f.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	ri := repoStatus(sub)
	if ri.Branch != "PROJ-1-x" || ri.Name != "sub" {
		t.Errorf("branch/name: %+v", ri)
	}
	if got := ri.summary(); got != "2 commits · 1 file dirty" {
		t.Errorf("summary: %q", got)
	}
}

func TestUnpackTuicr(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	zw.Write([]byte("#!/bin/sh\necho bundled\n"))
	zw.Close()
	old := bundledTuicr
	bundledTuicr = gz.Bytes()
	defer func() { bundledTuicr = old }()

	p, bundled, err := tuicrPath(Config{})
	if err != nil || !bundled {
		t.Fatalf("tuicrPath: %q %v %v", p, bundled, err)
	}
	out, err := exec.Command(p).Output()
	if err != nil || string(out) != "bundled\n" {
		t.Fatalf("running unpacked tuicr: %q %v", out, err)
	}
	if p2, _, _ := tuicrPath(Config{}); p2 != p {
		t.Errorf("second call unpacked to %q, want %q", p2, p)
	}
	if _, bundled, _ := tuicrPath(Config{TuicrCmd: "sh"}); bundled {
		t.Error("tuicr_cmd should win over the bundled copy")
	}
}

func TestSortRepos(t *testing.T) {
	repos := []repoInfo{{Name: "a"}, {Name: "b", Ahead: 1}, {Name: "c", Ahead: -1}, {Name: "d", Dirty: 2}}
	sortRepos(repos)
	var got []string
	for _, ri := range repos {
		got = append(got, ri.Name)
	}
	if want := "b d a c"; strings.Join(got, " ") != want {
		t.Errorf("order %v, want %s", got, want)
	}
	if n := len(changedRepos(repos)); n != 2 {
		t.Errorf("changed: %d, want 2", n)
	}
}

// With one changed submodule, d skips the picker, and you're back on the dashboard after tuicr.
// With two, it opens the picker, and you stay in it after tuicr.
func TestStartReviewSkipsPicker(t *testing.T) {
	dir := t.TempDir()
	run := func(d string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", d, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	for _, s := range []string{"api", "web"} {
		p := filepath.Join(dir, s)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		run(p, "init", "-q", "-b", "main")
		run(p, "commit", "-q", "--allow-empty", "-m", "init")
	}
	dirty := func(s string) {
		if err := os.WriteFile(filepath.Join(dir, s, "x"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dirty("api")

	m := &model{cfg: Config{Root: dir, TuicrCmd: "true"}}
	r := row{Ticket: "PROJ-1", WT: &Worktree{Ticket: "PROJ-1", Path: dir, Repos: []string{"web", "api"}}}
	if cmd := m.startReview(r); cmd == nil || m.mode != mNormal || !m.reviewDirect {
		t.Fatalf("one changed: cmd %v, mode %v, direct %v; want tuicr straight away", cmd != nil, m.mode, m.reviewDirect)
	}
	m.tuicrDone(tuicrDoneMsg{ticket: "PROJ-1", repo: m.repos[0]})
	if m.mode != mNormal {
		t.Errorf("after tuicr with the picker skipped: mode %v, want the dashboard", m.mode)
	}

	dirty("web")
	m = &model{cfg: Config{Root: dir, TuicrCmd: "true"}}
	m.rows = []row{r}
	if cmd := m.startReview(r); cmd != nil || m.mode != mReview {
		t.Fatalf("two changed: cmd %v, mode %v; want the picker", cmd != nil, m.mode)
	}
}

// `ctui review` quits when tuicr exits with the picker skipped, and when you close the picker,
// but not when tuicr exits back into the picker.
func TestReviewOnlyQuits(t *testing.T) {
	isQuit := func(cmd tea.Cmd) bool {
		if cmd == nil {
			return false
		}
		_, ok := cmd().(tea.QuitMsg)
		return ok
	}
	ri := repoInfo{Name: "api"}

	m := &model{cfg: Config{Root: t.TempDir()}, reviewOnly: true, reviewTicket: "PROJ-1", reviewDirect: true}
	if _, cmd := m.Update(tuicrDoneMsg{ticket: "PROJ-1", repo: ri}); !isQuit(cmd) {
		t.Error("tuicr exited with the picker skipped: want quit")
	}

	r := row{Ticket: "PROJ-1"}
	m = &model{cfg: Config{Root: t.TempDir()}, reviewOnly: true, reviewTicket: "PROJ-1", rows: []row{r}, mode: mReview}
	if _, cmd := m.Update(tuicrDoneMsg{ticket: "PROJ-1", repo: ri}); isQuit(cmd) {
		t.Error("tuicr exited back into the picker: want it kept open")
	}
	if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc}); !isQuit(cmd) {
		t.Error("esc in the picker: want quit")
	}
}
