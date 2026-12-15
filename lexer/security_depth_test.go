package lexer

import (
	"strings"
	"testing"
)

func TestLexer_DeepInterpolationDepthCap(t *testing.T) {
	// Build 100 nested string interpolations: "{ "{ ... }" }"
	var sb strings.Builder
	const depth = 100
	for range depth {
		sb.WriteString(`"{`)
	}
	sb.WriteString(`1`)
	for range depth {
		sb.WriteString(`}"`)
	}
	_, errs := Tokenize(sb.String())
	if len(errs) == 0 {
		t.Fatal("expected lex error for excessive string interpolation nesting, got none")
	}
}
