// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Entry Point
//
// OLLIN renders the world as a rotating ASCII globe you can explore in
// your terminal. This main wires up and runs the Bubble Tea program; all
// behaviour lives in internal/tui.
//
// On a terminal, OLLIN draws the screen itself (internal/ui/screen): Bubble
// Tea's renderer redraws whole lines, OLLIN's screen sends only the cells
// that changed, which is what keeps the night side's thousands of lights
// from flooding the terminal. Bubble Tea still does everything else (raw
// mode, keys, the window size, timers), so it is given the terminal with
// its output muted (see muted below) rather than no terminal at all. When
// output is not a terminal the stock renderer is used.
//
// Three ways to run it:
//
//   ollin [-listen]          the app. With -listen it also takes commands
//                           from outside, through a socket only this user
//                           can reach (see internal/remote).
//   ollin send <command>...  gives each command to an OLLIN running with
//                           -listen and prints its answers. This is how an
//                           AI agent in another terminal drives the globe:
//                             ollin send "/look"
//                             ollin send "/world=faults,on" "/tp=japan"
//   ollin play <command>...  the same, one at a time: each waits until the
//                           one before it has finished.

package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/CruzCortes/OLLIN/internal/remote"
	"github.com/CruzCortes/OLLIN/internal/tui"
	"github.com/CruzCortes/OLLIN/internal/ui/screen"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/term"
)

// usage is what -h prints, and what a command line OLLIN cannot read gets.
const usage = `usage:
  ollin                    run OLLIN
  ollin -listen            run OLLIN and take commands from "ollin send"
  ollin send <command>...  give commands to an OLLIN running with -listen
                          and print its answers, e.g.  ollin send "/look"
  ollin play <command>...  the same, one at a time: each waits until the
                          one before it has finished (text typed and read,
                          flight landed, ground still). "/wait=<seconds>"
                          between two commands holds the screen that long
`

/**
 * main - Runs the app, or sends commands to one that is already running
 */
func main() {
	listen := false
	switch args := os.Args[1:]; {
	case len(args) == 0:
	case args[0] == "send":
		os.Exit(send(args[1:], false))
	case args[0] == "play":
		os.Exit(send(args[1:], true))
	case len(args) == 1 && (args[0] == "-listen" || args[0] == "--listen"):
		listen = true
	case args[0] == "-h" || args[0] == "--help" || args[0] == "help":
		fmt.Print(usage)
		return
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}

	model := tui.New()
	options := []tea.ProgramOption{tea.WithAltScreen()}

	var display *screen.Screen
	if term.IsTerminal(os.Stdout.Fd()) {
		display = screen.Open(os.Stdout)
		model = model.OnScreen(display)
		options = []tea.ProgramOption{tea.WithOutput(muted{os.Stdout})}
	}

	program := tea.NewProgram(model, options...)

	// The door for commands from outside, if asked for. Opened before the
	// screen is taken over, so a failure can still be read.
	var door io.Closer
	if listen {
		path, err := remote.Path()
		if err == nil {
			door, err = remote.Listen(path, func(line string) string { return ask(program, line) })
		}
		if err != nil {
			if display != nil {
				display.Close()
			}
			fmt.Fprintf(os.Stderr, "OLLIN cannot listen: %v\n", err)
			os.Exit(1)
		}
	}

	_, err := program.Run()
	if door != nil {
		door.Close()
	}

	// Give the terminal back before saying anything: an error printed while
	// the alternate screen is up would disappear with it.
	if display != nil {
		display.Close()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "OLLIN stopped: %v\n", err)
		os.Exit(1)
	}
}

/**
 * ask - Hands the running app a command from outside and waits for its answer
 *
 * The app answers from its own loop, between two frames.
 *
 * @param program - The running app
 * @param line - The command, as it was sent
 * @returns string - The app's answer, or a notice when none came in time
 */
func ask(program *tea.Program, line string) string {
	reply := make(chan string, 1)
	go program.Send(tui.RemoteMsg{Text: line, Reply: reply})
	select {
	case text := <-reply:
		return text
	case <-time.After(5 * time.Second):
		return "OLLIN did not answer in time\n"
	}
}

// How "ollin play" paces itself.
const (
	playPoll     = 150 * time.Millisecond // how often it asks whether the last command is done
	playPatience = 90 * time.Second       // the longest it waits for one command
	waitPrefix   = "/wait="               // starts the one line a play keeps to itself
	waitMost     = 120                    // the longest pause it takes, in seconds
)

/**
 * send - Gives each command to the OLLIN that is listening and prints its answer
 *
 * In a play, a "/wait=<seconds>" line is not sent: the play sleeps that
 * long itself. Without inOrder the line goes to OLLIN like any other.
 *
 * @param commands - The commands, in the order given
 * @param inOrder - True for a play: wait after each command until
 *                  everything it started has finished
 * @returns int - The process's exit code
 */
func send(commands []string, inOrder bool) int {
	if len(commands) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	path, err := remote.Path()
	if err != nil {
		fmt.Fprintln(os.Stderr, "ollin send:", err)
		return 1
	}
	for _, c := range commands {
		if inOrder && strings.HasPrefix(strings.ToLower(strings.TrimSpace(c)), waitPrefix) {
			s, err := strconv.ParseFloat(strings.TrimSpace(c)[len(waitPrefix):], 64)
			if err != nil || s < 0 || s > waitMost {
				fmt.Fprintf(os.Stderr, "ollin play: /wait wants seconds from 0 to %d\n", waitMost)
				return 2
			}
			time.Sleep(time.Duration(s * float64(time.Second)))
			continue
		}
		reply, err := remote.Send(path, c)
		if err != nil {
			fmt.Fprintln(os.Stderr, "ollin send:", err)
			return 1
		}
		fmt.Print(reply)
		if inOrder {
			settle(path)
		}
	}
	return 0
}

/**
 * settle - Waits until OLLIN says it is idle
 *
 * Any answer other than "busy", or no answer at all, ends the wait rather
 * than the play. So does playPatience running out.
 *
 * @param path - The socket OLLIN is listening on
 */
func settle(path string) {
	// What a command starts may begin a moment after it is taken.
	time.Sleep(playPoll)
	for until := time.Now().Add(playPatience); time.Now().Before(until); time.Sleep(playPoll) {
		reply, err := remote.Send(path, tui.RemoteIdle)
		if err != nil || strings.TrimSpace(reply) != "busy" {
			return
		}
	}
}

/**
 * muted - The terminal as Bubble Tea sees it while OLLIN's own screen draws
 *
 * Still the real terminal for everything Bubble Tea asks OF it (Fd is the
 * terminal's, so raw mode, the window size and resize events all work),
 * but deaf to everything Bubble Tea writes TO it. The model's View returns
 * nothing in this mode, so what is discarded is only the renderer's own
 * housekeeping, which the screen does itself.
 *
 * tea.WithoutRenderer looks like the option for this and is not: without
 * a renderer Bubble Tea skips terminal setup altogether (no raw mode, no
 * window size), because it assumes a program that only logs.
 *
 * The methods are spelled out rather than embedding *os.File: embedding
 * would also promote WriteString, and writes would leak through.
 */
type muted struct{ tty *os.File }

// Fd and Read are the terminal's own; Write and Close do nothing, and
// Write reports every byte as written.
func (m muted) Fd() uintptr                 { return m.tty.Fd() }
func (m muted) Write(p []byte) (int, error) { return len(p), nil }
func (m muted) Read(p []byte) (int, error)  { return m.tty.Read(p) }
func (m muted) Close() error                { return nil }
