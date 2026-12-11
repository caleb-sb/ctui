# ctui

A tmux dashboard for running one Claude Code session per ticket against a git superrepo that uses worktrees.

```
╭─ ctui  ~/project ────────────────────────────────────────────────────────────────── ! 1  ● 1  ⠹ 1 ─╮
│ ▌ ! BUG    PROJ-5166  start › repro › [ verify ] › spec › tests › fix › checks › mr › demo › finish │
│   ● FEAT   PROJ-5175  … › tests › [ implement ◆ ] › checks › mr › demo › finish                     │
│   ⠹ REVIEW PROJ-5170  start › plan › [ review ] › finish                                            │
│   ·        PROJ-5160                                                                                │
╰─────────────────────────────────────────────────────────────────────────────────────────────────────╯
╭─ PROJ-5166-fix-rounding ────────────────────────────────────────────────────────────────────── BUG ─╮
│ Fix rounding on prorated invoices                                                                   │
│ repos    web-app                                                                                    │
│ worktree ~/project/PROJ-5166-fix-rounding                                                           │
╰─────────────────────────────────────────────────────────────────────────────────────────────────────╯
╭─ session ───────────────────────────────────────────────────────────────────────────────────────────╮
│ (live view of the selected session's screen)                                                        │
╰─────────────────────────────────────────────────────────────────────────────────────────────────────╯
 j/k move  ·  enter open  ·  n new  ·  i reply  ·  d review  ·  f finish  ·  x kill  ·  ? help
```

The top panel lists tickets with their status icon, work type and stage pipeline. The middle panel
shows the selected ticket's blurb, checked-out submodules and worktree. The bottom panel is its live screen.

Worktrees are expected to be named `<TICKET>-<slug>` (for example `PROJ-5166-fix-rounding`), with the
branch named the same. ctui takes the ticket from the front of the name. An exploration's worktree is
named exactly after the exploration (for example `login-mockups`).

The blurb is written by Claude: the default `start_prompt` asks it to run
`ctui blurb TICKET "<summary>"` after it reads the Jira ticket. ctui-launched sessions are allowed to
run it (and `ctui type` / `ctui stage`) without a permission prompt (the rule is in the generated `--settings` file).
You can also run `ctui blurb` yourself to change it.

## Work types and stages

Each kind of work (by default `bug`, `feat`, `review` and `explore`) has a colour and a list of stages, set in
`config.toml` under `[types.<name>]`. After reading the ticket, Claude picks one with
`ctui type TICKET bug`. That prints the stages and the type's `instructions` (for example, which skill
to use). Claude then runs `ctui stage TICKET <stage>` as it enters each stage.

- The pipeline shows finished stages dimmed, the current one `[ bracketed ]` and bold, and the rest dim grey.
- Reporting a later stage marks the ones in between as skipped (struck through). Reporting an earlier
  one goes back to it.
- `approve` is a stage where the work waits for your approval of the stage before it. It isn't shown as
  its own step: the approved stage shows a pulsing diamond, `[ implement ◆ ]`.
- After `/clear`, a resume or a compaction, the SessionStart hook reminds Claude of the type, the
  stages and where it is, so it keeps reporting.
- A worktree whose branch has `branch.<branch>.review = true` in the superrepo's git config shows as
  REVIEW even without a ctui session (with no pipeline, since its stage isn't known).

## Explorations

Not all work has a ticket or a fixed process. At `n`, type a name instead of a ticket, optionally
followed by what it's about: `login-mockups try a card layout for the login page`. Claude starts with
`explore_prompt`, which skips Jira and sets the type to `explore`. With no brief, it asks you.

`explore` has no stages: the row shows just the type (as `XPLR`, its `label`) and name, and the blurb Claude writes says what
it's about. `ctui stage` does nothing for it, so `finish_prompt` still works. Its instructions cover
the usual kinds of exploration (design mockups, experiments in the codebase, and docs and diagrams in
the `documentation/` Astro site) and tell Claude to make a worktree with `scripts/make-worktree --explore <name> [<submodule>...]`
before it changes files (no submodules for work only in the superrepo-root `documentation/`). A spike that has a ticket goes through the normal start, and Claude can pick
`explore` for it.

An exploration with no worktree drops off the list when Claude exits. Type its name at `n` again to
resume the conversation.

The pulse uses 24-bit colour. Inside tmux, ctui always sends it and tmux converts it for terminals that
can't show it. Tell tmux your terminal can, for example `set -ag terminal-overrides ",xterm-256color:RGB"`,
or the fade looks stepped.

## Reviewing diffs

`d` reviews the selected ticket's changes. If only one submodule in its worktree has changes (commits
or uncommitted files), `d` runs tuicr there straight away, and you're back on the dashboard when it
exits. Otherwise it opens the review picker over the dashboard. The picker lists the checked-out
submodules with their branch and how much has changed, with the changed ones first:

