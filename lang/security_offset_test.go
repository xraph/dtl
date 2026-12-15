package lang

import "testing"

func TestNegativePositionDoesNotPanic(t *testing.T) {
	ctx := Context{}
	src := "fn f(x: int) -> int => x + 1"
	_ = Hover(src, -1, ctx)
	_ = Hover(src, -100, ctx)
	_ = Complete(src, -1, ctx)
	_ = Complete(src, -100, ctx)
}
