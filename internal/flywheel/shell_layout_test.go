package flywheel

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// shellAllPanes is every pane, in key order.
var shellAllPanes = []ShellPane{ShellWorkshops, ShellUnits, ShellLog, ShellBrowser, ShellDesktop}

// shellGoldenFrame is the one frame every golden is drawn from.
func shellGoldenFrame() ShellFrame {
	return ShellFrame{
		Header: "flywheel · demo · v0.86.0 · takt — · working 2 · landed 5 · $0.42 · browser off · desktop off",
		Panes: map[ShellPane][]string{
			ShellWorkshops: {"Planning   1  2m", "Build      2  4m", "QC         1  1m", "Delivery   0"},
			ShellUnits: {
				"shell-layout  building claude-haiku-5-5  3m",
				"shell-data    planned",
				"a-very-long-unit-name-that-must-be-cut-at-the-pane-edge  inspecting",
			},
			ShellLog: {
				"12:01 planned shell-layout",
				"12:02 dispatched shell-layout attempt 1",
				"12:05 finished shell-layout",
				"needs you: inspect shell-layout? [y]es [n]o [o]pen",
			},
			ShellBrowser: {"no browser session (flywheel browser open <url>)"},
			ShellDesktop: {"desktop bridge off"},
		},
		Command: ":",
		Hints:   "1-5 panes · tab focus · : command · / filter · ? keys · y/n/o answer · q quit",
		Active:  ShellLog,
	}
}

func TestShellLayoutModes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		w, h   int
		active ShellPane
		mode   ShellMode
		panes  []ShellPane
	}{
		{"too narrow", 39, 20, ShellLog, ShellTooSmall, nil},
		{"too short", 80, 11, ShellLog, ShellTooSmall, nil},
		{"smallest stacked", 40, 12, ShellLog, ShellStacked, []ShellPane{ShellLog}},
		{"widest stacked", 84, 24, ShellUnits, ShellStacked, []ShellPane{ShellUnits}},
		{"narrowest two", 85, 24, ShellLog, ShellTwo, []ShellPane{ShellWorkshops, ShellUnits, ShellLog}},
		{"two with browser", 119, 30, ShellBrowser, ShellTwo, []ShellPane{ShellWorkshops, ShellUnits, ShellBrowser}},
		{"two with desktop", 119, 30, ShellDesktop, ShellTwo, []ShellPane{ShellWorkshops, ShellUnits, ShellDesktop}},
		{"three", 120, 40, ShellLog, ShellThree, shellAllPanes},
		{"wide three", 200, 60, ShellDesktop, ShellThree, shellAllPanes},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			g := ShellLayout(tc.w, tc.h, tc.active)
			if g.Mode != tc.mode {
				t.Fatalf("ShellLayout(%d, %d) mode = %d, want %d", tc.w, tc.h, g.Mode, tc.mode)
			}
			var got []ShellPane
			for _, p := range ShellPanes {
				if _, ok := g.Panes[p]; ok {
					got = append(got, p)
				}
			}
			if !slices.Equal(got, tc.panes) {
				t.Errorf("ShellLayout(%d, %d, %d) panes = %v, want %v", tc.w, tc.h, tc.active, got, tc.panes)
			}
		})
	}
}

func TestShellLayoutTiles(t *testing.T) {
	t.Parallel()
	sizes := []struct {
		w, h   int
		active ShellPane
	}{
		{40, 12, ShellLog}, {84, 24, ShellLog}, {85, 24, ShellBrowser},
		{119, 30, ShellDesktop}, {120, 40, ShellLog}, {200, 60, ShellDesktop},
	}
	for _, tc := range sizes {
		t.Run(fmt.Sprintf("%dx%d", tc.w, tc.h), func(t *testing.T) {
			t.Parallel()
			g := ShellLayout(tc.w, tc.h, tc.active)
			owner := map[[2]int]string{} // the region each cell belongs to
			covered := map[[2]int]int{}  // how many panes cover each cell
			claim := func(name string, r shellRect, pane bool) {
				if r.X < 0 || r.Y < 0 || r.X+r.W > tc.w || r.Y+r.H > tc.h {
					t.Errorf("%s %+v lies outside %dx%d", name, r, tc.w, tc.h)
					return
				}
				for y := r.Y; y < r.Y+r.H; y++ {
					for x := r.X; x < r.X+r.W; x++ {
						c := [2]int{x, y}
						if prev, ok := owner[c]; ok {
							t.Errorf("%s overlaps %s at %d,%d", name, prev, x, y)
							return
						}
						owner[c] = name
						if pane {
							covered[c]++
						}
					}
				}
			}
			claim("header", g.Header, false)
			claim("tabs", g.Tabs, false)
			claim("command", g.Command, false)
			claim("hints", g.Hints, false)
			for _, p := range ShellPanes {
				if r, ok := g.Panes[p]; ok {
					claim(p.Title(), r, true)
				}
			}
			if g.Mode != ShellTwo && g.Mode != ShellThree {
				return
			}
			bodyTop, bodyH := 1, tc.h-3
			for y := bodyTop; y < bodyTop+bodyH; y++ {
				for x := 0; x < tc.w; x++ {
					if n := covered[[2]int{x, y}]; n != 1 {
						t.Fatalf("body cell %d,%d is covered by %d panes, want 1", x, y, n)
					}
				}
			}
		})
	}
}

func TestShellTooSmall(t *testing.T) {
	t.Parallel()
	want := cutRunes("terminal too small: flywheel shell needs 40x12, this is 30x10", 30)
	if got := RenderShell(shellGoldenFrame(), 30, 10, false, Skin{}); got != want {
		t.Errorf("RenderShell(30x10) = %q, want %q", got, want)
	}
	if got := RenderShell(shellGoldenFrame(), 0, 10, false, Skin{}); got != "" {
		t.Errorf("RenderShell at width 0 = %q, want empty", got)
	}
}

func TestShellGolden(t *testing.T) {
	t.Parallel()
	update := os.Getenv("FLYWHEEL_UPDATE_GOLDEN") == "1"
	for _, size := range [][2]int{{40, 20}, {80, 24}, {120, 40}, {200, 60}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			t.Parallel()
			w, h := size[0], size[1]
			got := RenderShell(shellGoldenFrame(), w, h, false, Skin{}) + "\n"
			path := filepath.Join("testdata", "shell", fmt.Sprintf("frame-%dx%d.golden", w, h))
			if update {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatalf("make %s: %v", filepath.Dir(path), err)
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatalf("write golden %s: %v", path, err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read golden %s: %v", path, err)
			}
			if strings.ReplaceAll(string(want), "\r\n", "\n") != got {
				t.Errorf("frame %dx%d differs from %s; got:\n%s", w, h, path, got)
			}
		})
	}
}

func TestShellColor(t *testing.T) {
	t.Parallel()
	skin, err := SkinFor("dark")
	if err != nil {
		t.Fatal(err)
	}
	if colored := RenderShell(shellGoldenFrame(), 120, 40, true, skin); !strings.Contains(colored, "\x1b[") {
		t.Error("color frame has no escape sequence")
	}
	if plain := RenderShell(shellGoldenFrame(), 120, 40, false, skin); strings.Contains(plain, "\x1b") {
		t.Error("plain frame has an escape sequence")
	}
}
