// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Overlay UI Panels
//
// Stateless render helpers for the floating UI: a tab-style location
// header, the Settings button, number-badged toggle buttons (1/2/3
// hotkeys), and a modal text panel. State lives in the parent model.

package components

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Shared palette.
const (
	colorPanel   = "#6E8DA6" // blue-grey borders / tab background
	colorWhite   = "#FFFFFF"
	colorText    = "#CCCCCC"
	colorDim     = "#888888" // grey: OFF / inactive
	colorOn      = "#7FE0FF" // theme blue: ON / active
	colorBadgeBg = "#CCCCCC"
	colorBadgeFg = "#000000"
)

/**
 * Header - Draws the bar across the top: where the view is centred
 *
 * A tab on the left names the place and a tab on the right gives the
 * coordinate. A blank row the width of the screen follows them.
 *
 * @param width - Terminal width
 * @param location - Place label ("Pacific Ocean", "Tokyo", "Brazil", ...)
 * @param coords - Formatted coordinate string ("17.2°N  90.0°W")
 * @returns string - The header, styled, three rows tall
 */
func Header(width int, location, coords string) string {
	tabStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(colorWhite)).
		Background(lipgloss.Color(colorPanel)).
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color(colorPanel)).
		BorderBottom(true).
		BorderLeft(true).
		BorderRight(true).
		Padding(0, 2)

	locTab := tabStyle.Render(location)
	coordTab := tabStyle.Render(coords)

	gap := width - lipgloss.Width(locTab) - lipgloss.Width(coordTab)
	if gap < 0 {
		gap = 0
	}

	row := lipgloss.JoinHorizontal(lipgloss.Top,
		locTab,
		lipgloss.NewStyle().Width(gap).Render(""),
		coordTab,
	)

	underline := lipgloss.NewStyle().
		Foreground(lipgloss.Color(colorPanel)).
		Render(lipgloss.NewStyle().Width(width).Render(""))

	return lipgloss.JoinVertical(lipgloss.Left, row, underline)
}

/**
 * Settings - Draws the Settings button
 *
 * Part of the right-side panel zone, so it highlights when it is the
 * selected item AND that zone is focused (see itemStyle).
 *
 * @param selected - This item is the current selection within the panel
 * @param focused - The right-side panel zone currently has focus
 * @returns string - The button, styled
 */
func Settings(selected, focused bool) string {
	border, textColor, bold := itemStyle(selected, focused)
	content := lipgloss.NewStyle().Foreground(lipgloss.Color(textColor)).Bold(bold).Render("Settings")
	return lipgloss.NewStyle().
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color(border)).
		Padding(0, 1).
		Render(content)
}

/**
 * Toggles - Draws the three toggle buttons: Traffic, Names and View
 *
 * They share the right-side panel zone with Settings; the selected one
 * highlights when the zone is focused. Each carries a number badge (its
 * 1/2/3 hotkey). They are stacked and aligned to the right.
 *
 * @param selectedIndex - Selection within the panel (0=Settings, 1/2/3=toggles)
 * @param focused - The right-side panel zone has focus
 * @param traffic, names - Toggle states
 * @param detail - Current render-detail label, the View button's value
 * @returns string - The three buttons, styled
 */
func Toggles(selectedIndex int, focused, traffic, names bool, detail string) string {
	return lipgloss.JoinVertical(lipgloss.Right,
		toggleButton("Traffic", onOff(traffic), "1", selectedIndex == 1, focused, traffic),
		toggleButton("Names", onOff(names), "2", selectedIndex == 2, focused, names),
		toggleButton("View", detail, "3", selectedIndex == 3, focused, true),
	)
}

/**
 * toggleButton - Draws one bordered button: label, value and number badge
 *
 * @param label - The toggle's name, in a column 8 cells wide
 * @param value - What it is set to, in a column 9 cells wide
 * @param number - The hotkey shown in the badge
 * @param selected, focused - As for itemStyle
 * @param active - Whether the value takes the ON colour or the dim one
 * @returns string - The button, styled
 */
