package main

import (
	"strings"

	"github.com/egoist/mygo/ui/editor"
)

// A file has one source buffer but two grammars. Preserve the host lexers'
// states so a rule in Markdown or a fence in code never re-enters YAML.
func fileGrammar(kind string) *editor.Language {
	header := editor.LanguageFor("object.yaml")
	body := editor.LanguageFor("note.md")
	if kind == "theme" {
		body = editor.LanguageFor("colors.css")
	}
	grammar := *body
	grammar.TabSize = 2
	const yamlMode uint64 = 1 << 60
	const bodyMode uint64 = 1 << 61
	grammar.Tokenizer = editor.TokenizerFunc(func(line string, state uint64, tokens []editor.Token) ([]editor.Token, uint64) {
		if state&bodyMode == 0 && strings.TrimPrefix(line, "\uFEFF") == "---" {
			next := yamlMode
			if state&yamlMode != 0 {
				next = bodyMode
			}
			return append(tokens, editor.Token{Kind: editor.TokenMeta, End: len(line)}), next
		}
		if state&yamlMode != 0 {
			tokens, state = header.Tokenizer.Tokenize(line, state&^yamlMode, tokens)
			return tokens, yamlMode | state
		}
		tokens, state = body.Tokenizer.Tokenize(line, state&^bodyMode, tokens)
		return tokens, bodyMode | state
	})
	return &grammar
}
func (d *sourceSession) configureSyntax() {
	st := d.doc.st
	st.Buffer.SetLanguage(fileGrammar(d.key.Kind))
	t := st.Theme
	for _, item := range []struct {
		token editor.TokenKind
		color col
	}{
		{editor.TokenText, ink}, {editor.TokenHeading, pageInk}, {editor.TokenStrong, pageInk},
		{editor.TokenProperty, deep}, {editor.TokenVariable, deep}, {editor.TokenKeyword, deep},
		{editor.TokenMeta, gray}, {editor.TokenOperator, gray}, {editor.TokenPunctuation, gray},
		{editor.TokenString, ink}, {editor.TokenNumber, todayInk}, {editor.TokenConstant, colors["mint"]},
		{editor.TokenCode, deep}, {editor.TokenTag, deep}, {editor.TokenLink, colors["sky"]},
	} {
		t.Tokens[item.token].Color = writingForeground(item.color, t.Background)
	}
}
func sourceLineBounds(text string, line int) (int, int) {
	start := 0
	for i := 1; i < line; i++ {
		n := strings.IndexByte(text[start:], '\n')
		if n < 0 {
			start = len(text)
			break
		}
		start += n + 1
	}
	end, _, _ := strings.Cut(text[start:], "\n")
	return start, start + len(end)
}
func (d *sourceSession) markProblem(r *sourceCheck) {
	st := d.doc.st
	var issues []editor.Diagnostic
	if r.err != nil && r.line > 0 {
		start, end := sourceLineBounds(st.Buffer.String(), r.line)
		issues = []editor.Diagnostic{{Start: start, End: end, Message: r.err.Error(), Severity: editor.SeverityError, Source: "calx"}}
	}
	st.SetDiagnostics(st.Buffer.Version(), issues)
}
