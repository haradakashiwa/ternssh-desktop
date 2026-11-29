package gui

import (
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	code "github.com/egoist/mygo/ui/editor"

	"ternssh-desktop/locales"
)

const (
	// plainText is the language of text not highlighted, which shows as
	// editorPlainText; no lexer is named "".
	plainText = ""
	// Text past highlightMax is not highlighted by chroma, and text past
	// lexInline is lexed away from the frame.
	highlightMax = 1 << 20
	lexInline    = 256 << 10
)

// highlighter chooses an editor's language: the code editor's own when it
// knows one by the name, else chroma's lexer of that name.
type highlighter struct {
	lang    string   // the lexer's name, or plainText
	options []string // languageOptions
}

// detectLanguage returns the language of a file, by its name, or else by
// how it begins (a #! line).
func detectLanguage(name, text string) string {
	l := lexers.Match(name)
	if l == nil {
		head := text
		if len(head) > 4096 {
			head = head[:4096]
		}
		l = lexers.Analyse(head)
	}
	if l == nil {
		return plainText
	}
	return l.Config().Name
}

// lexerNames are the names a language can be chosen by, plain text aside.
var lexerNames = func() []string {
	names := lexers.Names(false)
	sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
	return names
}()

// languageOptions are the choices of the editor's language: plain text,
// by its label in the language shown, then the lexers' names. They are
// kept until the language shown changes.
func (h *highlighter) languageOptions() []string {
	if label := locales.EditorPlainText(); len(h.options) == 0 || h.options[0] != label {
		h.options = append([]string{label}, lexerNames...)
	}
	return h.options
}

var (
	codeLanguagesMu sync.Mutex
	codeLanguages   = map[string]*code.Language{}
)

// languageOf is the code editor's language for a lexer's name, nil for
// plain text: the editor's own, which also comments, indents and matches
// brackets, or else one highlighted by chroma. One name is always the
// same language, which the buffer keeps its highlighting for.
func languageOf(name string) *code.Language {
	if name == plainText {
		return nil
	}
	if l := code.LanguageNamed(name); l != nil {
		return l
	}
	codeLanguagesMu.Lock()
	defer codeLanguagesMu.Unlock()
	if l, ok := codeLanguages[name]; ok {
		return l
	}
	var l *code.Language
	if lexer := lexers.Get(name); lexer != nil {
		l = &code.Language{
			Name:     name,
			Brackets: []code.BracketPair{{Open: "(", Close: ")"}, {Open: "[", Close: "]"}, {Open: "{", Close: "}"}},
			AutoClose: []code.BracketPair{{Open: "(", Close: ")"}, {Open: "[", Close: "]"}, {Open: "{", Close: "}"},
				{Open: `"`, Close: `"`, NotIn: []code.TokenKind{code.TokenString, code.TokenComment}}},
			Highlighter: func(text code.Snapshot, invalidate func()) code.Highlighter {
				return &chromaHighlighter{lexer: lexer, text: text, invalidate: invalidate}
			},
		}
	}
	codeLanguages[name] = l
	return l
}

// chromaHighlighter highlights a buffer with a chroma lexer: the whole
// text, again as it changes, in the frame while it is short, else away
// from it, while the tokens before show.
type chromaHighlighter struct {
	lexer      chroma.Lexer
	invalidate func()
	text       code.Snapshot // the buffer's text, as of its last edit

	lines   [][]code.Token // each line's tokens, of version
	version uint64
	done    bool // lines are of version

	mu     sync.Mutex
	lexing bool
	result *lexed // from the background, to take
}

type lexed struct {
	version uint64
	lines   [][]code.Token
}

func (h *chromaHighlighter) Edit(_, new code.Snapshot, _ []code.Change) { h.text = new }

func (h *chromaHighlighter) Highlight(int, time.Duration) bool {
	v := h.text.Version()
	h.mu.Lock()
	if r := h.result; r != nil {
		h.result = nil
		h.lines, h.version, h.done = r.lines, r.version, true
	}
	lexing := h.lexing
	h.mu.Unlock()
	if h.done && h.version == v {
		return true
	}
	if h.text.Len() > highlightMax {
		h.lines, h.version, h.done = nil, v, true
		return true
	}
	if lexing {
		return false
	}
	if h.text.Len() <= lexInline {
		h.lines, h.version, h.done = lexLines(h.lexer, h.text.String()), v, true
		return true
	}
	h.mu.Lock()
	h.lexing = true
	h.mu.Unlock()
	snap, lexer := h.text, h.lexer
	go func() {
		lines := lexLines(lexer, snap.String())
		h.mu.Lock()
		h.lexing, h.result = false, &lexed{version: snap.Version(), lines: lines}
		h.mu.Unlock()
		if h.invalidate != nil {
			h.invalidate()
		}
	}()
	return false
}

