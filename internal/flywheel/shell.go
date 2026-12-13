package flywheel

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/suzworx/flywheel/internal/term"
)

// shellHost is the lookups ShellArgv resolves a shell with, injectable so
// tests cover the Windows logic on every OS (issue #471).
type shellHost struct {
	goos       string
	lookPath   func(string) (string, error)
	stat       func(string) (os.FileInfo, error)
	systemRoot string // %SystemRoot%, for isWSLBash
}

// realShellHost is this process's host.
func realShellHost() shellHost {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return shellHost{goos: runtime.GOOS, lookPath: exec.LookPath, stat: os.Stat, systemRoot: root}
}

// ShellArgv is the argv gates, worktree.setup and run --notify run command
// with: on Windows Git for Windows' bash, else a bash on PATH that is not the
// WSL launcher, else cmd /C; elsewhere bash on PATH, else sh -c.
func ShellArgv(command string) []string {
	return realShellHost().argv(command)
}

// argv is ShellArgv for host h.
func (h shellHost) argv(command string) []string {
	if h.goos == "windows" {
		if bash := h.gitBash(); bash != "" {
			return []string{bash, "-c", command}
		}
		if bash, err := h.lookPath("bash"); err == nil && !isWSLBash(bash, h.systemRoot) {
			return []string{bash, "-c", command}
		}
		return []string{"cmd", "/C", command}
	}
	if bash, err := h.lookPath("bash"); err == nil {
		return []string{bash, "-c", command}
	}
	return []string{"sh", "-c", command}
}

// gitBash returns Git for Windows' bash.exe next to the git.exe on PATH
// (git.exe lives in <Git>\cmd, <Git>\bin or <Git>\mingw64\bin), or "".
func (h shellHost) gitBash() string {
	git, err := h.lookPath("git")
	if err != nil || git == "" {
		return ""
	}
	dir := winDir(git)
	lower := strings.ToLower(dir)
	root := dir
	switch {
	case strings.HasSuffix(lower, `\mingw64\bin`):
		root = winDir(winDir(dir))
	case strings.HasSuffix(lower, `\cmd`), strings.HasSuffix(lower, `\bin`):
		root = winDir(dir)
	}
	for _, c := range []string{root + `\bin\bash.exe`, root + `\usr\bin\bash.exe`} {
		if fi, err := h.stat(c); err == nil && !fi.IsDir() {
			return c
		}
	}
	return ""
}

// wslOnPath returns the WSL launcher when it is PATH's first bash on a
// Windows host, with the shell ShellArgv picks instead; ok is false otherwise.
func (h shellHost) wslOnPath() (wsl, chosen string, ok bool) {
	if h.goos != "windows" {
		return "", "", false
	}
	bash, err := h.lookPath("bash")
	if err != nil || !isWSLBash(bash, h.systemRoot) {
		return "", "", false
	}
	argv := h.argv("")
	chosen = argv[0]
	if chosen == "cmd" {
		chosen = "cmd /C"
	}
	return bash, chosen, true
}

