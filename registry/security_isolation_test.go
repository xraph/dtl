package registry

import (
	"context"
	"testing"

	"github.com/xraph/dtl/stdlib"
)

func TestExecute_DoesNotMutateCallerArgsMap(t *testing.T) {
	r := newTestRegistry()
	if err := r.Register("test::with_global", `fn with_global(x: int) -> any => {x: x, v: global.env.SECRET_KEY}`); err != nil {
		t.Fatalf("register error: %v", err)
	}

	ctx := stdlib.WithGlobalVars(context.Background(), map[string]any{
		"env":     map[string]any{"SECRET_KEY": "top_secret"},
		"secrets": map[string]any{"API_TOKEN": "do_not_leak"},
	})
	callerArgs := map[string]any{"x": int64(42)}

	res, err := r.Execute(ctx, "test::with_global", callerArgs)
	if err != nil {
		t.Fatalf("execute error: %v", err)
	}
	if _, leaked := callerArgs["global"]; leaked {
		t.Fatal("Execute mutated caller's args map and leaked global vars/secrets into it")
	}
	m, _ := res.Value.(map[string]any)
	if m["v"] != "top_secret" {
		t.Errorf("got %v, want 'top_secret'", m["v"])
	}
}
