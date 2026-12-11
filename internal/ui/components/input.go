// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Command Input
//
// Multi-line command input with a custom block cursor, soft-wrapping,
// auto-grow height, and a "send" badge. Submits its text as a SendMsg.
//
// Also syntax-highlights slash commands anywhere in the text: each token
// running from a "/" at a word boundary to the next space renders in the
// command colour, and so does a flag ("-highlight") after one, while
// surrounding prose stays in the normal text colour (see commandRanges /
// styleSpan).

package components

import (
	"strings"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/rivo/uniseg"
)

// The input's colours.
const (
	inColorBorder    = "#6E8DA6"
	inColorText      = "#FFFFFF"
	inColorTextDim   = "#888888"
	inColorBadgeBg   = "#CCCCCC"
	inColorBadgeText = "#000000"
	inColorCursor    = "#FFFFFF"
	inColorCommand   = "#008CFF" // /command tokens
)

// MaxVisibleLines caps how tall the input box can grow.
const MaxVisibleLines = 6

// SendMsg is emitted when the user submits the input.
type SendMsg struct{ Text string }

// InputModel is a multi-line text input with a custom cursor.
type InputModel struct {
	textarea textarea.Model
	Width    int
	focused  bool
}

// NewInputModel creates the input, blank, at an outer width in columns.
func NewInputModel(width int) InputModel {
	ta := textarea.New()
	ta.ShowLineNumbers = false
	ta.CharLimit = 0
	ta.SetWidth(width - 16)
	ta.SetHeight(1)

	// The textarea only holds the text and the cursor's position: Render
	// draws both itself, so the built-in cursor is hidden.
	ta.Cursor.SetMode(cursor.CursorHide)

	ta.Focus()

	return InputModel{textarea: ta, Width: width, focused: true}
}

/**
 * Update - Handles one message for the input
 *
 * Enter submits: text that is not blank is cleared from the box and sent
 * as a SendMsg, and blank text is ignored. Ctrl+J inserts a newline.
 * Everything else goes to the textarea, after which the box is resized to
 * fit the text.
 *
 * @param msg - The message, normally a key press
 * @returns tea.Cmd - The command to run next, nil when there is none
 */
func (m *InputModel) Update(msg tea.Msg) tea.Cmd {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		if keyMsg.Type == tea.KeyCtrlJ {
			m.textarea.InsertString("\n")
			m.updateHeight()
			return nil
		}
		if keyMsg.Type == tea.KeyEnter {
			text := m.textarea.Value()
			if strings.TrimSpace(text) != "" {
				m.textarea.Reset()
				m.textarea.SetHeight(1)
				return func() tea.Msg { return SendMsg{Text: text} }
			}
			return nil
		}
	}

	var cmd tea.Cmd
	m.textarea, cmd = m.textarea.Update(msg)
	m.updateHeight()
	return cmd
}

// updateHeight grows the box to the lines the text takes once wrapped, up
// to MaxVisibleLines.
func (m *InputModel) updateHeight() {
	content := m.textarea.Value()
	taWidth := m.Width - 16
	if taWidth < 10 {
		taWidth = 10
	}

	visualLines := 0
	if content == "" {
		visualLines = 1
	} else {
		for _, line := range strings.Split(content, "\n") {
			visualLines += len(wrapLine(line, taWidth))
		}
	}

	if visualLines > MaxVisibleLines {
		visualLines = MaxVisibleLines
	}
	m.textarea.SetHeight(visualLines)
}

// Focus activates the input and returns the textarea focus command.
func (m *InputModel) Focus() tea.Cmd {
	m.focused = true
	return m.textarea.Focus()
}

// Blur deactivates the input.
func (m *InputModel) Blur() {
	m.focused = false
	m.textarea.Blur()
}

// IsFocused reports whether the input has focus.
func (m *InputModel) IsFocused() bool { return m.focused }

// GetValue returns the text typed so far.
func (m *InputModel) GetValue() string { return m.textarea.Value() }

