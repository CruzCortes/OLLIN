// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Talk Area
//
// The few lines above the input where whoever drives OLLIN from outside
// talks to the person at the screen: what it says (/say), typed out a
// letter at a time, and a line for each command it ran.
//
//     ● Ran /destruction=quake,-21.93,-179.59 -mag=6.4
//
//     ┌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌┐
//     ╎ LARGEST   DEPTH    WHERE       ╎
//     ╎ M6.4      575 km   Fiji region ╎
//     └╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌┘
//     Too deep to do damage.▌
//
// It is a tail: at most MaxLines lines are shown, the newest at the
// bottom, older ones scrolling away. Messages queue: one starts typing
// when the one before it has finished, so several sent at once still
// read in order.
//
// The markdown understood, a line at a time:
//
//     # Heading           bold
//     - item   * item     a bullet
//     > aside             dim
//     | A | B |           a table: the first row is labels, the rest are
//     | 1 | 2 |           figures; drawn as a boxed readout
//     **bold**  `code`    inside any line
//
// Nothing else is interpreted; anything else is written as it is, and so
// is a ** or ` that is never closed.
//
// A chart (/chart, drawn by internal/ui/plot) is a page of its own: when
// its turn comes it takes the whole area, all MaxLines rows, and nothing
// shares the area with it or pushes it about. It stays until something is
// said after it or a later chart's turn comes; commands run meanwhile do
// not disturb it. MaxLines and plot.Height are separate constants that
// must stay equal for this to hold.

package feed

import (
	"strings"
	"time"
	"unicode"

	"github.com/CruzCortes/OLLIN/internal/chart"
	"github.com/CruzCortes/OLLIN/internal/ui/plot"
	"github.com/charmbracelet/lipgloss"
)

const (
	// MaxLines is the most lines the talk area ever takes.
	MaxLines = 10
	// MaxWidth is the widest it is ever drawn, columns.
	MaxWidth = 72

	// typeRate is how fast text is typed out, characters a second.
	typeRate = 90.0
	// readBase and readEach are how long a finished message is left to be
	// read before the next thing happens: a moment, plus a little for
	// every character, up to readMost.
	readBase = 500 * time.Millisecond
	readEach = 22 * time.Millisecond
	readMost = 3 * time.Second

	// chartHold is how long a finished chart is left to be looked at
	// before the next thing happens.
	chartHold = 2500 * time.Millisecond

	// keep is how many entries are remembered; more than ever fit.
	keep = 24
)

// look is how a character is drawn.
type look uint8

const (
	plain  look = iota // what is said: white
	strong             // **bold** and headings: white, bold
	code               // `code`: the theme's blue
	dim                // asides, commands, table labels: gray
	frame              // a readout's border: the panels' blue-gray
	ran                // the dot of a command that ran: green
	failed             // the dot of one that did not: red

	// A chart's marks. One series wears the theme's blue; several wear a
	// fixed order of colours checked to stay apart for colour-blind eyes
	// on a dark screen. Rose and fell are green and red by convention.
	// The change in a heading also carries an arrow and a bar below zero
	// also hangs down; a candle's rise or fall is told by colour alone.
	lead
	fill
	rose
	fell
	series1
	series2
	series3
	series4
	series5
	series6
)

// inkLook is what each of the painter's roles looks like here.
var inkLook = [...]look{
	plot.Text: plain, plot.Strong: strong, plot.Dim: dim,
	plot.Lead: lead, plot.Fill: fill, plot.Up: rose, plot.Down: fell,
	plot.S1: series1, plot.S2: series2, plot.S3: series3,
	plot.S4: series4, plot.S5: series5, plot.S6: series6,
}

