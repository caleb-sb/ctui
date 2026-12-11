package main

import (
	"bufio"
	"bytes"
	_ "embed"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/charlievieth/fastwalk"
	fzf "github.com/junegunn/fzf/src"
)

// `ctui attach TICKET` picks files from anywhere under ~ in fzf (compiled into ctui) and pastes
// them into the ticket's Claude input without sending. Images go in as bare paths, which Claude
// turns into [Image #N] attachments; other files go in as @refs.

//go:embed third_party/fzf/LICENSE
var fzfLicense string

// Directories skipped wherever they are, besides hidden ones.
var attachSkipNames = map[string]bool{".git": true, "node_modules": true, "target": true, "__pycache__": true, "build": true, "dist": true}

// Directories under ~ that are skipped.
var attachSkipHome = []string{"go", "snap", "Android"}

var imageExt = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true}

func runAttach(cfg Config, ticket string) error {
	t, err := cfg.NormalizeTicket(ticket)
	if err != nil {
		return err
	}
	m := newModel(cfg, true)
	m.selectTicket(t)
	r, ok := m.selected()
	if !ok || r.Ticket != t {
		return fmt.Errorf("no ticket %s", t)
	}
	if err := canPaste(r); err != nil {
		return err
	}
	first := cfg.MainDir()
	if r.WT != nil {
		first = r.WT.Path
	}
	var wts []string
	for _, wt := range m.wts {
		wts = append(wts, wt.Path)
	}
	picks, err := pickFiles(first, attachSkips(home(), first, cfg.MainDir(), wts))
	if err != nil || len(picks) == 0 {
		return err
	}
	// The picker may have been open a while: check again that Claude can take the paste.
	m.refresh(false)
	if r, ok = m.selected(); !ok || r.Ticket != t {
		return fmt.Errorf("no ticket %s", t)
	}
	if err := canPaste(r); err != nil {
		return err
	}
	for i, text := range attachPastes(picks) {
		if i > 0 {
			time.Sleep(300 * time.Millisecond) // let Claude take in the image paste first
		}
		if err := pasteText(r.Pane.ID, text); err != nil {
			return err
		}
	}
	if inTmux() {
		_, _ = tmux("display-message", fmt.Sprintf("attached %s to %s", plural(len(picks), "file"), t))
	}
	return nil
}

func canPaste(r row) error {
	switch {
	case !r.alive():
		return fmt.Errorf("%s has no running Claude", r.Ticket)
	case r.Status == dWaiting:
		return fmt.Errorf("%s is showing a prompt; answer it first", r.Ticket)
	}
	return nil
}

// attachSkips is the set of directories the walk of ~ leaves out: junk under ~, the ticket's own
// tree (it's walked first, on its own), and the other worktrees, which would repeat its files.
func attachSkips(home, first, main string, worktrees []string) map[string]bool {
	skip := map[string]bool{first: true, main: true}
	for _, d := range attachSkipHome {
		skip[filepath.Join(home, d)] = true
	}
	for _, wt := range worktrees {
		skip[wt] = true
	}
	return skip
}

// pickFiles runs fzf over the files in first, then the rest of ~, and returns the picks as
// absolute paths.
func pickFiles(first string, skip map[string]bool) ([]string, error) {
	in := make(chan string, 4096)
	go func() {
		walkFiles(first, nil, in)
		walkFiles(home(), skip, in)
		close(in)
	}()
	header := "tab select · enter attach · ctrl-/ preview · esc cancel"
	if fi, err := os.Stat(first); err == nil && fi.IsDir() {
		header += "\n" + tilde(first) + " listed first"
	}
	opts, err := fzf.ParseOptions(false, []string{
		"--multi", "--scheme=path", "--tiebreak=pathname,index", "--gutter= ",
		"--layout=reverse", "--border=rounded", "--border-label= attach ",
		"--prompt=› ", "--marker=+ ", "--pointer=▌",
		"--header=" + header,
		"--header-first",
		"--preview=" + shellQuote(selfPath()) + " _preview {}", "--preview-window=right,45%,border-left",
		"--bind=ctrl-/:toggle-preview",
		"--color=border:8,label:15,header:8,prompt:12,pointer:12,marker:10,hl:12,hl+:12,info:8",
	})
	if err != nil {
		return nil, err
	}
	opts.Input = in
	out := make(chan string, 64)
	opts.Output = out
	var picks []string
	done := make(chan struct{})
	go func() {
		for s := range out {
			picks = append(picks, untilde(s))
		}
		close(done)
	}()
	code, err := fzf.Run(opts)
	close(out)
	<-done
	switch code {
	case fzf.ExitOk:
		return picks, nil
	case fzf.ExitError:
		return nil, fmt.Errorf("fzf: %v", err)
	}
	return nil, nil // cancelled, or nothing matched
}

// walkFiles sends the files under root to out as ~ paths, leaving out hidden and junk
// directories and those in skip.
func walkFiles(root string, skip map[string]bool, out chan<- string) {
	conf := fastwalk.Config{Sort: fastwalk.SortFilesFirst}
	_ = fastwalk.Walk(&conf, root, func(path string, de fs.DirEntry, err error) error {
		if err != nil || path == root {
			return nil
		}
		if de.IsDir() {
			if name := de.Name(); name[0] == '.' || attachSkipNames[name] || skip[path] {
				return filepath.SkipDir
			}
			return nil
		}
		if de.Type().IsRegular() {
			out <- tilde(path)
		}
		return nil
	})
}

// attachPastes turns the picks into what's pasted into Claude, in order. Claude turns bare image
// paths into attachments only when the paste holds nothing else, so the images get a paste of
// their own and the @refs for the rest come after.
func attachPastes(picks []string) []string {
	var images, refs []string
	for _, p := range picks {
		switch {
		case imageExt[strings.ToLower(filepath.Ext(p))]:
			images = append(images, p)
		case strings.ContainsAny(p, " \t"):
			refs = append(refs, `@"`+p+`"`)
		default:
			refs = append(refs, "@"+p)
		}
	}
	var pastes []string
	if len(images) > 0 {
		pastes = append(pastes, strings.Join(images, " "))
	}
	if len(refs) > 0 {
		pastes = append(pastes, " "+strings.Join(refs, " ")+" ")
	}
	return pastes
}

func tilde(p string) string {
	h := home()
	if p == h {
		return "~"
	}
	if strings.HasPrefix(p, h+"/") {
		return "~" + p[len(h):]
	}
	return p
}

func untilde(p string) string { return expandHome(p) }

// runPreview is `ctui _preview PATH`, fzf's preview of a file: the head of a text file, or the
// size of an image.
func runPreview(path string) {
	path = untilde(path)
	fi, err := os.Stat(path)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("\x1b[2m%s · %s\x1b[0m\n\n", byteSize(fi.Size()), fi.ModTime().Format(time.DateTime))
	f, err := os.Open(path)
	if err != nil {
		fmt.Println(err)
		return
	}
	defer f.Close()
	if imageExt[strings.ToLower(filepath.Ext(path))] {
		if c, format, err := image.DecodeConfig(f); err == nil {
			fmt.Printf("%s image, %d × %d\n", format, c.Width, c.Height)
		} else {
			fmt.Println("image")
		}
		return
	}
	head := make([]byte, 8192)
	n, _ := f.Read(head)
	if bytes.IndexByte(head[:n], 0) >= 0 {
		fmt.Println("binary file")
		return
	}
	_, _ = f.Seek(0, 0)
	sc := bufio.NewScanner(f)
	for i := 0; i < 200 && sc.Scan(); i++ {
		fmt.Println(sc.Text())
	}
}

func byteSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