func toggleButton(label, value, number string, selected, focused, active bool) string {
	border, labelColor, bold := itemStyle(selected, focused)

	badge := lipgloss.NewStyle().
		Foreground(lipgloss.Color(colorBadgeFg)).
		Background(lipgloss.Color(colorBadgeBg)).
		Render(" " + number + " ")

	valColor := colorDim
	if active {
		valColor = colorOn
	}

	labelCell := lipgloss.NewStyle().Foreground(lipgloss.Color(labelColor)).Bold(bold).Width(8).Render(label)
	valueCell := lipgloss.NewStyle().Foreground(lipgloss.Color(valColor)).Bold(true).Width(9).Render(value)
	content := labelCell + valueCell + " " + badge

	return lipgloss.NewStyle().
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color(border)).
		Padding(0, 1).
		Render(content)
}

/**
 * TextPanel - Draws the modal reference panel (/help, /help-tools output)
 *
 * Renders a bordered, titled box of plain lines, clipped to maxW/maxH with
 * a scroll window. It is never narrower than 24 columns of text nor
 * shorter than 3 rows of it (see TextPanelRows), whatever the bounds.
 * lines is treated as read-only (it is usually a cached slice shared
 * across opens; never mutate it here).
 *
 * @param title - Panel title, rendered bold white
 * @param lines - Content lines (pre-split, read-only)
 * @param maxW, maxH - Outer bounds the panel should fit inside
 * @param scroll - First visible content line (clamped internally)
 * @returns string - The panel, styled
 */
func TextPanel(title string, lines []string, maxW, maxH, scroll int) string {
	titleStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(colorWhite)).Bold(true)
	textStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(colorText))
	hintStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(colorDim))

	inner := len([]rune(title))
	for _, ln := range lines {
		if l := len([]rune(ln)); l > inner {
			inner = l
		}
	}
	if lim := maxW - 4; inner > lim { // border + padding
		inner = lim
	}
	if inner < 24 {
		inner = 24
	}

	rows := TextPanelRows(maxH)
	start := scroll
	if m := len(lines) - rows; start > m {
		start = m
	}
	if start < 0 {
		start = 0
	}
	end := start + rows
	if end > len(lines) {
		end = len(lines)
	}

	out := make([]string, 0, end-start+3)
	out = append(out, titleStyle.Render(padTo(title, inner)), "")
	for _, ln := range lines[start:end] {
		out = append(out, textStyle.Render(padTo(ln, inner)))
	}

	hint := "ESC: close"
	if start > 0 || end < len(lines) {
		hint = "↑/↓: scroll  •  " + hint
	}
	out = append(out, "", hintStyle.Render(padTo(hint, inner)))

	return lipgloss.NewStyle().
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color(colorPanel)).
		Padding(0, 1).
		Render(strings.Join(out, "\n"))
}

// TextPanelRows reports how many content lines fit in a panel of maxH total
// height (borders, title, spacers, hint deducted). The TUI uses it to clamp
// scrolling; TextPanel uses it to window the lines. Keep the two in sync by
// only ever computing it here.
func TextPanelRows(maxH int) int {
	rows := maxH - 6 // 2 border + title + blank + blank + hint
	if rows < 3 {
		rows = 3
	}
	return rows
}

// padTo clips a line to width runes and right-pads it with spaces, so every
// panel row renders at the same width.
func padTo(s string, width int) string {
	r := []rune(s)
	if len(r) > width {
		return string(r[:width])
	}
	return s + strings.Repeat(" ", width-len(r))
}

/**
 * itemStyle - The highlight rule every item of the panel shares
 *
 *	selected + focused → WHITE highlight (bold)
 *	selected, not focused → dim
 *	not selected → blue-grey border, light grey text
 *
 * @param selected - The item is the panel's current selection
 * @param focused - The panel zone has focus
 * @returns border - Border colour
 * @returns text - Text colour
 * @returns bold - Whether the text is bold
 */
func itemStyle(selected, focused bool) (border, text string, bold bool) {
	if !selected {
		return colorPanel, colorText, false
	}
	if focused {
		return colorWhite, colorWhite, true
	}
	return colorDim, colorDim, false
}

// onOff writes a toggle's state: "ON" or "OFF".
func onOff(b bool) string {
	if b {
		return "ON"
	}
	return "OFF"
}
