package gui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDragTerminalTabs(t *testing.T) {
	m, st := testModel(t)
	withSites(t, m, st)
	m.active = 0
	s := m.sites[0]
	srv := st.Servers()[0]
	for i := range 10 {
		m.openLocal(s, srv)
		s.shown().tabName = fmt.Sprintf("Task %02d", i)
	}
	first, last := s.sessions[0], s.shown()
	m.showSession(s, first)
	m.splitSession()
	pane := s.shown()
	tt := ui.NewTester(m.View, 840, 700)
	find := func(sess *session) ui.Rect {
		r, ok := tt.Find(sess.tabTitle())
		if !ok {
			t.Fatalf("missing %q", sess.tabTitle())
		}
		return r
	}
	drag := func(a, b ui.Rect, fraction float32) {
		x, y := a.X+a.W/2, a.Y+a.H/2
		tt.Press(x, y)
		tt.Move(x+10, y)
		x, y = b.X+b.W*fraction, b.Y+b.H/2
		tt.Move(x, y)
		tt.Release(x, y)
		tt.Frame()
	}
	a, b := find(first), find(last)
	if a.Y >= b.Y {
		t.Fatal("expected wrapped tabs")
	}
	drag(a, b, 0.75)
	if s.sessions[9] != first || s.sessions[10] != pane || s.shown() != pane {
		t.Fatalf("split tab not moved together: %d %d current %d", s.indexOf(first), s.indexOf(pane), s.current)
	}
	drag(find(last), find(s.sessions[0]), 0.25)
	if s.sessions[0] != last || s.shown() != pane {
		t.Fatal("moving a background tab changed selection or order")
	}
	m.cycleSession(1)
	if s.shown() != last {
		t.Fatal("keyboard order differs from tab order")
	}
	m.cycleSession(-1)
	if s.shown() != pane {
		t.Fatal("lost active pane")
	}
	tt.SetDark(true)
	tt.Frame()
	before := slices.Clone(s.sessions)
	a, b = find(last), find(first)
	tt.Press(a.X+a.W/2, a.Y+a.H/2)
	tt.Move(b.X+b.W/2, b.Y+b.H/2)
	tt.Key(0, ui.KeyEscape)
	tt.Release(b.X+b.W/2, b.Y+b.H/2)
	tt.Frame()
	if !slices.Equal(before, s.sessions) || s.shown() != pane {
		t.Fatal("canceling a drag changed order or selection")
	}
	s.moveTab(first, first, true)
	s.moveTab(last, &session{}, false)
	if !slices.Equal(before, s.sessions) {
		t.Fatal("invalid drop changed order")
	}
}

func TestRenameTerminalTab(t *testing.T) {
	m, st := testModel(t)
	withSites(t, m, st)
	m.active = 0
	s := m.sites[0]
	srv := st.Servers()[0]
	m.openLocal(s, srv)
	m.openLocal(s, srv)
	first, second := s.sessions[0], s.sessions[1]
	first.title, second.title = "Local", "Local"
	tt := ui.NewTester(m.View, 1100, 700)
	open := func(name string) {
		if err := tt.RightClick(name); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("重命名…"); err != nil {
			t.Fatal(err)
		}
		if !tt.HasText("重命名标签") {
			t.Fatal("missing rename dialog")
		}
	}
	open("Local")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("  项目 A / API  ")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if first.tabTitle() != "项目 A / API" || first.title != "Local" || second.tabTitle() != "Local" || s.shown() != second {
		t.Fatalf("wrong tab renamed: %q %q", first.tabTitle(), second.tabTitle())
	}
	open(first.tabTitle())
	tt.Type("cancel")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if m.renameTabOpen || first.tabTitle() != "项目 A / API" {
		t.Fatal("cancel changed title")
	}
	m.showSession(s, first)
	m.splitSession()
	pane := s.shown()
	m.reconnect(s, 0)
	if s.sessions[0].tabName != "项目 A / API" {
		t.Fatal("lost name on reconnect")
	}
	m.closeSession(s, 0)
	if s.shown() != pane || pane.tabTitle() != "项目 A / API" {
		t.Fatal("lost name on pane promotion")
	}
	tt.Frame()
	open(pane.tabTitle())
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("   ")
	if err := tt.Click("重命名"); err != nil {
		t.Fatal(err)
	}
	if pane.tabTitle() != pane.title || pane.tabName != "" {
		t.Fatal("could not reset name")
	}
}