```
╭─ review  FEAT PROJ-5175 ─────────────────────────────────────╮
│ ▌ web-app      PROJ-5175-sso-login  2 commits                │
│   billing-api  PROJ-5175-sso-login  1 commit · 2 files dirty │
│   shared-lib   (detached)           no changes               │
│                                                              │
│ enter review · a approve · l open session · esc close        │
╰──────────────────────────────────────────────────────────────╯
```

- `enter` runs [tuicr](https://github.com/agavra/tuicr) in that submodule. Pick the commits to review
  in its selector, comment on lines or ranges, then press `y` to export. The comments go straight to the
  ticket's Claude session (wrapped in `review_prompt`) and are cleared in tuicr so they aren't sent twice.
- Quitting tuicr without exporting (`:q`) sends nothing and changes nothing. The comments stay in tuicr
  for next time.
- `a` sends `approve_prompt` ("Approved, carry on.") and is only available while the ticket is waiting
  for your approval (◆). It works on the dashboard too.
- `l` opens the session, if you'd rather write to Claude yourself.
- To copy code from tuicr without sending anything, select it in visual mode (`V`, then `j`/`k`) and
  press `y`: with a selection, `y` copies it to the clipboard instead of exporting.

Comments aren't sent while the session is showing a prompt or Claude isn't running; they stay in tuicr
and you can export them again later. The release binaries carry tuicr, so it needn't be installed. To use
another tuicr, set `tuicr_cmd`. Its own settings live in tuicr's config; `code_context = true` there puts the code each comment is about in the
export, which helps Claude.

## Attaching files

`ctui attach TICKET` (`prefix C-f` with the binding below) opens [fzf](https://github.com/junegunn/fzf)
in a popup over the ticket's Claude window. It searches every file under `~`, with the ticket's worktree
listed first. Pick files with `tab` and press `enter`: they're pasted into Claude's input without being sent,
so you can carry on typing. Images (png, jpg, gif, webp) become `[Image #N]` attachments; other files
go in as `@path` refs. `ctrl-/` toggles the preview and `esc` cancels.

The search leaves out hidden directories, `.git`, `node_modules`, `target`, `build`, `dist`, `__pycache__`,
`~/go`, `~/snap`, `~/Android`, and the other tickets' worktrees. fzf is compiled into ctui, so it needn't be installed.

## Install

Download the binary for your platform from the
[latest release](https://github.com/caleb-sb/ctui/releases/latest) and put it on `PATH`:

```sh
# macOS, Apple silicon
curl -fL -o ~/.local/bin/ctui https://github.com/caleb-sb/ctui/releases/latest/download/ctui-darwin-arm64
# Linux, x86-64
curl -fL -o ~/.local/bin/ctui https://github.com/caleb-sb/ctui/releases/latest/download/ctui-linux-amd64

chmod +x ~/.local/bin/ctui
mkdir -p ~/.config/ctui && curl -fL -o ~/.config/ctui/config.toml \
  https://raw.githubusercontent.com/caleb-sb/ctui/main/config.example.toml   # then edit root, ticket_prefix, prompts
```

The binaries aren't notarized. On macOS a file downloaded with `curl` runs as-is. If you download it
in a browser, clear the quarantine flag first: `xattr -d com.apple.quarantine ~/.local/bin/ctui`.

Requires tmux (3.2+) and Claude Code. To build from source (Go 1.27+):
`CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o ctui .`
That build uses `tuicr` from `PATH`. To carry tuicr like the releases do (macOS arm64 and Linux x86-64),
run `scripts/fetch-tuicr.sh` first and add `-tags bundle_tuicr`.

The release binaries include [tuicr](https://github.com/agavra/tuicr) 0.30.0, which is MIT licensed
(`third_party/tuicr/LICENSE`, or `ctui licenses`). It's unpacked to `~/.cache/ctui/` the first time you use it.
Every build includes [fzf](https://github.com/junegunn/fzf), also MIT licensed (`third_party/fzf/LICENSE`).

## Use

- `ctui` outside tmux creates or attaches the `claude` tmux session, with the dashboard in a `dash` window.
- `ctui --popup` runs once and quits after you open a session. It's meant for a tmux popup.
- `ctui review TICKET` runs the dashboard's `d` review for one ticket and quits when you're done. It's meant
  for a tmux popup over the ticket's Claude window, and puts the outcome (e.g. comments sent) on the status line.
- `ctui attach TICKET` picks files to paste into the ticket's Claude input (see above). It's meant for a tmux popup too.
- With tmux-resurrect, ctui adds its commands to `@resurrect-processes` on the running server (not your
  tmux.conf). When `ctui` is what starts tmux, a restore brings back the dashboard and resumes Claude in each
  ticket window.

Suggested `~/.tmux.conf` bindings:

```tmux
# prefix C-c: dashboard as a popup from anywhere
bind-key C-c display-popup -E -w 90% -h 85% "ctui --popup"
# prefix C-g: jump back to the dashboard window
bind-key C-g run-shell "tmux select-window -t '=claude:dash' && tmux switch-client -t '=claude'"
# prefix C-r: in a Claude window, review its ticket's diff in tuicr
bind-key C-r if-shell -F '#{@ctui_ticket}' \
  'display-popup -E -w 90% -h 90% "ctui review #{@ctui_ticket}"' \
  'display-message "not a ctui session"'
# prefix C-f: in a Claude window, pick files to attach
bind-key C-f if-shell -F '#{@ctui_ticket}' \
  'display-popup -E -w 90% -h 85% "ctui attach #{@ctui_ticket}"' \
  'display-message "not a ctui session"'
```

| key | action |
|---|---|
| `j`/`k`, `g`/`G` | move |
| `enter`/`l` | open the session. If Claude isn't running, it resumes the ticket's last conversation. |
| `n` | new session. Type `5170` or `PROJ-5170` and Claude starts in `main/` with `start_prompt`, or a name for an exploration. |
| `i` | send a reply without switching (blocked while a prompt is showing) |
| `d` | review the worktree's submodules in tuicr (see above) |
| `a` | approve the stage (only while the ticket is waiting for your approval, ◆) |
| `f` | send `finish_prompt` (Claude checks it's pushed, then runs `remove-worktree`) |
| `x` | kill the Claude window (keeps the worktree) |
| `r`, `?`, `q` | refresh, help, quit (`esc` also quits in popup mode) |

Quitting the dashboard (`q`, or closing its `dash` window) closes the Claude windows it opened. It asks first
if any of them is working or waiting. The conversations are kept: `enter` on a ticket resumes it. Quitting
`ctui --popup` closes nothing. Closing your terminal only detaches from tmux, so the windows keep running.

The list shows every worktree of the superrepo (except `main`) plus every running ctui session.

## How status works

ctui launches Claude with `--settings ~/.local/state/ctui/hooks.json`, which adds hooks that call
`ctui hook`. Your global `~/.claude/settings.json` isn't touched, and sessions you start by hand
aren't tracked. The hooks write `~/.local/state/ctui/tickets/<TICKET>.json`.

- **working**: `UserPromptSubmit`, `PreToolUse`, `PostToolUse`, `PreCompact`
- **waiting**: `PermissionRequest` (immediate), the `permission_prompt` notification (a few seconds later, as a fallback),
  and `AskUserQuestion` / `ExitPlanMode`
- **done**: `Stop` while you're not looking at that window. It becomes **idle** once you view the window.

No hook fires when you answer a permission prompt or press Esc to interrupt, so the dashboard also
checks the pane for Claude's `esc to interrupt` status text. If that text is showing, the session is
working. If it has been missing for 20s while the hooks still say working, the row shows **idle?**.

Each launch records the Claude session ID (and keeps it updated after `/clear`), so selecting a
worktree with no Claude running runs `claude --resume <id>`.

## Notes

- Tested with Claude Code 2.1.332 and tmux 3.8. The `PermissionRequest` hook needs a recent Claude
  Code, so update it if it's older.
- `<root>/main` must already be trusted by Claude. Otherwise the first launch sits on the
  folder-trust dialog and shows as "starting".
- If auto mode is on globally, most tool calls never ask for permission, so you'll see "waiting" less.
- A ticket appears only while it has a worktree or a running window. If Claude dies before
  the worktree is created, press `n` with the same ticket to start again.
