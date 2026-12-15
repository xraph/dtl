package lexer

import "testing"

func TestLexer_ScientificNotationFloats(t *testing.T) {
	cases := []struct {
		src  string
		want string
	}{
		{"1e-4", "1e-4"},
		{"1E4", "1E4"},
		{"2.5e+6", "2.5e+6"},
		{"3.14E-2", "3.14E-2"},
	}
	for _, tc := range cases {
		tokens, errs := Tokenize(tc.src)
		if len(errs) > 0 {
			t.Fatalf("Tokenize(%q) errors: %v", tc.src, errs)
		}
		if len(tokens) != 2 || tokens[0].Type != TokenFloat || tokens[0].Val != tc.want {
			t.Errorf("Tokenize(%q) = %+v, want single TokenFloat(%q)", tc.src, tokens, tc.want)
		}
	}
}

func TestLexer_UTF8MultibyteIdentifiers(t *testing.T) {
	tokens, errs := Tokenize("let café = Δx + 1")
	if len(errs) > 0 {
		t.Fatalf("Tokenize UTF-8 ident errors: %v", errs)
	}
	var idents []string
	for _, tok := range tokens {
		if tok.Type == TokenIdent {
			idents = append(idents, tok.Val)
		}
	}
	if len(idents) != 2 || idents[0] != "café" || idents[1] != "Δx" {
		t.Fatalf("expected identifiers [café Δx], got %v", idents)
	}
}