func (h *chromaHighlighter) Tokens(i int, text string, dst []code.Token) ([]code.Token, bool) {
	final := h.done && h.version == h.text.Version()
	if i < 0 || i >= len(h.lines) {
		return dst, final
	}
	// The tokens of a version before are a guess: cut them to the line.
	for _, t := range h.lines[i] {
		if t.End >= len(text) {
			dst = append(dst, code.Token{End: len(text), Kind: t.Kind})
			break
		}
		dst = append(dst, t)
	}
	return dst, final
}

// lexLines returns the tokens of each line of text, with byte offsets in
// the line.
//
// The tokens are found in the text rather than counted: a lexer's tokens
// need not spell it out, as chroma's own CRLF to LF, or its YAML lexer's
// indent of a block scalar given twice, and a count would shift every
// token after.
func lexLines(lexer chroma.Lexer, text string) [][]code.Token {
	lines := make([][]code.Token, 1, strings.Count(text, "\n")+1)
	it, err := lexer.Tokenise(nil, text)
	if err != nil {
		return nil
	}
	at, lineStart := 0, 0 // in bytes
	add := func(end int, k code.TokenKind) {
		toks := &lines[len(lines)-1]
		end -= lineStart
		if n := len(*toks); n > 0 && (*toks)[n-1].Kind == k {
			(*toks)[n-1].End = end
		} else if n > 0 && (*toks)[n-1].End == end {
			return
		} else {
			*toks = append(*toks, code.Token{End: end, Kind: k})
		}
	}
	for tok := it(); tok != chroma.EOF; tok = it() {
		end, _, ok := follow(text, at, tok.Value)
		if !ok {
			continue // not in the text
		}
		k := kindOf(tok.Type)
		for at < end {
			nl := strings.IndexByte(text[at:end], '\n')
			if nl < 0 {
				add(end, k)
				at = end
				break
			}
			if nl > 0 {
				add(at+nl, k)
			}
			at += nl + 1
			lineStart = at
			lines = append(lines, nil)
		}
	}
	return lines
}

// follow reports whether text from byte at goes on with value, but for the
// CRs before its LFs a lexer drops, and where it ends then, in bytes, and
// how many runes it takes.
func follow(text string, at int, value string) (end, runes int, ok bool) {
	i := at
	for j := 0; j < len(value); {
		switch {
		case i < len(text) && text[i] == value[j]:
			i, j = i+1, j+1
		case i+1 < len(text) && text[i] == '\r' && text[i+1] == '\n' && value[j] == '\n':
			i++
		default:
			return at, 0, false
		}
	}
	return i, len([]rune(text[at:i])), true
}

// kindOf is the code editor's kind of a chroma token.
func kindOf(t chroma.TokenType) code.TokenKind {
	switch {
	case t == chroma.CommentPreproc || t == chroma.CommentPreprocFile:
		return code.TokenMeta
	case t.InCategory(chroma.Comment):
		return code.TokenComment
	case t == chroma.KeywordType:
		return code.TokenType
	case t == chroma.KeywordConstant:
		return code.TokenConstant
	case t.InCategory(chroma.Keyword):
		return code.TokenKeyword
	case t == chroma.NameFunction || t == chroma.NameFunctionMagic || t == chroma.NameBuiltin:
		return code.TokenFunction
	case t == chroma.NameClass || t == chroma.NameException || t == chroma.NameNamespace:
		return code.TokenType
	case t == chroma.NameTag:
		return code.TokenTag
	case t == chroma.NameAttribute:
		return code.TokenAttribute
	case t == chroma.NameDecorator:
		return code.TokenMeta
	case t == chroma.NameConstant || t == chroma.NameEntity || t == chroma.NameBuiltinPseudo:
		return code.TokenConstant
	case t.InSubCategory(chroma.NameVariable):
		return code.TokenVariable
	case t == chroma.NameProperty:
		return code.TokenProperty
	case t == chroma.LiteralStringEscape || t == chroma.LiteralStringInterpol:
		return code.TokenEscape
	case t == chroma.LiteralStringRegex:
		return code.TokenRegexp
	case t.InSubCategory(chroma.LiteralString):
		return code.TokenString
	case t.InSubCategory(chroma.LiteralNumber):
		return code.TokenNumber
	case t.InCategory(chroma.Operator):
		return code.TokenOperator
	case t.InCategory(chroma.Punctuation):
		return code.TokenPunctuation
	case t == chroma.GenericHeading || t == chroma.GenericSubheading:
		return code.TokenHeading
	case t == chroma.GenericEmph:
		return code.TokenEmphasis
	case t == chroma.GenericStrong:
		return code.TokenStrong
	case t == chroma.GenericInserted:
		return code.TokenInserted
	case t == chroma.GenericDeleted:
		return code.TokenDeleted
	}
	return code.TokenText
}
