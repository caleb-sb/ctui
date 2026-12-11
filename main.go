// ctui is a tmux dashboard for per-ticket Claude Code sessions.
package main

import (
	"fmt"
	"os"
	"strings"
)

const usage = `usage:
  ctui            open the dashboard (attaches the tmux session if you're outside tmux)
  ctui --popup    run the TUI once, e.g. from tmux display-popup; quits after you open a session
  ctui review TICKET       review the ticket's diff in tuicr (the dashboard's d), e.g. from a tmux popup
  ctui attach TICKET       pick files under ~ and paste them into the ticket's Claude input, e.g. from a tmux popup
  ctui blurb TICKET TEXT   set the one-line ticket summary shown on the dashboard
  ctui type TICKET TYPE    set the kind of work (e.g. bug, feat, review) and print its stages
  ctui stage TICKET STAGE  set the stage the work is at
  ctui hook       Claude Code hook handler (installed automatically through --settings)
  ctui licenses   print the licences of software bundled with ctui
`

func main() {
	arg := ""
	if len(os.Args) > 1 {
		arg = os.Args[1]
	}
	switch arg {
	case "hook":
		runHook()
		return
	case "blurb":
		os.Exit(runBlurb(os.Args[2:]))
	case "type":
		os.Exit(runType(os.Args[2:]))
	case "stage":
		os.Exit(runStage(os.Args[2:]))
	case "_exec":
		if len(os.Args) < 3 {
			os.Exit(2)
		}
		os.Exit(runExec(os.Args[2]))
	case "_preview":
		if len(os.Args) == 3 {
			runPreview(os.Args[2])
		}
		return
	case "licenses", "licences":
		fmt.Printf("ctui bundles tuicr %s (https://github.com/agavra/tuicr) in release builds.\n\n%s", tuicrVersion, tuicrLicense)
		fmt.Printf("\nctui includes fzf (https://github.com/junegunn/fzf).\n\n%s", fzfLicense)
		return
	case "-h", "--help", "help":
		fmt.Print(usage)
		return
	}

	cfg, err := loadConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, "ctui:", err)
		os.Exit(1)
	}
	switch arg {
	case "":
		if !inTmux() {
			err = runDashboard(cfg)
		} else {
			err = runTUI(cfg, false)
		}
	case "tui":
		// `ctui tui` runs in the dash window. Tag it, since resurrect may have restored it untagged.
		tagSelf("-w", "@ctui_dash", "1")
		if exe, err := os.Executable(); err == nil {
			registerResurrect(exe)
		}
		err = runTUI(cfg, false)
	case "--popup":
		err = runTUI(cfg, true)
	case "review", "attach":
		if len(os.Args) != 3 {
			fmt.Fprintf(os.Stderr, "usage: ctui %s TICKET\n", arg)
			os.Exit(2)
		}
		if arg == "review" {
			err = runReview(cfg, os.Args[2])
		} else {
			err = runAttach(cfg, os.Args[2])
		}
		if err != nil && inTmux() {
			// From a popup, stderr vanishes as it closes; the status line keeps it.
			_, _ = tmux("display-message", "ctui: "+err.Error())
		}
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "ctui:", err)
		os.Exit(1)
	}
}

func runBlurb(args []string) int {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: ctui blurb TICKET TEXT")
		return 2
	}
	cfg, _ := loadConfig()
	ticket, err := cfg.NormalizeTicket(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "ctui:", err)
		return 2
	}
	text := firstLine(strings.Join(args[1:], " "))
	if _, err := updateState(ticket, func(s *State) { s.Blurb = text }); err != nil {
		fmt.Fprintln(os.Stderr, "ctui:", err)
		return 1
	}
	fmt.Printf("blurb for %s set: %s\n", ticket, text)
	return 0
}