// SetWidth updates the outer width.
func (m *InputModel) SetWidth(width int) {
	m.Width = width
	m.textarea.SetWidth(width - 16)
}

/**
 * wrapLine - Breaks one line of text into the rows it takes in the box
 *
 * Words and runs of spaces are kept whole and start a new row when they
 * do not fit. A word wider than a row is cut rune by rune, but only when
 * it starts a row. Every row but the last ends in two extra spaces, which
 * Render trims off again.
 *
 * @param line - One line of the text, with no newline in it
 * @param maxWidth - The row's width in cells; 80 when zero or less
 * @returns []string - The rows, at least one
 */
func wrapLine(line string, maxWidth int) []string {
	if maxWidth <= 0 {
		maxWidth = 80
	}
	if uniseg.StringWidth(line) <= maxWidth {
		return []string{line}
	}

	var wrapped []string
	var currentLine strings.Builder
	currentWidth := 0

	runes := []rune(line)
	i := 0
	for i < len(runes) {
		wordStart := i
		if runes[i] == ' ' {
			for i < len(runes) && runes[i] == ' ' {
				i++
			}
		} else {
			for i < len(runes) && runes[i] != ' ' {
				i++
			}
		}
		word := string(runes[wordStart:i])
		wordWidth := uniseg.StringWidth(word)

		if currentWidth+wordWidth <= maxWidth {
			currentLine.WriteString(word)
			currentWidth += wordWidth
		} else if currentWidth == 0 {
			for _, r := range word {
				rw := uniseg.StringWidth(string(r))
				if currentWidth+rw > maxWidth && currentWidth > 0 {
					wrapped = append(wrapped, currentLine.String())
					currentLine.Reset()
					currentWidth = 0
				}
				currentLine.WriteRune(r)
				currentWidth += rw
			}
		} else {
			wrapped = append(wrapped, currentLine.String())
			currentLine.Reset()
			currentLine.WriteString(word)
			currentWidth = wordWidth
		}
	}

	if currentLine.Len() > 0 {
		wrapped = append(wrapped, currentLine.String())
	}
	return wrapped
}

// cmdRange is one highlighted /command token as a half-open [start, end)
// range of rune offsets into the input content.
type cmdRange struct{ start, end int }

/**
 * commandRanges - Locates every slash-command token in the content
 *
 * Syntax highlighting for the input box. A command token starts with "/"
 * at a word boundary (the beginning of the input or just after whitespace)
 * and runs to the next whitespace. Tokens are found ANYWHERE in the text,
 * so both "/tp=mexico" and "show me /tp=mexico" highlight the command. An
 * argument with a space in it ("/tp=saudi arabia") is highlighted only as
 * far as the space.
 *
 * After a command, a flag ("-highlight": a word starting with "-" and a
 * letter) is highlighted as part of it, wherever it stands.
 *
 * Requiring a word boundary is what keeps ordinary prose clean: the slash
 * in "and/or" or "https://example.com" is mid-token, so it never triggers.
 *
 * Detection is purely syntactic: it deliberately does NOT consult the tool
 * registry, so the component stays UI-only and an unknown or half-typed
 * command highlights while you type it. command/parser.Parse dispatches
 * only a LEADING command; an inline one is a reference.
 *
 * @param content - Full input content
 * @returns []cmdRange - Sorted, disjoint ranges, nil when there are none
 */
func commandRanges(content string) []cmdRange {
	r := []rune(content)
	var out []cmdRange

	for i := 0; i < len(r); {
		boundary := i == 0 || isInputSpace(r[i-1])
		flag := len(out) > 0 && r[i] == '-' && i+1 < len(r) && isASCIILetter(r[i+1])
		if !boundary || (r[i] != '/' && !flag) {
			i++
			continue
		}
		j := i + 1
		for j < len(r) && !isInputSpace(r[j]) {
			j++
		}
		out = append(out, cmdRange{start: i, end: j})
		i = j
	}
	return out
}

