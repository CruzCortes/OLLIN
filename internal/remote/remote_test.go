// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Remote: tests
//
// A real socket in a temporary folder: a command reaches the listener and
// its reply comes back, a second listener cannot take the socket, a dead
// one's leftover does not block a new one, and both the socket and its
// folder are closed to other users.

package remote

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// socketIn gives a short socket path: sockets have a small limit on the
// length of their name, and the test folder's own is long.
func socketIn(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "o")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return filepath.Join(dir, "s")
}

// TestSendReachesTheListener: commands are answered, the socket is closed
// to other users, a second listener is refused, and closing the door
// removes the socket and leaves Send with ErrNotListening.
func TestSendReachesTheListener(t *testing.T) {
	path := socketIn(t)
	door, err := Listen(path, func(line string) string { return "got " + line + "\n" })
	if err != nil {
		t.Fatal(err)
	}

	for _, line := range []string{"/look", "/tp=mexico,oaxaca -highlight", "/" + strings.Repeat("x", 5000)} {
		reply, err := Send(path, line)
		if err != nil || reply != "got "+line+"\n" {
			t.Errorf("Send(%.30q) = %.40q, %v", line, reply, err)
		}
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the socket is open to others: %v, %v", info.Mode().Perm(), err)
	}

	// A second OLLIN must not take the door from the first.
	if _, err := Listen(path, func(string) string { return "" }); err == nil {
		t.Error("a second listener opened the same socket")
	}
	if reply, _ := Send(path, "/still"); reply != "got /still\n" {
		t.Error("the first listener stopped answering after a second tried")
	}

	if err := door.Close(); err != nil {
		t.Error(err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Error("the socket was left behind")
	}
	if _, err := Send(path, "/look"); !errors.Is(err, ErrNotListening) {
		t.Errorf("Send with nobody listening: %v", err)
	}
}

// TestStaleSocketIsReplaced: a socket left behind by an OLLIN that died
// does not block the next one.
func TestStaleSocketIsReplaced(t *testing.T) {
	path := socketIn(t)
	first, err := Listen(path, func(string) string { return "first" })
	if err != nil {
		t.Fatal(err)
	}
	// Die without tidying up: the listener goes, the file stays.
	first.(door).l.(interface{ SetUnlinkOnClose(bool) }).SetUnlinkOnClose(false)
	first.(door).l.Close()
	if _, err := os.Lstat(path); err != nil {
		t.Fatal("this test needs the socket file left behind")
	}

	second, err := Listen(path, func(string) string { return "second" })
	if err != nil {
		t.Fatalf("a dead OLLIN's socket blocked a new one: %v", err)
	}
	defer second.Close()
	if reply, _ := Send(path, "/x"); reply != "second" {
		t.Errorf("reply = %q", reply)
	}
}

// TestSendRefusesMoreThanOneLine: a command is one line; two are refused
// before anything is sent.
func TestSendRefusesMoreThanOneLine(t *testing.T) {
	if _, err := Send(socketIn(t), "/a\n/b"); err == nil || errors.Is(err, ErrNotListening) {
		t.Errorf("two lines: %v", err)
	}
}

// TestPathIsPrivate: the socket's folder is this user's alone, and
// $OLLIN_SOCKET overrides it.
func TestPathIsPrivate(t *testing.T) {
	t.Setenv("OLLIN_SOCKET", "")
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Dir(path)); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("the socket's folder is open to others: %v", err)
	}
	t.Setenv("OLLIN_SOCKET", "/somewhere/else.sock")
	if path, _ := Path(); path != "/somewhere/else.sock" {
		t.Errorf("OLLIN_SOCKET ignored: %s", path)
	}
}