// looks is the style each look is written in.
var looks = [...]lipgloss.Style{
	plain:  lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF")),
	strong: lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF")).Bold(true),
	code:   lipgloss.NewStyle().Foreground(lipgloss.Color("#7FE0FF")),
	dim:    lipgloss.NewStyle().Foreground(lipgloss.Color("#888888")),
	frame:  lipgloss.NewStyle().Foreground(lipgloss.Color("#6E8DA6")),
	ran:    lipgloss.NewStyle().Foreground(lipgloss.Color("#3DD68C")),
	failed: lipgloss.NewStyle().Foreground(lipgloss.Color("#E5484D")),

	lead:    lipgloss.NewStyle().Foreground(lipgloss.Color("#7FE0FF")),
	fill:    lipgloss.NewStyle().Foreground(lipgloss.Color("#255A70")),
	rose:    lipgloss.NewStyle().Foreground(lipgloss.Color("#3DD68C")),
	fell:    lipgloss.NewStyle().Foreground(lipgloss.Color("#E5484D")),
	series1: lipgloss.NewStyle().Foreground(lipgloss.Color("#338CED")),
	series2: lipgloss.NewStyle().Foreground(lipgloss.Color("#E76624")),
	series3: lipgloss.NewStyle().Foreground(lipgloss.Color("#00A888")),
	series4: lipgloss.NewStyle().Foreground(lipgloss.Color("#D28E05")),
	series5: lipgloss.NewStyle().Foreground(lipgloss.Color("#E24D8B")),
	series6: lipgloss.NewStyle().Foreground(lipgloss.Color("#9887EF")),
}

// cell is one character and how it looks.
type cell struct {
	r rune
	l look
}

// entry is one thing in the talk area.
type entry struct {
	text  string      // a message's markdown, or a command line
	said  bool        // true = a message (typed out); false = a command
	ok    bool        // commands: whether it ran
	start time.Time   // messages and charts: when it begins
	chart *chart.Spec // non-nil = a chart, not text

	// The message laid out for a width; remade when the width changes.
	width int
	lines [][]cell
	count int // characters in lines
}

// Feed is the talk area's content. The zero value is an empty talk area.
type Feed struct {
	entries []entry
}

// New creates an empty talk area.
func New() *Feed { return &Feed{} }

/**
 * Say - Adds a message, to be typed out
 *
 * It starts when everything ahead of it is done (see turn), or at once.
 *
 * @param text - The message; lines separated by "\n"
 * @param now - The present
 */
func (f *Feed) Say(text string, now time.Time) {
	f.add(entry{text: text, said: true, start: f.turn(now)})
}

/**
 * Chart - Adds a chart, to take the whole area when its turn comes
 * @param spec - The chart; one that chart.Parse returned
 * @param now - The present
 */
func (f *Feed) Chart(spec chart.Spec, now time.Time) {
	f.add(entry{chart: &spec, start: f.turn(now)})
}

// turn is when something added now may begin: at once, or when what is
// ahead of it is done, which is a message typed or a chart drawn and
// looked at. A message is not given its moment to be read first.
func (f *Feed) turn(now time.Time) time.Time {
	start := now
	for i := range f.entries {
		e := &f.entries[i]
		var end time.Time
		switch {
		case e.chart != nil:
			end = e.readBy()
		case e.said:
			end = e.typedBy()
		}
		if end.After(start) {
			start = end
		}
	}
	return start
}

/**
 * Ran - Adds the line for a command that was run from outside
 * @param command - The command as it was given ("/tp=mexico")
 * @param ok - False when OLLIN could not run it
 */
func (f *Feed) Ran(command string, ok bool) {
	f.add(entry{text: command, ok: ok})
}

// add appends an entry and forgets the oldest past what is kept.
func (f *Feed) add(e entry) {
	f.entries = append(f.entries, e)
	if over := len(f.entries) - keep; over > 0 {
		f.entries = append(f.entries[:0], f.entries[over:]...)
	}
}

// Clear empties the talk area.
func (f *Feed) Clear() { f.entries = f.entries[:0] }

// Empty reports whether there is nothing to show.
func (f *Feed) Empty() bool { return len(f.entries) == 0 }

// Typing reports whether a message is still being typed out or a chart
// drawn, or is waiting to be: frames must keep coming while it is.
func (f *Feed) Typing(now time.Time) bool {
	for i := range f.entries {
		if e := &f.entries[i]; (e.said || e.chart != nil) && now.Before(e.typedBy()) {
			return true
		}
	}
	return false
}

// Busy reports whether a message or a chart is still being typed or drawn,
// or has not yet had its moment to be read or looked at. Whoever plays
// things in order waits for this.
func (f *Feed) Busy(now time.Time) bool {
	for i := range f.entries {
		if e := &f.entries[i]; (e.said || e.chart != nil) && now.Before(e.readBy()) {
			return true
		}
	}
	return false
}

// size is how many characters a message types out, laid out at MaxWidth
// when it has not been drawn yet. The count moves a little with the width:
// a wrap drops the space it breaks at and indents a bullet's later lines.
func (e *entry) size() int {
	if e.lines == nil {
		e.layout(MaxWidth)
	}
	return e.count
}

