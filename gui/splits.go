package gui

import (
	"slices"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

// A tab of terminals splits into panes side by side, as a terminal app's
// Command+D does. Every pane is a session of its own in siteState.sessions,
// so that the web, quick commands and notifications see it as one; the
// first is the tab's, and the others name it as their parent and follow it
// in the list. s.current is the pane with the keyboard, whose status, files
// and quick commands show.

// root is the session whose tab the session is in: itself, but for a pane
// split from it.
func (sess *session) root() *session {
	if sess.parent != nil {
		return sess.parent
	}
	return sess
}

// panes are the sessions shown in the tab of root, left to right.
func (s *siteState) panes(root *session) []*session {
	var out []*session
	for _, sess := range s.sessions {
		if sess.root() == root {
			out = append(out, sess)
		}
	}
	return out
}

// tabs are the sessions with a tab: those not split from another.
func (s *siteState) tabs() []*session {
	var out []*session
	for _, sess := range s.sessions {
		if sess.parent == nil {
			out = append(out, sess)
		}
	}
	return out
}

func (s *siteState) indexOf(sess *session) int {
	for i, other := range s.sessions {
		if other == sess {
			return i
		}
	}
	return -1
}

// shown is the session with the keyboard in the tab of the window, nil
// when there is none.
func (s *siteState) shown() *session {
	if s.current >= 0 && s.current < len(s.sessions) {
		return s.sessions[s.current]
	}
	return nil
}

func (sess *session) tabTitle() string {
	if sess.tabName != "" {
		return sess.tabName
	}
	return sess.title
}

// 分屏在列表中连续排列。按会话对象恢复当前面板，避免移动后键盘输入落到其他终端。
func (s *siteState) moveTab(from, to *session, after bool) {
	if from == to || from == nil || to == nil || from.parent != nil || to.parent != nil {
		return
	}
	start, at := s.indexOf(from), s.indexOf(to)
	if start < 0 || at < 0 {
		return
	}
	if after {
		at += len(s.panes(to))
	}
	panes := s.panes(from)
	if at > start {
		at -= len(panes)
	}
	if at == start {
		return
	}
	current := s.shown()
	s.sessions = slices.Delete(s.sessions, start, start+len(panes))
	s.sessions = slices.Insert(s.sessions, at, panes...)
	s.current = s.indexOf(current)
	if current != nil {
		current.refocus = true
	}
}

// showTab shows the tab of root, on the pane that last had the keyboard.
func (s *siteState) showTab(root *session) {
	pane := root
	if root.lastPane != nil && root.lastPane.root() == root && s.indexOf(root.lastPane) >= 0 {
		pane = root.lastPane
	}
	if i := s.indexOf(pane); i >= 0 {
		s.current = i
		pane.refocus = true
	}
}

// splitSession opens another terminal beside the one with the keyboard,
// on what that one is on, in the same tab.
func (m *Model) splitSession() {
	s := m.current()
	cur := s.shown()
	if cur == nil {
		m.newSession()
		return
	}
	n := len(s.sessions)
	if !m.openOn(s, cur.on()) || len(s.sessions) == n {
		return
	}
	pane := s.sessions[n]
	pane.parent = cur.root()
	// Beside the pane split, and the bottom panel stays as the tab had it.
	at := s.indexOf(cur) + 1
	copy(s.sessions[at+1:], s.sessions[at:n])
	s.sessions[at] = pane
	s.current = at
	pane.showBottom, pane.showStatus, pane.bottomTab = cur.showBottom, cur.showStatus, cur.bottomTab
	pane.refocus = true
	evenPanes(s.panes(pane.parent))
}

// evenPanes gives the panes of a tab the same width.
func evenPanes(panes []*session) {
	for i, p := range panes {
		p.splitPct = 100 / float32(len(panes)-i)
	}
}

// closeTab closes a tab with all its panes.
func (m *Model) closeTab(s *siteState, root *session) {
	panes := s.panes(root)
	for i := len(panes) - 1; i >= 0; i-- {
		m.closeSession(s, s.indexOf(panes[i]))
	}
}

// unsplit takes the session at i out of its tab before it closes: a pane
// split from it takes the tab over. It returns the pane to give the
// keyboard after, nil when the tab had no other.
func (s *siteState) unsplit(i int) *session {
	sess := s.sessions[i]
	panes := s.panes(sess.root())
	at := 0
	for j, p := range panes {
		if p == sess {
			at = j
		}
	}
	rest := append(panes[:at:at], panes[at+1:]...)
	if len(rest) == 0 {
		return nil
	}
	if sess.parent == nil {
		root := rest[0]
		root.parent, root.lastPane = nil, sess.lastPane
		root.tabName = sess.tabName
		for _, p := range rest[1:] {
			p.parent = root
		}
	}
	evenPanes(rest)
	return rest[max(0, at-1)]
}

// replace puts the session open just opened, the last, in the place of
// the one at i, which it closes, in its tab; it reports whether open
// opened one.
func (m *Model) replace(s *siteState, i int, open func()) bool {
	n := len(s.sessions)
	open()
	if len(s.sessions) == n {
		return false
	}
	old, fresh := s.sessions[i], s.sessions[n]
	s.sessions = s.sessions[:n]
	s.sessions[i] = fresh
	fresh.tabName = old.tabName
	fresh.parent, fresh.lastPane, fresh.splitPct = old.parent, old.lastPane, old.splitPct
	for _, p := range s.sessions {
		if p.parent == old {
			p.parent = fresh
		}
		if p.lastPane == old {
			p.lastPane = fresh
		}
	}
	m.dispose(old)
	s.current = i
	return true
}

// terminals are the panes of the tab of the session shown, side by side,
// each a terminal: the one clicked takes the keyboard.
func (m *Model) terminals(c *ui.Context, s *siteState, cur *session) {
	panes := s.panes(cur.root())
	split := len(panes) > 1
	var pane func(i int)
	pane = func(i int) {
		sess := panes[i]
		one := func() {
			ui.Column(c).Key(sess.id).Fill().MinWidth(0).MinHeight(0).Children(func() {
				if split {
					// The pane with the keyboard is marked above it.
					bar := ui.Box(c).Height(2).Shrink(0)
					if sess == cur {
						bar.Background(accentInk(c))
					}
				}
				if sess.term == nil {
					return
				}
				v := terminal.View(c, sess.term).Fill()
				if sess == cur {
					v.AutoFocus()
				}
				if sess.refocus {
					v.Focus()
					sess.refocus = false
				}
				if v.Focused() && sess != cur {
					if j := s.indexOf(sess); j >= 0 {
						s.current = j
						c.Invalidate()
					}
				}
			})
		}
		if i == len(panes)-1 {
			one()
			return
		}
		ui.SplitPercent(c, &sess.splitPct, one, func() {
			ui.Column(c).Fill().MinWidth(0).MinHeight(0).Children(func() { pane(i + 1) })
		}).Grow(1).MinWidth(0).MinHeight(0)
	}
	ui.Row(c).Fill().MinHeight(0).AlignItems(ui.Stretch).Children(func() { pane(0) })
}
