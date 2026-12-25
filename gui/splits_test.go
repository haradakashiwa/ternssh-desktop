package gui

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"ternssh-desktop/internal/sshconn"
)

func TestSplitTerminal(t *testing.T) {
	m, st := testModel(t)
	withSites(t, m, st)
	m.active = 0
	s := m.sites[0]
	srv := st.Servers()[0]
	m.openLocal(s, srv)
	m.openLocal(s, srv)
	first, second := s.sessions[0], s.sessions[1]
	m.showSession(s, first)
	tt := ui.NewTester(m.View, 1100, 700)

	// Command+D splits the terminal shown, beside it, in its tab.
	split, _ := actionOf("splitTerminal")
	if split.mac != "Super+D" {
		t.Fatalf("split's shortcut %q", split.mac)
	}
	if !m.TerminalKey(parseShortcut(t, m.shortcut("splitTerminal"))) {
		t.Fatal("the split shortcut did nothing")
	}
	tt.Frame()
	if len(s.sessions) != 3 || len(s.tabs()) != 2 || s.current != 1 {
		t.Fatalf("%d sessions, %d tabs, %d shown", len(s.sessions), len(s.tabs()), s.current)
	}
	pane := s.sessions[1]
	if pane.parent != first || s.sessions[2] != second || pane.localID != srv.ID {
		t.Fatalf("the pane is not beside the one split: %+v", s.sessions)
	}
	m.splitSession()
	tt.Frame()
	panes := s.panes(first)
	if len(panes) != 3 || panes[2] != s.shown() || panes[0].splitPct < 33 || panes[0].splitPct > 34 || panes[1].splitPct != 50 {
		t.Fatalf("panes %d, widths %v %v", len(panes), panes[0].splitPct, panes[1].splitPct)
	}
	snapshot(t, tt, "split")

	// Every pane of the tab shows, to the web too.
	if !m.seen(s, first) || m.seen(s, second) {
		t.Error("the panes shown are not seen")
	}

	// Next tab and back come to the pane that had the keyboard.
	m.cycleSession(1)
	if s.shown() != second {
		t.Fatalf("next tab shows %d", s.current)
	}
	m.cycleSession(1)
	if s.shown() != panes[2] {
		t.Fatalf("back shows %d", s.current)
	}

	// Reconnected, a pane keeps its place.
	pane.status = sshconn.StatusClosed
	m.reconnect(s, s.indexOf(pane))
	fresh := s.sessions[1]
	if fresh == pane || fresh.parent != first || len(s.sessions) != 4 || s.shown() != fresh {
		t.Fatalf("reconnected out of place: %d sessions", len(s.sessions))
	}

	// Command+W closes the pane with the keyboard first, then the one
	// beside it, leaving the tab.
	if !m.MenuKey(parseShortcut(t, m.shortcut("closeTab"))) || len(s.sessions) != 3 || s.shown() != first || len(s.tabs()) != 2 {
		t.Fatalf("closed: %d sessions, %d shown", len(s.sessions), s.current)
	}
	// The tab's own terminal closed, the pane left takes the tab over.
	m.closeSession(s, s.indexOf(first))
	if len(s.tabs()) != 2 || s.shown() != panes[2] || panes[2].parent != nil {
		t.Fatalf("the pane left has no tab: %d tabs", len(s.tabs()))
	}

	// A tab's close button closes all its panes.
	m.splitSession()
	m.closeTab(s, panes[2])
	if len(s.sessions) != 1 || s.sessions[0] != second {
		t.Fatalf("%d sessions after closing the tab", len(s.sessions))
	}
}

func parseShortcut(t *testing.T, acc string) (ui.Modifiers, ui.Key) {
	t.Helper()
	mods, key, ok := parseHotkey(acc)
	if !ok {
		t.Fatalf("cannot parse %q", acc)
	}
	return mods, key
}