// isASCIILetter matches what command/parser.IsFlag accepts after the "-".
func isASCIILetter(r rune) bool { return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') }

// isInputSpace reports whether a rune ends (or precedes) a command token.
func isInputSpace(r rune) bool { return r == ' ' || r == '\t' || r == '\n' }

// inCommand reports whether an absolute rune offset falls inside a command
// token. ranges are sorted and disjoint, so the scan stops early.
func inCommand(pos int, ranges []cmdRange) bool {
	for _, rg := range ranges {
		if pos < rg.start {
			return false
		}
		if pos < rg.end {
			return true
		}
	}
	return false
}

/**
 * styleSpan - Styles one run of text, colouring the command tokens in it
 *
 * Working in absolute offsets is what keeps highlighting correct after
 * tokens have been soft-wrapped across visual lines. Runs of like-styled
 * runes are batched into one Render call.
 *
 * @param text - The run to style
 * @param start - Rune offset of the run within the whole input
 * @param ranges - The command tokens (see commandRanges)
 * @param base - Style for ordinary text
 * @param cmd - Style for text inside a command token
 * @returns string - The run, styled
 */
func styleSpan(text string, start int, ranges []cmdRange, base, cmd lipgloss.Style) string {
	if text == "" {
		return ""
	}
	if len(ranges) == 0 {
		return base.Render(text)
	}

	r := []rune(text)
	var b strings.Builder
	for i := 0; i < len(r); {
		lit := inCommand(start+i, ranges)
		j := i + 1
		for j < len(r) && inCommand(start+j, ranges) == lit {
			j++
		}
		seg := string(r[i:j])
		if lit {
			b.WriteString(cmd.Render(seg))
		} else {
			b.WriteString(base.Render(seg))
		}
		i = j
	}
	return b.String()
}

/**
 * Render - Draws the input: border, text, cursor and send badge
 *
 * With focus, the text is wrapped here by wrapLine, so the cursor can be
 * drawn as a block where it really is and command tokens keep their
 * colour across a wrap; past MaxVisibleLines rows, the rows shown follow
 * the cursor. Without focus there is no cursor: the text is dimmed, or a
 * prompt stands in for it when there is none.
 *
 * @returns string - The box, styled, one line a row
 */
func (m InputModel) Render() string {
	content := m.textarea.Value()
	var displayText string
	taWidth := m.Width - 16
	if taWidth < 10 {
		taWidth = 10
	}

	textStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(inColorText))
	cmdStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(inColorCommand))
	cursorStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#000000")).
		Background(lipgloss.Color(inColorCursor)).
		Bold(true)

	cmdRanges := commandRanges(content)

	if m.focused {
		lineInfo := m.textarea.LineInfo()
		logicalLine := m.textarea.Line()
		charOffset := lineInfo.CharOffset

		if content == "" {
			displayText = cursorStyle.Render(" ")
		} else {
			logicalLines := strings.Split(content, "\n")
			var allVisualLines []string
			// visualStart[i] is the absolute rune offset of visual line i
			// within content, so styleSpan can locate the command token
			// even after soft-wrapping.
			var visualStart []int
			absLine := 0 // rune offset of the current logical line
			cursorVisualIdx := -1
			cursorPosInVisualLine := 0

			for i, line := range logicalLines {
				wrapped := wrapLine(line, taWidth)

				if i == logicalLine {
					totalChars := len([]rune(line))
					absPos := lineInfo.StartColumn + charOffset
					if absPos < 0 {
						absPos = 0
					}
					if absPos > totalChars {
						absPos = totalChars
					}

					charsConsumed := 0
					cursorFound := false
					for vi, wline := range wrapped {
						displayLine := wline
						lineLen := len([]rune(displayLine))

						if !cursorFound {
							if absPos < charsConsumed+lineLen {
								cursorVisualIdx = len(allVisualLines)
								cursorPosInVisualLine = absPos - charsConsumed
								cursorFound = true
							} else if absPos == charsConsumed+lineLen && vi < len(wrapped)-1 {
								cursorVisualIdx = len(allVisualLines)
								cursorPosInVisualLine = lineLen
								cursorFound = true
							} else if vi == len(wrapped)-1 {
								cursorVisualIdx = len(allVisualLines)
								cursorPosInVisualLine = absPos - charsConsumed
								cursorFound = true
							}
						}

						if cursorFound && cursorVisualIdx == len(allVisualLines) {
							if cursorPosInVisualLine < 0 {
								cursorPosInVisualLine = 0
							}
							if cursorPosInVisualLine > lineLen {
								cursorPosInVisualLine = lineLen
							}
						}

						visualStart = append(visualStart, absLine+charsConsumed)
						allVisualLines = append(allVisualLines, displayLine)
						charsConsumed += lineLen
					}
				} else {
					consumed := 0
					for _, wline := range wrapped {
						visualStart = append(visualStart, absLine+consumed)
						allVisualLines = append(allVisualLines, wline)
						consumed += len([]rune(wline))
					}
				}

				absLine += len([]rune(line)) + 1 // +1 for the newline
			}

			var resultLines []string
			for vi, vline := range allVisualLines {
				start := visualStart[vi]
				if vi == cursorVisualIdx {
					runes := []rune(vline)
					if cursorPosInVisualLine >= len(runes) {
						resultLines = append(resultLines,
							styleSpan(vline, start, cmdRanges, textStyle, cmdStyle)+cursorStyle.Render(" "))
					} else {
						before := string(runes[:cursorPosInVisualLine])
						cursorChar := string(runes[cursorPosInVisualLine])
						after := string(runes[cursorPosInVisualLine+1:])
						// The cursor cell keeps its inverted block style; the
						// text on either side follows the command highlight.
						resultLines = append(resultLines,
							styleSpan(before, start, cmdRanges, textStyle, cmdStyle)+
								cursorStyle.Render(cursorChar)+
								styleSpan(after, start+cursorPosInVisualLine+1, cmdRanges, textStyle, cmdStyle))
					}
				} else {
					resultLines = append(resultLines, styleSpan(vline, start, cmdRanges, textStyle, cmdStyle))
				}
			}

			if len(resultLines) > MaxVisibleLines {
				start := 0
				if cursorVisualIdx >= MaxVisibleLines {
					start = cursorVisualIdx - MaxVisibleLines + 1
				}
				resultLines = resultLines[start : start+MaxVisibleLines]
			}

			displayText = strings.Join(resultLines, "\n")
		}
	} else {
		dimStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(inColorTextDim))
		if content == "" {
			displayText = dimStyle.Render("Type a message...")
		} else {
			// Unfocused text dims, but commands stay recognisable.
			displayText = styleSpan(content, 0, cmdRanges, dimStyle, cmdStyle)
		}
	}

	sendBtn := lipgloss.NewStyle().
		Foreground(lipgloss.Color(inColorBadgeText)).
		Background(lipgloss.Color(inColorBadgeBg)).
		Padding(0, 1).
		Render("send")

	taStyled := lipgloss.NewStyle().Width(taWidth).Render(displayText)
	inner := lipgloss.JoinHorizontal(lipgloss.Top, taStyled, "  ", sendBtn)

	borderColor := inColorBorder
	if m.focused {
		borderColor = inColorText
	}

	return lipgloss.NewStyle().
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color(borderColor)).
		Padding(0, 1).
		Render(inner)
}

// RenderWithHints renders the box with a hint line below it.
func (m InputModel) RenderWithHints(hints []string) string {
	box := m.Render()
	hintsText := lipgloss.NewStyle().
		Foreground(lipgloss.Color(inColorBorder)).
		Render(strings.Join(hints, " • "))
	return lipgloss.JoinVertical(lipgloss.Left, box, hintsText)
}
