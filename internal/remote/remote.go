// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Remote
//
// The door through which something outside a running OLLIN can give it a
// command and read the answer: an AI agent in another terminal, a script.
//
//   ollin -listen                 the app, with the door open
//   ollin send "/look"            from anywhere else on the same machine
//
// The door is a Unix socket: a file on this machine, in a folder only
// this user can open. It is not a network port; nothing here can be
// reached from another computer or by another user, and nothing is ever
// sent anywhere. It exists only while OLLIN runs with -listen.
//
// The exchange is as small as it can be: the caller connects, writes one
// line (a /command, exactly as it would be typed), reads the reply until
// the connection closes. One command per connection.
//
// This package knows nothing about commands. Listen is handed a function
// that takes a line and gives back a reply; cmd/ollin makes that function
// out of a message to the running app.

package remote

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxLine  = 64 << 10         // the longest command taken, in bytes
	patience = 10 * time.Second // how long either side waits for the other
)

// ErrNotListening is returned by Send when no OLLIN has the door open.
var ErrNotListening = errors.New("no OLLIN is listening (start it with: ollin -listen)")

/**
 * Path - Where the socket is
 *
 * $OLLIN_SOCKET if set; otherwise ollin.sock in a folder of this user's own
 * (under $XDG_RUNTIME_DIR, or the temporary folder), created if need be
 * and closed to everyone else.
 *
 * @returns string - The socket's path
 * @returns error - When the folder cannot be made, or is not a folder
 *                  this user can close to others
 */
func Path() (string, error) {
	if p := os.Getenv("OLLIN_SOCKET"); p != "" {
		return p, nil
	}
	base := os.Getenv("XDG_RUNTIME_DIR")
	if base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, fmt.Sprintf("ollin-%d", os.Getuid()))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	// The folder may have been there already: it must be a real folder
	// (not a link to someone else's), closed to all but its owner.
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a folder", dir)
	}
	if info.Mode().Perm() != 0o700 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return "", err
		}
	}
	return filepath.Join(dir, "ollin.sock"), nil
}

/**
 * Listen - Opens the door
 *
 * @param path - The socket (see Path)
 * @param run - Given a command line, returns the reply. Called from its
 *              own goroutine for every connection; it may block.
 * @returns io.Closer - Close shuts the door and removes the socket
 * @returns error - If another OLLIN is already listening there, or the
 *                  socket cannot be made
 */
func Listen(path string, run func(line string) string) (io.Closer, error) {
	// A socket left behind by an OLLIN that died is in the way; one that
	// answers belongs to an OLLIN that is running.
	if c, err := net.DialTimeout("unix", path, time.Second); err == nil {
		c.Close()
		return nil, fmt.Errorf("another OLLIN is already listening at %s", path)
	}
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSocket != 0 {
		os.Remove(path)
	}

	l, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		l.Close()
		return nil, err
	}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return // closed
			}
			go serve(c, run)
		}
	}()
	return door{l, path}, nil
}

// door is an open socket and where it is, so closing it can remove it.
type door struct {
	l    net.Listener
	path string
}

// Close stops listening and removes the socket.
func (d door) Close() error {
	err := d.l.Close()
	os.Remove(d.path)
	return err
}

/**
 * serve - Answers one connection: reads a line, runs it, writes the reply
 *
 * @param c - The connection; closed when the reply is written
 * @param run - Given the line, returns the reply
 */
func serve(c net.Conn, run func(string) string) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(patience))
	line, err := bufio.NewReaderSize(io.LimitReader(c, maxLine), maxLine).ReadString('\n')
	if err != nil && line == "" {
		return
	}
	reply := run(strings.TrimSpace(line))
	c.SetDeadline(time.Now().Add(patience))
	io.WriteString(c, reply)
}

/**
 * Send - Gives a running OLLIN one command
 *
 * @param path - The socket (see Path)
 * @param line - The command, as it would be typed ("/look")
 * @returns string - OLLIN's reply
 * @returns error - ErrNotListening when the socket cannot be reached;
 *                  otherwise a command of several lines or too long, or
 *                  an exchange that failed or ran past the wait
 */
func Send(path, line string) (string, error) {
	if strings.ContainsAny(line, "\r\n") {
		return "", errors.New("a command is one line")
	}
	if len(line) >= maxLine {
		return "", errors.New("command too long")
	}
	c, err := net.DialTimeout("unix", path, 2*time.Second)
	if err != nil {
		return "", ErrNotListening
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(patience))
	if _, err := io.WriteString(c, line+"\n"); err != nil {
		return "", err
	}
	reply, err := io.ReadAll(c)
	return string(reply), err
}