// isWSLBash reports whether the Windows path p is the WSL launcher:
// %SystemRoot%\System32\bash.exe, or any bash in System32, SysWOW64 or a
// WindowsApps directory. Matching is on the cleaned, case-insensitive path.
func isWSLBash(p, systemRoot string) bool {
	norm := func(s string) string {
		s = strings.ToLower(strings.ReplaceAll(s, "/", `\`))
		for strings.Contains(s, `\\`) {
			s = strings.ReplaceAll(s, `\\`, `\`)
		}
		return strings.TrimSuffix(s, `\`)
	}
	lp := norm(p)
	if systemRoot != "" && lp == norm(systemRoot)+`\system32\bash.exe` {
		return true
	}
	dir := winDir(lp)
	return strings.HasSuffix(dir, `\system32`) || strings.HasSuffix(dir, `\syswow64`) || strings.HasSuffix(dir, `\windowsapps`)
}

// winDir is the directory part of a Windows (or slash) path p.
func winDir(p string) string {
	if i := strings.LastIndexAny(p, `\/`); i >= 0 {
		return p[:i]
	}
	return ""
}

// Shell is flywheel shell's interactive state.
type Shell struct {
	Active  ShellPane       // the focused pane; NewShell starts on ShellLog
	Motion  bool            // false under reduced motion: no spinner
	Tick    int             // the live loop's tick count, for the spinner
	mode    string          // "", "command" or "filter"
	input   string          // what is typed after : or /
	filter  string          // the focused pane's filter, case-insensitive substring
	help    bool            // the key help replaces the focused pane's lines
	flash   string          // a one-off message on the command row
	skipped map[string]bool // needs answered n this session, by task
	quit    bool
	action  []string // a flywheel argv for the loop to run, taken by TakeAction
}

// shellHelp is the key help, one line per key; it replaces the focused pane's lines.
var shellHelp = []string{
	"1-5  focus a pane",
	"tab  next pane",
	":    command (q, 1-5, a pane name, help)",
	"/    filter the focused pane",
	"?    this help",
	"y n o  answer needs you: act, skip, open",
	"esc  clear",
	"q    quit",
}

// shellSpinnerFrames are the spinner's characters, indexed by Tick.
const shellSpinnerFrames = `|/-\`

// NewShell returns a shell on the Log pane with no filter, no help and no skipped needs. Motion
// is off until the caller turns it on.
func NewShell() *Shell {
	return &Shell{Active: ShellLog, skipped: map[string]bool{}}
}

// Update applies one key press; d is the data the frame shows, which the needs-you keys read.
// Keys with Alt set are ignored, and Ctrl-C quits in every mode.
func (s *Shell) Update(k term.Key, d ShellData) {
	if k.Alt {
		return
	}
	if k.Kind == term.KeyCtrlC {
		s.quit = true
		return
	}
	switch s.mode {
	case "command":
		s.updateCommand(k)
	case "filter":
		s.updateFilter(k)
	default:
		s.updateNormal(k, d)
	}
}

// editInput is the typing the prompts share: a rune appends and Backspace deletes. It reports
// whether k was one of those.
func (s *Shell) editInput(k term.Key) bool {
	switch k.Kind {
	case term.KeyRune:
		s.input += string(k.Rune)
	case term.KeyBackspace:
		if r := []rune(s.input); len(r) > 0 {
			s.input = string(r[:len(r)-1])
		}
	default:
		return false
	}
	return true
}

// leave ends command or filter mode with nothing typed; the filter stays as it is.
func (s *Shell) leave() {
	s.mode, s.input = "", ""
}

// updateCommand handles a key in command mode: Esc leaves, Enter runs the input and leaves.
func (s *Shell) updateCommand(k term.Key) {
	switch k.Kind {
	case term.KeyEsc:
		s.leave()
	case term.KeyEnter:
		input := strings.TrimSpace(s.input)
		s.leave()
		s.command(input)
	default:
		s.editInput(k)
	}
}

// command runs one typed command: quit, a pane, help, or nothing; any other input flashes.
func (s *Shell) command(input string) {
	name := strings.ToLower(input)
	switch {
	case name == "":
	case name == "q" || name == "quit":
		s.quit = true
	case name == "help":
		s.help = true
	default:
		if p, ok := shellPaneNamed(name); ok {
			s.focus(p)
			return
		}
		s.Flash(fmt.Sprintf(`unknown command "%s": try :help`, input))
	}
}

// shellPaneNamed is the pane a lowercase command names: its number or its title.
func shellPaneNamed(name string) (ShellPane, bool) {
	for _, p := range ShellPanes {
		if name == fmt.Sprint(int(p)) || name == strings.ToLower(p.Title()) {
			return p, true
		}
	}
	return 0, false
}

// focus shows pane p with no filter and no help, as the 1..5 keys and the commands do.
func (s *Shell) focus(p ShellPane) {
	s.Active, s.filter, s.help = p, "", false
}

// updateFilter handles a key in filter mode: the filter follows what is typed; Enter keeps it,
// Esc clears it.
func (s *Shell) updateFilter(k term.Key) {
	switch k.Kind {
	case term.KeyEnter:
		s.leave()
	case term.KeyEsc:
		s.filter = ""
		s.leave()
	default:
		if s.editInput(k) {
			s.filter = s.input
		}
	}
}

// updateNormal handles a key outside the prompts.
func (s *Shell) updateNormal(k term.Key, d ShellData) {
	switch {
	case k.Kind == term.KeyEsc:
		s.filter, s.help, s.flash = "", false, ""
	case k.Kind == term.KeyTab:
		s.focus(s.Active%5 + 1)
	case k.Kind != term.KeyRune:
	case k.Rune >= '1' && k.Rune <= '5':
		s.focus(ShellPane(k.Rune - '0'))
	case k.Rune == ':':
		s.mode, s.input = "command", ""
	case k.Rune == '/':
		s.mode, s.input, s.filter = "filter", "", ""
	case k.Rune == '?':
		s.help = !s.help
	case k.Rune == 'q':
		s.quit = true
	case k.Rune == 'y' || k.Rune == 'n' || k.Rune == 'o':
		s.answer(k.Rune, d)
	}
}

// answer is the needs-you keys: y acts on the first need, n skips it for this session, o
// opens its task in Log. Without a need each flashes that nothing needs you.
func (s *Shell) answer(key rune, d ShellData) {
	a, ok := s.need(d)
	if !ok {
		s.Flash("nothing needs you")
		return
	}
	switch key {
	case 'y':
		s.action = []string{"recover", "--apply"}
		s.Flash("running flywheel recover --apply (safe actions only)")
	case 'n':
		if s.skipped == nil {
			s.skipped = map[string]bool{}
		}
		s.skipped[a.Task] = true
		s.Flash("skipped " + a.Task)
	case 'o':
		s.focus(ShellLog)
		s.filter = a.Task
	}
}

// need is the first of d.Needs whose task is not skipped this session.
func (s *Shell) need(d ShellData) (Andon, bool) {
	for _, a := range d.Needs {
		if !s.skipped[a.Task] {
			return a, true
		}
	}
	return Andon{}, false
}

// Quit reports whether the shell is done.
func (s *Shell) Quit() bool { return s.quit }

// TakeAction returns the flywheel argv the loop should run, and clears it.
func (s *Shell) TakeAction() ([]string, bool) {
	a := s.action
	s.action = nil
	return a, a != nil
}

// Flash shows msg on the command row until Esc or the next flash.
func (s *Shell) Flash(msg string) { s.flash = msg }

// Frame lays the shell out at width x height: the header with the spinner, every pane's lines
// (the focused one filtered, or replaced by the key help; Log, Browser and Desktop keep the last
// lines that fit), the command row and the hints.
func (s *Shell) Frame(d ShellData, width, height int) ShellFrame {
	header := ShellHeader(d)
	if d.Working > 0 {
		header = s.spinner() + " " + header
	}
	f := ShellFrame{
		Header: header,
		Panes: map[ShellPane][]string{
			ShellWorkshops: ShellLinesWorkshops(d),
			ShellUnits:     ShellLinesUnits(d),
			ShellLog:       s.logLines(d),
			ShellBrowser:   ShellLinesBrowser(d),
			ShellDesktop:   ShellLinesDesktop(d),
		},
		Active: s.Active,
	}
	g := ShellLayout(width, height, s.Active)
	for _, p := range ShellPanes {
		lines := f.Panes[p]
		if p == s.Active {
			if s.help {
				f.Panes[p] = shellHelp
				continue
			}
			lines = shellFilter(lines, s.filter)
		}
		if r, ok := g.Panes[p]; ok && (p == ShellLog || p == ShellBrowser || p == ShellDesktop) {
			lines = shellLastLines(lines, r.H-2)
		}
		f.Panes[p] = lines
	}
	switch s.mode {
	case "command":
		f.Command = ":" + s.input
	case "filter":
		f.Command = "/" + s.input
	default:
		f.Command = s.flash
	}
	f.Hints = "1-5 panes · tab next · : command · / filter · ? keys · q quit"
	if _, ok := s.need(d); ok {
		f.Hints = strings.Replace(f.Hints, " · q quit", " · y/n/o answer · q quit", 1)
	}
	return f
}

// View is Frame drawn by RenderShell at width x height.
func (s *Shell) View(d ShellData, width, height int, color bool, skin Skin) string {
	return RenderShell(s.Frame(d, width, height), width, height, color, skin)
}

// spinner is the spinner's character now: "*" under reduced motion.
func (s *Shell) spinner() string {
	if !s.Motion {
		return "*"
	}
	i := s.Tick % len(shellSpinnerFrames)
	return shellSpinnerFrames[i : i+1]
}

// logLines is the Log pane: the ledger lines, then the needs-you line while a need is not skipped.
func (s *Shell) logLines(d ShellData) []string {
	out := append([]string{}, d.Log...)
	if a, ok := s.need(d); ok {
		out = append(out, shellNeedLine(a))
	}
	return out
}

// shellNeedLine is the needs-you line for a.
func shellNeedLine(a Andon) string {
	return fmt.Sprintf("needs you: %s is %s · y act · n skip · o open", a.Task, a.State)
}

// shellFilter keeps the lines containing filter, case-insensitively; an empty filter keeps all.
func shellFilter(lines []string, filter string) []string {
	if filter == "" {
		return lines
	}
	want := strings.ToLower(filter)
	var out []string
	for _, l := range lines {
		if strings.Contains(strings.ToLower(l), want) {
			out = append(out, l)
		}
	}
	return out
}

// shellLastLines keeps the last n lines; n below 1 keeps none.
func shellLastLines(lines []string, n int) []string {
	if n < 0 {
		n = 0
	}
	if len(lines) > n {
		return lines[len(lines)-n:]
	}
	return lines
}
