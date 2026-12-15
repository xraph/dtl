package executor

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/xraph/dtl/ast"
	"github.com/xraph/dtl/capability"
	"github.com/xraph/dtl/parser"
)

func TestUseResolvedBuiltinEnforcesArity(t *testing.T) {
	builtins := map[string]*BuiltinFunc{
		"json::parse": {
			Name:    "json::parse",
			MinArgs: 1,
			MaxArgs: 1,
			Fn: func(args []any) (any, error) {
				// Will panic if arity was not checked by executor.
				return args[0], nil
			},
		},
	}
	ex := New(builtins, nil, ExecConfig{Timeout: time.Second, MaxDepth: 50})

	// Too few args via `use json`
	fnTooFew, errs := parser.Parse("fn f() -> any:\n  use json\n  return parse()")
	if len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}
	_, err := ex.Execute(context.Background(), &CompiledFunction{Name: "f", AST: fnTooFew}, nil)
	if err == nil || !strings.Contains(err.Error(), "expected at least 1") {
		t.Fatalf("expected MinArgs error for use-resolved builtin, got: %v", err)
	}

	// Too many args via `use json`
	fnTooMany, errs := parser.Parse("fn f() -> any:\n  use json\n  return parse(\"a\", \"b\")")
	if len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}
	_, err = ex.Execute(context.Background(), &CompiledFunction{Name: "f", AST: fnTooMany}, nil)
	if err == nil || !strings.Contains(err.Error(), "expected at most 1") {
		t.Fatalf("expected MaxArgs error for use-resolved builtin, got: %v", err)
	}
}

type nonCatchableQuotaErr struct{}

func (nonCatchableQuotaErr) Error() string      { return "execution quota exceeded" }
func (nonCatchableQuotaErr) NonCatchable() bool { return true }

func TestTryDoesNotCatchControlErrors(t *testing.T) {
	t.Run("ErrMaxDepth not caught by try-catch", func(t *testing.T) {
		fnAST, errs := parser.Parse("fn bomb(n: int) -> int => (try bomb(n + 1) catch 1) + (try bomb(n + 1) catch 1)")
		if len(errs) > 0 {
			t.Fatalf("parse errors: %v", errs)
		}
		lookup := &mockLookup{
			fns: map[string]*CompiledFunction{
				"bomb": {Name: "bomb", AST: fnAST},
			},
		}
		ex := New(nil, lookup, ExecConfig{Timeout: 2 * time.Second, MaxDepth: 8})
		_, err := ex.Execute(context.Background(), &CompiledFunction{Name: "bomb", AST: fnAST}, map[string]any{"n": int64(0)})
		if !errors.Is(err, ErrMaxDepth) {
			t.Fatalf("expected ErrMaxDepth to propagate through try/catch, got: %v", err)
		}
	})

	t.Run("context.Canceled not caught by bare try", func(t *testing.T) {
		builtins := map[string]*BuiltinFunc{
			"cancel_op": {
				Name:    "cancel_op",
				MinArgs: 0,
				MaxArgs: 0,
				CtxFn: func(_ context.Context, _ []any) (any, error) {
					return nil, context.Canceled
				},
			},
		}
		fnAST, errs := parser.Parse("fn f() -> any => try cancel_op()")
		if len(errs) > 0 {
			t.Fatalf("parse errors: %v", errs)
		}
		ex := New(builtins, nil, ExecConfig{Timeout: time.Second, MaxDepth: 50})
		_, err := ex.Execute(context.Background(), &CompiledFunction{Name: "f", AST: fnAST}, nil)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled to propagate through try, got: %v", err)
		}
	})

	t.Run("NonCatchable host quota error not caught by try", func(t *testing.T) {
		builtins := map[string]*BuiltinFunc{
			"quota_op": {
				Name:    "quota_op",
				MinArgs: 0,
				MaxArgs: 0,
				Fn: func(_ []any) (any, error) {
					return nil, nonCatchableQuotaErr{}
				},
			},
		}
		fnAST, errs := parser.Parse("fn f() -> any => try quota_op() catch \"swallowed\"")
		if len(errs) > 0 {
			t.Fatalf("parse errors: %v", errs)
		}
		ex := New(builtins, nil, ExecConfig{Timeout: time.Second, MaxDepth: 50})
		_, err := ex.Execute(context.Background(), &CompiledFunction{Name: "f", AST: fnAST}, nil)
		if err == nil || !strings.Contains(err.Error(), "quota exceeded") {
			t.Fatalf("expected NonCatchable error to propagate through try, got: %v", err)
		}
	})
}

type principalKey struct{}