// typedBy is when a message has been typed out in full, or a chart drawn.
func (e *entry) typedBy() time.Time {
	if e.chart != nil {
		return e.start.Add(time.Duration(e.chart.Seconds * float64(time.Second)))
	}
	return e.start.Add(time.Duration(float64(e.size()) / typeRate * float64(time.Second)))
}

// readBy is when an entry has also had its moment to be read: longer for a
// longer message, up to readMost, and the fixed chartHold for a chart.
func (e *entry) readBy() time.Time {
	if e.chart != nil {
		return e.typedBy().Add(chartHold)
	}
	read := readBase + time.Duration(e.size())*readEach
	if read > readMost {
		read = readMost
	}
	return e.typedBy().Add(read)
}

/**
 * Render - The talk area as it is at an instant
 *
 * A chart whose turn has come is returned alone, plot.Height rows of it.
 * Otherwise the result is the last MaxLines lines of the commands and of
 * the messages that have begun, a blank line setting each message apart.
 *
 * @param width - Columns available; anything over MaxWidth is not used
 * @param now - The present: decides how much of a message has been typed
 * @returns string - Styled lines joined by "\n", every line padded to the
 *                   same width; "" when there is nothing to show or width
 *                   is under 16
 */
func (f *Feed) Render(width int, now time.Time) string {
	if width > MaxWidth {
		width = MaxWidth
	}
	if width < 16 || len(f.entries) == 0 {
		return ""
	}

	// A chart whose turn has come is a page of its own. It holds the
	// whole area until something is said after it; from then on the area
	// carries what came after the chart.
	first := 0
	for i := len(f.entries) - 1; i >= 0; i-- {
		e := &f.entries[i]
		if e.chart == nil || now.Before(e.start) {
			continue
		}
		displaced := false
		for _, later := range f.entries[i+1:] {
			if later.said && !now.Before(later.start) {
				displaced = true
				break
			}
		}
		if !displaced {
			return f.renderChart(e, width, now)
		}
		first = i + 1
		break
	}

	var rows [][]cell
	gap := func() {
		if len(rows) > 0 && len(rows[len(rows)-1]) > 0 {
			rows = append(rows, nil)
		}
	}
	lastSaid := false
	for i := first; i < len(f.entries); i++ {
		e := &f.entries[i]
		if e.chart != nil {
			continue // waiting its turn
		}
		if !e.said {
			if lastSaid {
				gap()
			}
			rows = append(rows, commandLine(e, width))
			lastSaid = false
			continue
		}
		if now.Before(e.start) {
			continue // waiting its turn
		}
		if e.width != width || e.lines == nil {
			e.layout(width)
		}
		shown := int(now.Sub(e.start).Seconds() * typeRate)
		typing := shown < e.count
		gap()
		for _, line := range e.lines {
			if shown <= 0 && typing {
				break
			}
			if len(line) > shown && typing {
				// The line being typed: what there is of it, and the cursor.
				part := append(append([]cell(nil), line[:shown]...), cell{'▌', dim})
				rows = append(rows, part)
				shown = 0
				break
			}
			rows = append(rows, line)
			shown -= len(line)
		}
		lastSaid = true
	}
	for len(rows) > 0 && len(rows[len(rows)-1]) == 0 {
		rows = rows[:len(rows)-1]
	}
	if len(rows) == 0 {
		return ""
	}
	if len(rows) > MaxLines {
		rows = rows[len(rows)-MaxLines:]
		for len(rows) > 0 && len(rows[0]) == 0 {
			rows = rows[1:] // the cut must not leave a blank line on top
		}
	}

	var b strings.Builder
	for i, row := range rows {
		if i > 0 {
			b.WriteByte('\n')
		}
		writeRow(&b, row, width)
	}
	return b.String()
}

/**
 * renderChart - The area given over to one chart
 *
 * The chart's progress is the share of its seconds that have passed since
 * its start; a chart with no animation (zero seconds) is finished at once.
 *
 * @param e - The chart's entry; its turn has come
 * @param width - Columns to fill
 * @param now - The present
 * @returns string - plot.Height styled lines of width columns, joined by
 *                   "\n"
 */
func (f *Feed) renderChart(e *entry, width int, now time.Time) string {
	progress := 1.0
	if e.chart.Seconds > 0 {
		progress = now.Sub(e.start).Seconds() / e.chart.Seconds
	}
	var b strings.Builder
	row := make([]cell, 0, width)
	for y, line := range plot.Draw(*e.chart, width, progress) {
		if y > 0 {
			b.WriteByte('\n')
		}
		row = row[:0]
		for _, c := range line {
			row = append(row, cell{c.R, inkLook[c.Ink]})
		}
		writeRow(&b, row, width)
	}
	return b.String()
}

