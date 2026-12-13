package flywheel

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/suzworx/flywheel/internal/term"
)

// ShellOptions configure RunShell.
type ShellOptions struct {
	Dir      string
	Interval time.Duration
	Now      func() time.Time
	Color    bool // NO_COLOR and a dumb terminal turn it off: the caller decides
	Motion   bool
}

// shellResult is how a background flywheel command ended.
type shellResult struct {
	out  string
	code int
}

// RunShell runs the live shell on a terminal until q or Ctrl-C, like RunTUI: raw mode on
// stdin, the alternate screen, hidden cursor, a key reader goroutine (term.NewReader), a
// ticker at Interval that refetches (ShellFetcher) and increments Tick, a redraw after every
// key and tick at term.Size(stdout) (80x24 when it fails), "\x1b[H" + frame with "\x1b[K" at
// each line end + "\x1b[J". An action taken after a key runs RunFlywheel(append(argv,
// "--dir", Dir)) in a goroutine; when it ends its first output line, or "exit <code>" when there
// is none, becomes the flash; one action at a time. The skin is the config's factory.skin as
// RunTUI reads it.
func RunShell(stdin, stdout *os.File, o ShellOptions) (err error) {
	if o.Interval <= 0 {
		return fmt.Errorf("interval must be positive, got %v", o.Interval)
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	fetch := ShellFetcher(o.Dir)
	d, err := fetch(o.Now())
	if err != nil {
		return err
	}
	restore, err := term.MakeRaw(stdin)
	if err != nil {
		return fmt.Errorf("raw mode on %s: %w", stdin.Name(), err)
	}
	defer func() {
		if rerr := restore(); rerr != nil && err == nil {
			err = fmt.Errorf("restore the terminal mode: %w", rerr)
		}
	}()

	// Enter alternate screen and hide cursor; leave both on the way out.
	if _, err := fmt.Fprint(stdout, "\x1b[?1049h\x1b[?25l"); err != nil {
		return fmt.Errorf("enter the alternate screen: %w", err)
	}
	defer func() {
		if _, werr := fmt.Fprint(stdout, "\x1b[?25h\x1b[?1049l"); werr != nil && err == nil {
			err = fmt.Errorf("leave the alternate screen: %w", werr)
		}
	}()

	// A signal from another process stops the loop so the defers run.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigs)
	stop := make(chan struct{})
	go func() {
		if _, ok := <-sigs; ok {
			close(stop)
		}
	}()

	keys := make(chan term.Key)
	go func() {
		r := term.NewReader(stdin, 0)
		defer close(keys)
		for {
			k, err := r.ReadKey()
			if err != nil {
				return
			}
			keys <- k
		}
	}()

	ticker := time.NewTicker(o.Interval)
	defer ticker.Stop()

	// The skin factory.skin names; an unreadable config keeps the default.
	skin := skins[DefaultSkin]
	if c, _, err := LoadConfig(o.Dir); err == nil {
		if s, err := SkinFor(c.FactorySkin()); err == nil {
			skin = s
		}
	}

	s := NewShell()
	s.Motion = o.Motion
	// refresh reads the ledger again; a failing read keeps the last data and says why.
	refresh := func() {
		nd, err := fetch(o.Now())
		if err != nil {
			s.Flash("refresh failed: " + err.Error())
			return
		}
		d = nd
	}

	// Buffered: one action runs at a time, so its end never blocks.
	acts := make(chan shellResult, 1)
	busy := false
	for {
		// Draw the frame in one write (no flicker): home, each line cleared to its end,
		// then everything below cleared.
		w, h, werr := term.Size(stdout)
		if werr != nil {
			w, h = 80, 24
		}
		var frame strings.Builder
		frame.WriteString("\x1b[H")
		frame.WriteString(strings.ReplaceAll(s.View(d, w, h, o.Color, skin), "\n", "\x1b[K\r\n"))
		frame.WriteString("\x1b[K\x1b[J")
		if _, err := io.WriteString(stdout, frame.String()); err != nil {
			return fmt.Errorf("draw the shell: %w", err)
		}

		select {
		case k, ok := <-keys:
			if !ok {
				return nil
			}
			s.Update(k, d)
			if s.Quit() {
				return nil
			}
			if argv, ok := s.TakeAction(); ok {
				if busy {
					s.Flash("wait: an action is still running")
					break
				}
				busy = true
				go func() {
					out, code := RunFlywheel(append(append([]string{}, argv...), "--dir", o.Dir))
					acts <- shellResult{out: out, code: code}
				}()
			}
		case <-ticker.C:
			s.Tick++
			refresh()
		case r := <-acts:
			busy = false
			s.Flash(shellDone(r.out, r.code))
			refresh()
		case <-stop:
			return nil
		}
	}
}

// shellDone is the flash a finished action leaves: its first output line, or "exit <code>"
// when it printed none.
func shellDone(out string, code int) string {
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return fmt.Sprintf("exit %d", code)
}

// ShellPlain is the plain report for screen readers and pipes: no boxes, no colour, one
// section per pane: the header line, then "Workshops:", "Units:", "Log:", "Browser:",
// "Desktop:" each followed by its lines indented two spaces (Log only its last 20 lines and
// the needs-you line), sections separated by a blank line, ending with "\n".
func ShellPlain(d ShellData) string {
	const logTail = 20
	log := d.Log
	if len(log) > logTail {
		log = log[len(log)-logTail:]
	}
	if len(d.Needs) > 0 {
		log = append(append([]string{}, log...), shellNeedLine(d.Needs[0]))
	}
	sections := []struct {
		title string
		lines []string
	}{
		{"Workshops", ShellLinesWorkshops(d)},
		{"Units", ShellLinesUnits(d)},
		{"Log", log},
		{"Browser", ShellLinesBrowser(d)},
		{"Desktop", ShellLinesDesktop(d)},
	}
	var b strings.Builder
	b.WriteString(ShellHeader(d) + "\n")
	for _, sec := range sections {
		b.WriteString("\n" + sec.title + ":\n")
		for _, line := range sec.lines {
			b.WriteString(strings.TrimRight("  "+line, " ") + "\n")
		}
	}
	return b.String()
}

// ShellFrames renders the shell headlessly for --frames, like TUIFrames: the first frame (Key
// "") then one after each token of keys (ParseKeySeq), from ShellFetch(dir, now), colour on,
// Motion off, actions dropped.
func ShellFrames(dir, keys string, width, height int, now time.Time) ([]Frame, error) {
	seq, err := ParseKeySeq(keys)
	if err != nil {
		return nil, err
	}
	d, err := ShellFetch(dir, now)
	if err != nil {
		return nil, err
	}
	s := NewShell()
	skin := skins[DefaultSkin]
	frames := []Frame{{Key: "", Frame: s.View(d, width, height, true, skin)}}
	for _, tok := range seq {
		for _, k := range tok.Keys {
			s.Update(k, d)
			s.TakeAction() // headless frames never run an action
		}
		frames = append(frames, Frame{Key: tok.Name, Frame: s.View(d, width, height, true, skin)})
	}
	return frames, nil
}