func TestLambdaClosurePreservesLexicalCapabilityOnDirectCall(t *testing.T) {
	builtins := map[string]*BuiltinFunc{
		"who": {
			Name:    "who",
			MinArgs: 0,
			MaxArgs: 0,
			CtxFn: func(ctx context.Context, _ []any) (any, error) {
				p, _ := ctx.Value(principalKey{}).(string)
				return p, nil
			},
		},
		"run_hof": {
			Name:    "run_hof",
			MinArgs: 1,
			MaxArgs: 1,
			Fn: func(args []any) (any, error) {
				return CallLambda(context.Background(), args[0], nil, time.Time{}, 0)
			},
		},
	}

	makeCbAST, errs := parser.Parse("fn make_cb() -> any => () => who()")
	if len(errs) > 0 {
		t.Fatalf("parse make_cb: %v", errs)
	}
	callerAST, errs := parser.Parse("fn run() -> any:\n  let cb = make_cb()\n  return {direct: cb(), hof: run_hof(cb)}")
	if len(errs) > 0 {
		t.Fatalf("parse run: %v", errs)
	}

	lookup := &mockLookup{
		fns: map[string]*CompiledFunction{
			"make_cb": {Name: "app:untrusted::make_cb", AST: makeCbAST},
			"run":     {Name: "app:privileged::run", AST: callerAST},
		},
	}

	ctx := capability.WithInterceptor(context.Background(), func(c context.Context, fnName string) context.Context {
		return context.WithValue(c, principalKey{}, fnName)
	})
	// Enter the top-level privileged caller context.
	ctx = capability.Enter(ctx, "app:privileged::run")

	ex := New(builtins, lookup, ExecConfig{Timeout: time.Second, MaxDepth: 50})
	got, err := ex.Execute(ctx, lookup.fns["run"], nil)
	if err != nil {
		t.Fatalf("execute error: %v", err)
	}
	m, ok := got.(map[string]any)
	if !ok {
		t.Fatalf("expected map result, got %T", got)
	}
	if m["direct"] != "app:untrusted::make_cb" {
		t.Errorf("direct lambda call escalated authority to %q, want %q", m["direct"], "app:untrusted::make_cb")
	}
	if m["hof"] != "app:untrusted::make_cb" {
		t.Errorf("hof lambda call got %q, want %q", m["hof"], "app:untrusted::make_cb")
	}
}

func TestZeroExecConfigBoundsMaxDepth(t *testing.T) {
	fnAST, errs := parser.Parse("fn recurse(n: int) -> int => recurse(n + 1)")
	if len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}
	lookup := &mockLookup{
		fns: map[string]*CompiledFunction{
			"recurse": {Name: "recurse", AST: fnAST},
		},
	}
	// Zero-value ExecConfig{} must bound recursion safely instead of overflowing the Go stack.
	ex := New(nil, lookup, ExecConfig{})
	_, err := ex.Execute(context.Background(), lookup.fns["recurse"], map[string]any{"n": int64(0)})
	if !errors.Is(err, ErrMaxDepth) {
		t.Fatalf("expected ErrMaxDepth from zero-value ExecConfig, got: %v", err)
	}
}

func TestMaxStepsEnforced(t *testing.T) {
	fnAST, errs := parser.Parse("fn f(xs: any) -> any => for x in xs: x + 1")
	if len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}
	xs := make([]any, 1000)
	for i := range xs {
		xs[i] = int64(i)
	}
	ex := New(nil, nil, ExecConfig{MaxSteps: 100})
	_, err := ex.Execute(context.Background(), &CompiledFunction{Name: "f", AST: fnAST}, map[string]any{"xs": xs})
	if !errors.Is(err, ErrMaxSteps) {
		t.Fatalf("expected ErrMaxSteps, got: %v", err)
	}
}

func TestStringConcatMaxBytesCap(t *testing.T) {
	// 26 doublings of a 1-byte string = 64 MiB (> MaxStringBytes 16 MiB).
	var sb strings.Builder
	sb.WriteString("fn f() -> string:\n  let s0 = \"a\"\n")
	for i := 1; i <= 26; i++ {
		sb.WriteString("  let s")
		sb.WriteString(ToString(int64(i)))
		sb.WriteString(" = s")
		sb.WriteString(ToString(int64(i - 1)))
		sb.WriteString(" + s")
		sb.WriteString(ToString(int64(i - 1)))
		sb.WriteString("\n")
	}
	sb.WriteString("  return s26")

	fnAST, errs := parser.Parse(sb.String())
	if len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}
	ex := New(nil, nil, ExecConfig{Timeout: 2 * time.Second})
	_, err := ex.Execute(context.Background(), &CompiledFunction{Name: "f", AST: fnAST}, nil)
	if err == nil || !strings.Contains(err.Error(), "string length") {
		t.Fatalf("expected string length cap error, got: %v", err)
	}
}

func TestDebugEntriesCapped(t *testing.T) {
	fnAST := &ast.FnAST{
		Params: []ast.ParamNode{{Name: "xs"}},
		Body: []ast.StmtNode{
			&ast.ExprStmt{
				Expr: &ast.ForExpr{
					Variable: "x",
					Iterable: &ast.IdentExpr{Name: "xs"},
					Body:     &ast.FnCallExpr{Name: "debug", Args: []ast.ExprNode{&ast.IdentExpr{Name: "x"}}},
				},
			},
		},
	}
	xs := make([]any, 2500)
	for i := range xs {
		xs[i] = int64(i)
	}
	ex := New(nil, nil, ExecConfig{Timeout: 2 * time.Second})
	_, logs, err := ex.ExecuteWithDebug(context.Background(), &CompiledFunction{Name: "f", AST: fnAST}, map[string]any{"xs": xs})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(logs) > MaxDebugEntries {
		t.Fatalf("debug entries grew unbounded to %d, want <= %d", len(logs), MaxDebugEntries)
	}
}
