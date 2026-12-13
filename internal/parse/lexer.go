// Package parse implements the SQL grammar from chapter 9 of SimpleDB.
package parse

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// BadSyntaxError replaces Java's BadSyntaxException. Position is a zero-based
// character offset in the input, rather than a byte offset.
type BadSyntaxError struct {
	Position int
	Message  string
}

func (e *BadSyntaxError) Error() string {
	return fmt.Sprintf("bad syntax at character %d: %s", e.Position, e.Message)
}

type tokenKind int

const (
	endToken tokenKind = iota
	delimToken
	intToken
	stringToken
	wordToken
)

// Lexer keeps one token of lookahead. Match methods never consume a token;
// Eat methods check its type, return its value, and advance to the next token.
type Lexer struct {
	input      []rune
	pos, start int
	kind       tokenKind
	value      string
	integer    int32
	err        error
}

func NewLexer(input string) *Lexer {
	l := &Lexer{input: []rune(input)}
	l.nextToken()
	return l
}

func isKeyword(word string) bool {
	switch word {
	case "select", "from", "where", "and", "insert", "into", "values",
		"delete", "update", "set", "create", "table", "int", "varchar",
		"view", "as", "index", "on":
		return true
	}
	return false
}

func (l *Lexer) MatchDelim(d rune) bool {
	return l.err == nil && l.kind == delimToken && l.value == string(d)
}
func (l *Lexer) MatchIntConstant() bool    { return l.err == nil && l.kind == intToken }
func (l *Lexer) MatchStringConstant() bool { return l.err == nil && l.kind == stringToken }
func (l *Lexer) MatchKeyword(word string) bool {
	return l.err == nil && l.kind == wordToken && isKeyword(l.value) && l.value == word
}
func (l *Lexer) MatchID() bool {
	return l.err == nil && l.kind == wordToken && !isKeyword(l.value)
}
func (l *Lexer) MatchEOF() bool { return l.err == nil && l.kind == endToken }

func (l *Lexer) expected(want string) error {
	if l.err != nil {
		return l.err
	}
	found := strconv.Quote(l.value)
	if l.kind == endToken {
		found = "end of input"
	}
	return &BadSyntaxError{l.start, "expected " + want + ", found " + found}
}

func (l *Lexer) EatDelim(d rune) error {
	if !l.MatchDelim(d) {
		return l.expected(strconv.QuoteRune(d))
	}
	l.nextToken()
	return l.err
}

func (l *Lexer) EatIntConstant() (int32, error) {
	if !l.MatchIntConstant() {
		return 0, l.expected("integer constant")
	}
	value := l.integer
	l.nextToken()
	return value, l.err
}

func (l *Lexer) EatStringConstant() (string, error) {
	if !l.MatchStringConstant() {
		return "", l.expected("string constant")
	}
	value := l.value
	l.nextToken()
	return value, l.err
}

func (l *Lexer) EatKeyword(word string) error {
	if !l.MatchKeyword(word) {
		return l.expected(word)
	}
	l.nextToken()
	return l.err
}

func (l *Lexer) EatID() (string, error) {
	if !l.MatchID() {
		return "", l.expected("identifier")
	}
	value := l.value
	l.nextToken()
	return value, l.err
}

func isDigit(r rune) bool   { return r >= '0' && r <= '9' }
func isIDStart(r rune) bool { return r == '_' || unicode.IsLetter(r) }

func (l *Lexer) nextToken() {
	if l.err != nil {
		return
	}
	for l.pos < len(l.input) && unicode.IsSpace(l.input[l.pos]) {
		l.pos++
	}
	l.start = l.pos
	l.value = ""
	l.kind = endToken
	if l.pos == len(l.input) {
		return
	}
	r := l.input[l.pos]
	l.pos++
	switch {
	case isIDStart(r):
		for l.pos < len(l.input) && (isIDStart(l.input[l.pos]) || isDigit(l.input[l.pos])) {
			l.pos++
		}
		l.kind = wordToken
		l.value = strings.ToLower(string(l.input[l.start:l.pos]))
	case isDigit(r) || (r == '-' && l.pos < len(l.input) && isDigit(l.input[l.pos])):
		for l.pos < len(l.input) && isDigit(l.input[l.pos]) {
			l.pos++
		}
		l.kind = intToken
		l.value = string(l.input[l.start:l.pos])
		n, err := strconv.ParseInt(l.value, 10, 32)
		if err != nil {
			l.err = &BadSyntaxError{l.start, "integer constant out of int32 range"}
			return
		}
		l.integer = int32(n)
	case r == '\'':
		l.kind = stringToken
		var value strings.Builder
		for l.pos < len(l.input) {
			r = l.input[l.pos]
			l.pos++
			if r == '\'' {
				if l.pos == len(l.input) || l.input[l.pos] != '\'' {
					l.value = value.String()
					return
				}
				// SQL escapes a quote by doubling it: 'O''Brien'.
				l.pos++
			}
			value.WriteRune(r)
		}
		l.err = &BadSyntaxError{l.start, "unterminated string constant"}
	default:
		l.kind = delimToken
		l.value = string(r)
	}
}
