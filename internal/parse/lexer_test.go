package parse_test

import (
	"errors"
	"testing"

	"example.com/simpledb/internal/parse"
)

func TestLexerTokens(t *testing.T) {
	l := parse.NewLexer(" SELECT Student_1, -2147483648, 2147483647, 'O''Brien 東京', '' \n")
	if !l.MatchKeyword("select") || !l.MatchKeyword("select") || l.MatchID() {
		t.Fatal("keyword lookahead failed")
	}
	if err := l.EatKeyword("select"); err != nil {
		t.Fatal(err)
	}
	if got, err := l.EatID(); err != nil || got != "student_1" {
		t.Fatalf("identifier = %q, %v", got, err)
	}
	for _, want := range []int32{-2147483648, 2147483647} {
		if err := l.EatDelim(','); err != nil {
			t.Fatal(err)
		}
		if got, err := l.EatIntConstant(); err != nil || got != want {
			t.Fatalf("integer = %d, %v; want %d", got, err, want)
		}
	}
	for _, want := range []string{"O'Brien 東京", ""} {
		if err := l.EatDelim(','); err != nil {
			t.Fatal(err)
		}
		if got, err := l.EatStringConstant(); err != nil || got != want {
			t.Fatalf("string = %q, %v; want %q", got, err, want)
		}
	}
	if !l.MatchEOF() {
		t.Fatal("expected EOF")
	}
	if _, err := l.EatID(); err == nil {
		t.Fatal("identifier accepted at EOF")
	}
}

func TestLexerMismatchDoesNotConsume(t *testing.T) {
	l := parse.NewLexer("  abc")
	_, err := l.EatIntConstant()
	var syntax *parse.BadSyntaxError
	if !errors.As(err, &syntax) || syntax.Position != 2 {
		t.Fatalf("expected syntax error at 2, got %v", err)
	}
	if got, err := l.EatID(); err != nil || got != "abc" {
		t.Fatalf("identifier was consumed: %q, %v", got, err)
	}
}

func TestLexerStringPreservation(t *testing.T) {
	for _, want := range []string{"SELECT", "a\nb\tc", `C:\tmp`, "'", "日本語"} {
		// Constant.String and the lexer must agree on quoting, including backslashes.
		quoted := "'"
		for _, r := range want {
			quoted += string(r)
			if r == '\'' {
				quoted += "'"
			}
		}
		quoted += "'"
		got, err := parse.NewLexer(quoted).EatStringConstant()
		if err != nil || got != want {
			t.Fatalf("%q: got %q, %v", want, got, err)
		}
	}
}
