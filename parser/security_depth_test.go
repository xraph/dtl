package parser

import (
	"strings"
	"testing"
)

func TestParser_DeepExpressionNestingCap(t *testing.T) {
	const depth = 400
	src := "fn f() -> int => " + strings.Repeat("(", depth) + "1" + strings.Repeat(")", depth)
	_, errs := Parse(src)
	if len(errs) == 0 {
		t.Fatal("expected parse error for excessive expression nesting depth, got none")
	}
}