// writeRow writes one line, each run of cells that share a look styled
// together. A row over width is cut to it; a shorter one is padded.
func writeRow(b *strings.Builder, row []cell, width int) {
	if len(row) > width {
		row = row[:width]
	}
	for i := 0; i < len(row); {
		j := i
		for j < len(row) && row[j].l == row[i].l {
			j++
		}
		run := make([]rune, 0, j-i)
		for _, c := range row[i:j] {
			run = append(run, c.r)
		}
		b.WriteString(looks[row[i].l].Render(string(run)))
		i = j
	}
	b.WriteString(strings.Repeat(" ", width-len(row)))
}

// commandLine is "● Ran /command", or "● Failed /command" for one that
// did not run, cut to width with an ellipsis.
func commandLine(e *entry, width int) []cell {
	dot, word := ran, "Ran"
	if !e.ok {
		dot, word = failed, "Failed"
	}
	row := []cell{{'●', dot}, {' ', plain}}
	row = appendText(row, word, strong)
	row = appendText(row, " "+e.text, dim)
	if len(row) > width {
		row = append(row[:width-1], cell{'…', dim})
	}
	return row
}

// appendText adds text to a row, every character in one look.
func appendText(row []cell, s string, l look) []cell {
	for _, r := range s {
		row = append(row, cell{r, l})
	}
	return row
}

// ---------------------------------------------------------------------------
// Laying a message out
// ---------------------------------------------------------------------------

/**
 * layout - Turns the message's markdown into lines of cells
 *
 * Each line of the text is read by how it starts: a run of table rows
 * becomes one readout, "#" a heading, "- " or "* " a bullet, ">" an aside,
 * and anything else plain text. Lines are wrapped to width; only a readout
 * with too many columns can come out wider. Sets width, lines and count.
 *
 * @param width - Columns to wrap to
 */
func (e *entry) layout(width int) {
	e.width, e.lines, e.count = width, nil, 0
	src := strings.Split(e.text, "\n")
	for i := 0; i < len(src); i++ {
		line := strings.TrimRightFunc(src[i], unicode.IsSpace)
		trimmed := strings.TrimSpace(line)
		switch {
		case isTableRow(trimmed):
			j := i
			for j < len(src) && isTableRow(strings.TrimSpace(src[j])) {
				j++
			}
			e.lines = append(e.lines, readout(src[i:j], width)...)
			i = j - 1
		case trimmed == "":
			e.lines = append(e.lines, nil)
		case strings.HasPrefix(trimmed, "#"):
			head := strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
			e.lines = append(e.lines, wrap(inline(head, strong), width, 0)...)
		case strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* "):
			item := append([]cell{{'•', dim}, {' ', plain}}, inline(trimmed[2:], plain)...)
			e.lines = append(e.lines, wrap(item, width, 2)...)
		case strings.HasPrefix(trimmed, ">"):
			aside := strings.TrimSpace(trimmed[1:])
			e.lines = append(e.lines, wrap(inline(aside, dim), width, 0)...)
		default:
			e.lines = append(e.lines, wrap(inline(trimmed, plain), width, 0)...)
		}
	}
	for _, l := range e.lines {
		e.count += len(l)
	}
}

/**
 * inline - Reads **bold** and `code` out of one line of text
 *
 * A mark that is never closed is written as it is, with one exception:
 * where the line is bold already (a heading) every ** is dropped. Inside
 * code, ** is ordinary text. The end of `code` returns to the line's own
 * look, not to a bold that was open around it.
 *
 * @param s - The line, without its heading, bullet or aside mark
 * @param base - The look of the line outside any marks
 * @returns []cell - The characters, marks removed, each with its look
 */
func inline(s string, base look) []cell {
	var out []cell
	cur := base
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		switch {
		case rs[i] == '*' && i+1 < len(rs) && rs[i+1] == '*' && cur != code:
			if cur == strong && base != strong {
				cur = base
			} else if closes(rs[i+2:], "**") {
				cur = strong
			} else if base != strong {
				out = append(out, cell{'*', cur}, cell{'*', cur})
			}
			i++
		case rs[i] == '`':
			if cur == code {
				cur = base
			} else if closes(rs[i+1:], "`") {
				cur = code
			} else {
				out = append(out, cell{'`', cur})
			}
		default:
			out = append(out, cell{rs[i], cur})
		}
	}
	return out
}

