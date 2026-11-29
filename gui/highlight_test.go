package gui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/egoist/mygo/ui"
	code "github.com/egoist/mygo/ui/editor"

	"ternssh-desktop/internal/sshconn"
)

func TestDetectLanguage(t *testing.T) {
	for name, want := range map[string]string{
		"main.go":       "Go",
		"deploy.sh":     "Bash",
		"nginx.conf":    "Nginx configuration file",
		"Dockerfile":    "Docker",
		"config.yaml":   "YAML",
		"notes.unknown": plainText,
	} {
		if got := detectLanguage(name, ""); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	// A script without an extension, by its #! line.
	if got := detectLanguage("backup", "#!/bin/bash\necho hi\n"); got != "Bash" {
		t.Errorf("by #!: %q", got)
	}
}

func TestHighlight(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "nginx.conf")
	src := "# 站点\nserver {\n    listen 80;\n    server_name example.com;\n}\n"
	os.WriteFile(p, []byte(src), 0o644)
	w := &editorWindows{t: t, updates: make(chan func(), 16)}
	e := newEditor(sshconn.LocalFiles{}, p, "nginx.conf", "本机")
	e.host = w.host(e)
	e.load()
	w.apply(func() bool { return !e.loading })
	// The code editor knows no nginx: chroma highlights it.
	l := e.buf.Language()
	if e.lang != "Nginx configuration file" || l == nil || l.Highlighter == nil {
		t.Fatalf("language %q, %v", e.lang, l)
	}
	h := l.Highlighter(e.buf.Snapshot(), nil)
	if !h.Highlight(10, time.Second) {
		t.Fatal("not highlighted")
	}
	if toks, final := h.Tokens(0, e.buf.Line(0), nil); !final || len(toks) != 1 || toks[0].Kind != code.TokenComment || toks[0].End != len("# 站点") {
		t.Errorf("the comment's tokens %v, final %v", toks, final)
	}
	tt := ui.NewTester(e.View, 900, 600)
	snapshot(t, tt, "editor-highlight")
	tt.SetDark(true)
	snapshot(t, tt, "editor-highlight-dark")
	tt.SetDark(false)

	// A language the code editor knows is its own; plain text, none.
	e.setLanguage("Bash")
	if l := e.buf.Language(); l == nil || l.Highlighter != nil || l.LineComment != "#" {
		t.Errorf("Bash is %v", l)
	}
	e.setLanguage(plainText)
	tt.Frame()
	if e.buf.Language() != nil {
		t.Error("plain text highlighted")
	}
}

// The tokens stay on the text past what a lexer does not spell out as it
// is: a YAML block scalar.
func TestHighlightAligned(t *testing.T) {
	src := "# 配置\nenv: |\n  A=1\n  B=2\nimage: nginx # 注释\n"
	lines := strings.Split(src, "\n")
	toks := lexLines(lexers.Get("YAML"), src)
	if len(toks) != len(lines) {
		t.Fatalf("%d lines of tokens, %d lines", len(toks), len(lines))
	}
	var comments []string
	for i, line := range lines {
		start := 0
		for _, tok := range toks[i] {
			if tok.End <= start || tok.End > len(line) {
				t.Fatalf("line %d: token %v of %q", i, tok, line)
			}
			if tok.Kind == code.TokenComment {
				comments = append(comments, strings.TrimSpace(line[start:tok.End]))
			}
			start = tok.End
		}
	}
	if !slices.Equal(comments, []string{"# 配置", "# 注释"}) {
		t.Errorf("comments %q", comments)
	}
}

// The editor numbers its lines, and Tab and Shift+Tab indent and outdent.
func TestEditorKeys(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "main.go")
	os.WriteFile(p, []byte("package main\n\nfunc main() {\nprintln(1)\n}\n"), 0o644)
	w := &editorWindows{t: t, updates: make(chan func(), 16)}
	e := newEditor(sshconn.LocalFiles{}, p, "main.go", "本机")
	e.host = w.host(e)
	e.load()
	w.apply(func() bool { return !e.loading })
	tt := ui.NewTester(e.View, 900, 600)
	tt.Frame()
	e.st.GoTo(code.Pos{Line: 3})
	tt.Key(0, ui.KeyTab)
	if got := e.buf.Line(3); got != "\tprintln(1)" {
		t.Fatalf("after Tab: %q", got)
	}
	tt.Frame()
	if !tt.HasText("第 4 行，第 2 列") {
		t.Errorf("texts %q", tt.Texts())
	}
	snapshot(t, tt, "editor-gutter")
	tt.Key(ui.Shift, ui.KeyTab)
	if got := e.buf.Line(3); got != "println(1)" {
		t.Fatalf("after Shift+Tab: %q", got)
	}
	tt.Key(ui.Cmd, ui.KeySlash)
	if got := e.buf.Line(3); got != "// println(1)" {
		t.Errorf("after Cmd+/: %q", got)
	}
}
