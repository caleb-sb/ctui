package main

import (
	"os"
	"strings"
)

// tmux-resurrect saves the command running under each pane's process and, after a restart,
// types it back into the pane if it matches an entry in @resurrect-processes. ctui adds its own
// commands to that option on the running server (never to tmux.conf), so a restored `claude`
// session gets its dashboard and Claude windows back.

// paneCmd is the command for a ctui window, as separate arguments so tmux runs it without a shell.
// sh stays as the pane's process (the trailing `:` keeps it from exec-ing ctui), which makes ctui
// the child that resurrect records. `trap : INT` keeps sh alive through Ctrl-C; the child still
// gets the default handler.
func paneCmd(args ...string) []string {
	q := make([]string, len(args))
	for i, a := range args {
		q[i] = shellQuote(a)
	}
	return []string{"sh", "-c", "trap : INT; " + strings.Join(q, " ") + "; :"}
}

// registerResurrect adds ctui's commands to the server's @resurrect-processes, keeping what's there.
func registerResurrect(exe string) {
	out, _ := tmux("show-options", "-gqv", "@resurrect-processes")
	if v, ok := mergeResurrect(strings.TrimSpace(out), exe); ok {
		_, _ = tmux("set-option", "-g", "@resurrect-processes", v)
	}
}

// mergeResurrect returns the option value with ctui's entries added, and whether it changed.
// "false" (restore nothing) and ":all:" (restore everything) are left as they are.
func mergeResurrect(cur, exe string) (string, bool) {
	if cur == "false" || cur == ":all:" {
		return cur, false
	}
	v := cur
	for _, e := range []string{`"~` + exe + ` _exec"`, `"~` + exe + ` tui"`} {
		if !strings.Contains(v, e) {
			v = strings.TrimSpace(v + " " + e)
		}
	}
	return v, v != cur
}

// tagSelf sets a ctui pane option on the pane this process runs in, for panes that resurrect
// restored (it doesn't restore pane or window options).
func tagSelf(scope, name, value string) {
	if p := os.Getenv("TMUX_PANE"); p != "" {
		_, _ = tmux("set-option", scope, "-t", p, name, value)
	}
}
