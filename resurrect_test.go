package main

import "testing"

func TestMergeResurrect(t *testing.T) {
	const exe = "/bin/ctui"
	const ours = `"~/bin/ctui _exec" "~/bin/ctui tui"`
	for _, c := range []struct {
		cur, want string
		changed   bool
	}{
		{"", ours, true},
		{"ssh 'git log'", "ssh 'git log' " + ours, true},
		{"ssh " + ours, "ssh " + ours, false},
		{"false", "false", false},
		{":all:", ":all:", false},
	} {
		got, changed := mergeResurrect(c.cur, exe)
		if got != c.want || changed != c.changed {
			t.Errorf("mergeResurrect(%q) = %q, %v; want %q, %v", c.cur, got, changed, c.want, c.changed)
		}
	}
}

func TestPaneCmd(t *testing.T) {
	got := paneCmd("/bin/ctui", "_exec", "PROJ-1")
	want := []string{"sh", "-c", "trap : INT; /bin/ctui _exec PROJ-1; :"}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Errorf("paneCmd = %q, want %q", got, want)
	}
}