// closes reports whether a mark opened here is closed later in the line;
// one that is not is written as it is.
func closes(rest []rune, mark string) bool {
	return strings.Contains(string(rest), mark)
}

/**
 * wrap - Breaks a line so that no piece is wider than width
 *
 * It breaks at the last space that fits and drops that space. A word too
 * long for a line is cut at the width.
 *
 * @param line - The line to break
 * @param width - The most cells in a piece
 * @param indent - Spaces put before every piece after the first
 * @returns [][]cell - The pieces, top to bottom; always at least one
 */
func wrap(line []cell, width, indent int) [][]cell {
	var out [][]cell
	for len(line) > width {
		at := -1
		for i := width; i > indent; i-- {
			if line[i].r == ' ' {
				at = i
				break
			}
		}
		rest := line[width:]
		head := line[:width]
		if at > 0 {
			head, rest = line[:at], line[at+1:]
		}
		out = append(out, head)
		next := make([]cell, 0, indent+len(rest))
		for i := 0; i < indent; i++ {
			next = append(next, cell{' ', plain})
		}
		line = append(next, rest...)
	}
	return append(out, line)
}

// isTableRow reports whether a line of markdown is a row of a table.
func isTableRow(s string) bool {
	return len(s) >= 2 && s[0] == '|' && strings.Count(s, "|") >= 2
}

/**
 * readout - Draws a table as a boxed readout: labels dim, figures bold
 *
 * The first row is the labels, written in capitals. A row of nothing but
 * dashes, colons and bars (a markdown rule) is left out wherever it is.
 * When the box is too wide, the widest columns are narrowed, down to
 * three characters, and their text cut with an ellipsis; a box that is
 * still too wide is cut at the right edge when it is written.
 *
 * @param src - The table's lines of markdown
 * @param width - Columns the box should fit
 * @returns [][]cell - The box, top edge to bottom edge; nil when the
 *                     lines hold no row
 */
func readout(src []string, width int) [][]cell {
	var table [][]string
	for _, line := range src {
		line = strings.Trim(strings.TrimSpace(line), "|")
		if strings.Trim(line, "-:| ") == "" {
			continue // the |---|---| rule under a markdown header
		}
		var row []string
		for _, c := range strings.Split(line, "|") {
			row = append(row, strings.TrimSpace(c))
		}
		table = append(table, row)
	}
	if len(table) == 0 {
		return nil
	}

	cols := 0
	for _, row := range table {
		if len(row) > cols {
			cols = len(row)
		}
	}
	wide := make([]int, cols)
	for r, row := range table {
		for c, v := range row {
			if r == 0 {
				v = strings.ToUpper(v)
				table[r][c] = v
			}
			if n := len([]rune(v)); n > wide[c] {
				wide[c] = n
			}
		}
	}
	// Inside the box: a space either side, three between columns.
	const between = 3
	inner := 2 + between*(cols-1)
	for _, w := range wide {
		inner += w
	}
	if most := width - 2; inner > most {
		// Too wide: take the excess from the widest columns.
		for inner > most {
			big := 0
			for c := range wide {
				if wide[c] > wide[big] {
					big = c
				}
			}
			if wide[big] <= 3 {
				break
			}
			wide[big]--
			inner--
		}
	}

	edge := func(left, right rune) []cell {
		row := []cell{{left, frame}}
		for i := 0; i < inner; i++ {
			row = append(row, cell{'╌', frame})
		}
		return append(row, cell{right, frame})
	}
	out := [][]cell{edge('┌', '┐')}
	for r, row := range table {
		l := strong
		if r == 0 {
			l = dim
		}
		line := []cell{{'╎', frame}, {' ', plain}}
		for c := 0; c < cols; c++ {
			v := ""
			if c < len(row) {
				v = row[c]
			}
			rs := []rune(v)
			if len(rs) > wide[c] {
				rs = append(rs[:wide[c]-1], '…')
			}
			line = appendText(line, string(rs), l)
			pad := wide[c] - len(rs)
			if c < cols-1 {
				pad += between
			}
			for i := 0; i < pad; i++ {
				line = append(line, cell{' ', plain})
			}
		}
		line = append(line, cell{' ', plain}, cell{'╎', frame})
		out = append(out, line)
	}
	return append(out, edge('└', '┘'))
}
