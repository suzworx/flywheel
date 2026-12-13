package flywheel

import (
	"fmt"
	"strings"
)

// ShellPane names one pane of flywheel shell; its number is its key.
type ShellPane int

const (
	ShellWorkshops ShellPane = 1
	ShellUnits     ShellPane = 2
	ShellLog       ShellPane = 3
	ShellBrowser   ShellPane = 4
	ShellDesktop   ShellPane = 5
)

// ShellPanes lists the panes in key order.
var ShellPanes = []ShellPane{ShellWorkshops, ShellUnits, ShellLog, ShellBrowser, ShellDesktop}

// Title is the pane's name: Workshops, Units, Log, Browser, Desktop.
func (p ShellPane) Title() string {
	switch p {
	case ShellWorkshops:
		return "Workshops"
	case ShellUnits:
		return "Units"
	case ShellLog:
		return "Log"
	case ShellBrowser:
		return "Browser"
	case ShellDesktop:
		return "Desktop"
	}
	return ""
}

// ShellMode is the layout a terminal size gets.
type ShellMode int

const (
	ShellTooSmall ShellMode = iota // below ShellMinWidth x ShellMinHeight
	ShellStacked                   // width <= 84: one pane at a time, a tab strip
	ShellTwo                       // width 85..119: two columns
	ShellThree                     // width >= 120: three columns
)

const ShellMinWidth, ShellMinHeight = 40, 12

type shellRect struct{ X, Y, W, H int }

// ShellGeom is where every region of one frame goes.
type ShellGeom struct {
	Mode    ShellMode
	Header  shellRect               // row 0, full width
	Tabs    shellRect               // ShellStacked only: row 1, full width; zero otherwise
	Panes   map[ShellPane]shellRect // the panes shown, each drawn as a box
	Command shellRect               // row height-2, full width
	Hints   shellRect               // row height-1, full width
}

// ShellLayout places every region of a width x height terminal; the active
// pane outside 1..5 counts as ShellLog.
func ShellLayout(width, height int, active ShellPane) ShellGeom {
	if active < ShellWorkshops || active > ShellDesktop {
		active = ShellLog
	}
	if width < ShellMinWidth || height < ShellMinHeight {
		return ShellGeom{Mode: ShellTooSmall}
	}
	g := ShellGeom{
		Mode:    ShellThree,
		Header:  shellRect{0, 0, width, 1},
		Panes:   map[ShellPane]shellRect{},
		Command: shellRect{0, height - 2, width, 1},
		Hints:   shellRect{0, height - 1, width, 1},
	}
	bodyTop, bodyH := 1, height-3
	switch {
	case width <= 84:
		g.Mode = ShellStacked
	case width < 120:
		g.Mode = ShellTwo
	}
	switch g.Mode {
	case ShellStacked:
		bodyTop, bodyH = 2, height-4
		g.Tabs = shellRect{0, 1, width, 1}
		g.Panes[active] = shellRect{0, bodyTop, width, bodyH}
	case ShellTwo:
		leftW := width * 2 / 5
		rightW := width - leftW
		top := bodyH * 2 / 5
		g.Panes[ShellWorkshops] = shellRect{0, bodyTop, leftW, top}
		g.Panes[ShellUnits] = shellRect{0, bodyTop + top, leftW, bodyH - top}
		right := ShellLog
		if active == ShellBrowser || active == ShellDesktop {
			right = active
		}
		g.Panes[right] = shellRect{leftW, bodyTop, rightW, bodyH}
	case ShellThree:
		leftW := width * 3 / 10
		rightW := width * 3 / 10
		midW := width - leftW - rightW
		rightX := leftW + midW
		top := bodyH * 2 / 5
		g.Panes[ShellWorkshops] = shellRect{0, bodyTop, leftW, top}
		g.Panes[ShellUnits] = shellRect{0, bodyTop + top, leftW, bodyH - top}
		g.Panes[ShellLog] = shellRect{leftW, bodyTop, midW, bodyH}
		half := bodyH / 2
		g.Panes[ShellBrowser] = shellRect{rightX, bodyTop, rightW, half}
		g.Panes[ShellDesktop] = shellRect{rightX, bodyTop + half, rightW, bodyH - half}
	}
	return g
}

// ShellFrame is the text of every region of one frame.
type ShellFrame struct {
	Header  string
	Panes   map[ShellPane][]string // each pane's body lines, top first
	Command string
	Hints   string
	Active  ShellPane // the focused pane; ShellStacked shows only it
}

// shellCell is one character of a frame and the SGR style it is drawn in.
type shellCell struct {
	r     rune
	style string
}

// shellGrid is a frame drawn cell by cell before it becomes text.
type shellGrid [][]shellCell

// newShellGrid is a width x height grid of spaces.
func newShellGrid(width, height int) shellGrid {
	g := make(shellGrid, height)
	for y := range g {
		g[y] = make([]shellCell, width)
		for x := range g[y] {
			g[y][x] = shellCell{r: ' '}
		}
	}
	return g
}

