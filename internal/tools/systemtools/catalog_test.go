// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Help and Tool Catalog: tests
//
// /help and /help-tools over a registry of stub tools: the catalog is
// generated, sorted and built once, and /help answers for one tool.

package systemtools

import (
	"context"
	"strings"
	"testing"

	"github.com/CruzCortes/OLLIN/internal/tools/core"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
)

// stubTool is a tool that describes itself and does nothing.
type stubTool struct{ name, desc, usage string }

func (s stubTool) Name() string        { return s.name }
func (s stubTool) Description() string { return s.desc }
func (s stubTool) Usage() string       { return s.usage }
func (s stubTool) Examples() []string  { return []string{"/" + s.name + "=x"} }
func (s stubTool) Execute(context.Context, []string) (core.Result, error) {
	return core.Result{}, nil
}

// newReg is a registry of two stub tools, /help and /help-tools.
func newReg() *core.Registry {
	reg := core.NewRegistry()
	reg.Register(stubTool{"zz", "Last tool.", "/zz=<a>"})
	reg.Register(stubTool{"aa", "First tool.", "/aa=<a>"})
	reg.Register(NewHelp(reg))
	reg.Register(NewCatalog(reg))
	return reg
}

// showText is the one panel a result asks to open.
func showText(t *testing.T, res core.Result) effects.ShowTextEffect {
	t.Helper()
	if len(res.Effects) != 1 {
		t.Fatalf("effects = %d, want 1", len(res.Effects))
	}
	ef, ok := res.Effects[0].(effects.ShowTextEffect)
	if !ok {
		t.Fatalf("effect type = %T, want ShowTextEffect", res.Effects[0])
	}
	return ef
}

// TestCatalogGeneratedAndSorted: every registered tool is in the catalog
// with its usage and examples, in order of name.
func TestCatalogGeneratedAndSorted(t *testing.T) {
	reg := newReg()
	cat, _ := reg.Get("help-tools")

	res, err := cat.Execute(context.Background(), nil)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	ef := showText(t, res)
	body := strings.Join(ef.Lines, "\n")

	for _, want := range []string{
		"/aa — First tool.", "/zz — Last tool.",
		"/help — ", "/help-tools — ",
		"usage:    /aa=<a>", "examples: /aa=x",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("catalog missing %q\n%s", want, body)
		}
	}
	if strings.Index(body, "/aa") > strings.Index(body, "/zz") {
		t.Error("catalog not sorted by name")
	}
}

// TestCatalogCached: the catalog is built once; each call hands out the
// same slice.
func TestCatalogCached(t *testing.T) {
	reg := newReg()
	cat, _ := reg.Get("help-tools")

	r1, _ := cat.Execute(context.Background(), nil)
	r2, _ := cat.Execute(context.Background(), nil)
	l1, l2 := showText(t, r1).Lines, showText(t, r2).Lines
	if len(l1) == 0 || &l1[0] != &l2[0] {
		t.Error("catalog rebuilt per call — want the same cached backing array")
	}
}

// TestHelpGeneralAndPerTool: bare /help is the quick reference,
// /help=<name> one tool's detail, and an unknown name is said so.
func TestHelpGeneralAndPerTool(t *testing.T) {
	reg := newReg()
	help, _ := reg.Get("help")

	res, _ := help.Execute(context.Background(), nil)
	ef := showText(t, res)
	body := strings.Join(ef.Lines, "\n")
	for _, want := range []string{"COMMANDS", "KEYS", "TROUBLESHOOTING", "/help-tools"} {
		if !strings.Contains(body, want) {
			t.Errorf("general help missing %q", want)
		}
	}

	res, _ = help.Execute(context.Background(), []string{"aa"})
	ef = showText(t, res)
	if ef.Title != "/aa" || !strings.Contains(strings.Join(ef.Lines, "\n"), "usage:    /aa=<a>") {
		t.Errorf("per-tool help wrong: title=%q lines=%v", ef.Title, ef.Lines)
	}

	res, _ = help.Execute(context.Background(), []string{"nope"})
	if res.Text != "unknown command: /nope" || len(res.Effects) != 0 {
		t.Errorf("unknown tool -> (%q, %d effects)", res.Text, len(res.Effects))
	}
}