// text draws s from (x, y), clipped at the grid's edges, in style.
func (g shellGrid) text(x, y int, s, style string) {
	if y < 0 || y >= len(g) {
		return
	}
	for _, r := range s {
		if x >= 0 && x < len(g[y]) {
			g[y][x] = shellCell{r: r, style: style}
		}
		x++
	}
}

// tabs draws the stacked mode's tab strip into r: the active pane as
// "[n Title]", the others " n Title ", or " n " when the full strip is
// longer than r.
func (g shellGrid) tabs(r shellRect, active ShellPane, skin Skin) {
	labels := func(short bool) []string {
		var out []string
		for _, p := range ShellPanes {
			switch {
			case p == active:
				out = append(out, fmt.Sprintf("[%d %s]", p, p.Title()))
			case short:
				out = append(out, fmt.Sprintf(" %d ", p))
			default:
				out = append(out, fmt.Sprintf(" %d %s ", p, p.Title()))
			}
		}
		return out
	}
	short := len(strings.Join(labels(false), " ")) > r.W
	x := r.X
	for i, label := range labels(short) {
		style := ""
		if ShellPane(i+1) == active {
			style = skin.Running
		}
		g.text(x, r.Y, label, style)
		x += len(label) + 1
	}
}

// shellBorder is the characters of one box: unfocused or focused.
type shellBorder struct{ tl, h, tr, v, bl, br rune }

var (
	shellPlain = shellBorder{'┌', '─', '┐', '│', '└', '┘'}
	shellHeavy = shellBorder{'┏', '━', '┓', '┃', '┗', '┛'}
)

// box draws pane p's box over r with its body lines inside. The top border
// reads "─[n] Title" from r.X+1, cut to fit between the corners; a focused
// box is heavy and drawn in skin.Running. A rect under 4 wide or 3 high is
// skipped.
func (g shellGrid) box(p ShellPane, r shellRect, focused bool, lines []string, skin Skin) {
	if r.W < 4 || r.H < 3 {
		return
	}
	b, style := shellPlain, ""
	if focused {
		b, style = shellHeavy, skin.Running
	}
	inner := r.W - 2
	label := []rune(cutRunes(string(b.h)+fmt.Sprintf("[%d] %s", p, p.Title()), inner))
	for len(label) < inner {
		label = append(label, b.h)
	}
	g.text(r.X, r.Y, string(b.tl)+string(label)+string(b.tr), style)
	bottom := string(b.bl) + strings.Repeat(string(b.h), inner) + string(b.br)
	g.text(r.X, r.Y+r.H-1, bottom, style)
	for y := r.Y + 1; y < r.Y+r.H-1; y++ {
		g.text(r.X, y, string(b.v), style)
		g.text(r.X+r.W-1, y, string(b.v), style)
	}
	for i, line := range lines {
		if i >= r.H-2 {
			break
		}
		g.text(r.X+1, r.Y+1+i, cutRunes(line, inner), "")
	}
}

// shellRow turns one row of cells into text, trailing spaces trimmed. With
// color, each run of one style is painted by skin.Paint, which resets at the
// run's end.
func shellRow(row []shellCell, color bool, skin Skin) string {
	end := len(row)
	for end > 0 && row[end-1].r == ' ' {
		end--
	}
	var b strings.Builder
	for i := 0; i < end; {
		j := i
		var run strings.Builder
		for ; j < end && row[j].style == row[i].style; j++ {
			run.WriteRune(row[j].r)
		}
		if color {
			b.WriteString(skin.Paint(row[i].style, run.String()))
		} else {
			b.WriteString(run.String())
		}
		i = j
	}
	return b.String()
}

// RenderShell draws f at width x height: exactly height lines joined by "\n"
// (no trailing newline), trailing spaces trimmed from every line; ShellTooSmall
// draws one line, "terminal too small: flywheel shell needs 40x12, this is WxH",
// cut to width (if width < 1 return ""). color false draws no escape sequence
// at all.
func RenderShell(f ShellFrame, width, height int, color bool, skin Skin) string {
	if width < 1 {
		return ""
	}
	if f.Active < ShellWorkshops || f.Active > ShellDesktop {
		f.Active = ShellLog
	}
	g := ShellLayout(width, height, f.Active)
	if g.Mode == ShellTooSmall {
		return cutRunes(fmt.Sprintf("terminal too small: flywheel shell needs %dx%d, this is %dx%d",
			ShellMinWidth, ShellMinHeight, width, height), width)
	}
	grid := newShellGrid(width, height)
	grid.text(0, 0, cutRunes(f.Header, width), skin.Header)
	if g.Mode == ShellStacked {
		grid.tabs(g.Tabs, f.Active, skin)
	}
	for _, p := range ShellPanes {
		r, ok := g.Panes[p]
		if ok {
			grid.box(p, r, p == f.Active, f.Panes[p], skin)
		}
	}
	grid.text(0, g.Command.Y, cutRunes(f.Command, width), "")
	grid.text(0, g.Hints.Y, cutRunes(f.Hints, width), skin.Crumb)
	lines := make([]string, len(grid))
	for y, row := range grid {
		lines[y] = shellRow(row, color, skin)
	}
	return strings.Join(lines, "\n")
}
