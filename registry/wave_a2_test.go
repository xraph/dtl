package registry

import (
	"context"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/xraph/dtl/stdlib"
)

func TestWaveA2_ReturnStmtEarlyExit(t *testing.T) {
	r := newTestRegistry()
	src := "fn f(x: int) -> int:\n  if x < 0 then 0 else 1\n  return 10\n  let boom = 1 / 0\n  return boom"
	res, err := r.ExecuteInline(context.Background(), src, map[string]any{"x": int64(5)})
	if err != nil {
		t.Fatalf("return did not exit early (hit subsequent 1/0): %v", err)
	}
	if res.Value != int64(10) {
		t.Fatalf("got %v, want 10", res.Value)
	}
}

func TestWaveA2_MultiLineForAndBlockLambdasAndLetIn(t *testing.T) {
	r := newTestRegistry()

	t.Run("multiline for block executes let statements", func(t *testing.T) {
		src := "fn f(xs: int[]) -> any:\n  return for x in xs:\n    let doubled = x * 2\n    let shifted = doubled + 1\n    shifted"
		res, err := r.ExecuteInline(context.Background(), src, map[string]any{"xs": []any{int64(1), int64(2), int64(3)}})
		if err != nil {
			t.Fatalf("multiline for error: %v", err)
		}
		want := []any{int64(3), int64(5), int64(7)}
		if !reflect.DeepEqual(res.Value, want) {
			t.Fatalf("got %#v, want %#v", res.Value, want)
		}
	})

	t.Run("let..in expression inside lambda", func(t *testing.T) {
		src := `fn f(xs: int[]) -> any => map(xs, fn(x) => let y = x * 3 in y + 1)`
		res, err := r.ExecuteInline(context.Background(), src, map[string]any{"xs": []any{int64(1), int64(2), int64(3)}})
		if err != nil {
			t.Fatalf("let..in error: %v", err)
		}
		want := []any{int64(4), int64(7), int64(10)}
		if !reflect.DeepEqual(res.Value, want) {
			t.Fatalf("got %#v, want %#v", res.Value, want)
		}
	})

	t.Run("indented block lambda with let and return", func(t *testing.T) {
		src := "fn f(xs: int[]) -> any:\n  return map(xs, fn(x):\n    let a = x * 2\n    let b = a + 5\n    return b\n  )"
		res, err := r.ExecuteInline(context.Background(), src, map[string]any{"xs": []any{int64(1), int64(2), int64(3)}})
		if err != nil {
			t.Fatalf("block lambda error: %v", err)
		}
		want := []any{int64(7), int64(9), int64(11)}
		if !reflect.DeepEqual(res.Value, want) {
			t.Fatalf("got %#v, want %#v", res.Value, want)
		}
	})
}

func TestWaveA2_MatchNegativePatternsAndPipeLambda(t *testing.T) {
	r := newTestRegistry()
	src := `fn classify(n: int) -> string:
  return match n:
    when -1 => "minus_one"
    when < -10 => "very_neg"
    when -10..-2 => "neg_range"
    when _ => "other"`

	cases := map[int64]string{
		-1:  "minus_one",
		-20: "very_neg",
		-5:  "neg_range",
		3:   "other",
	}
	for in, want := range cases {
		res, err := r.ExecuteInline(context.Background(), src, map[string]any{"n": in})
		if err != nil {
			t.Fatalf("match(%d) error: %v", in, err)
		}
		if res.Value != want {
			t.Errorf("match(%d) = %v, want %q", in, res.Value, want)
		}
	}

	pipeSrc := `fn f(x: int) -> int => x | (v => v * 10) | fn(v) => v + 3`
	res, err := r.ExecuteInline(context.Background(), pipeSrc, map[string]any{"x": int64(4)})
	if err != nil {
		t.Fatalf("pipe into lambda error: %v", err)
	}
	if res.Value != int64(43) {
		t.Errorf("pipe into lambda = %v, want 43", res.Value)
	}
}

func TestWaveA2_VariadicsRecordTypedefsAndModules(t *testing.T) {
	r := newTestRegistry()

	if err := r.Register("test::join_all", `fn join_all(prefix: string, ...items: string[]) -> any => {prefix: prefix, n: len(items), items: items}`); err != nil {
		t.Fatalf("register variadic: %v", err)
	}
	if err := r.Register("test::call_var", "fn call_var() -> any:\n  use test\n  return join_all(\"p\", \"a\", \"b\", \"c\")"); err != nil {
		t.Fatalf("register caller: %v", err)
	}
	res, err := r.Execute(context.Background(), "test::call_var", nil)
	if err != nil {
		t.Fatalf("execute variadic caller: %v", err)
	}
	m, _ := res.Value.(map[string]any)
	if m["n"] != int64(3) {
		t.Errorf("variadic count = %v, want 3 (map=%#v)", m["n"], m)
	}

	// Named record typedef validation
	typedefSrc := "type Reading = record { tag: string, val: float }\nfn check(r: Reading) -> float => r.val"
	if err := r.Register("test::check", typedefSrc); err != nil {
		t.Fatalf("register typedef fn: %v", err)
	}
	if _, err := r.Execute(context.Background(), "test::check", map[string]any{"r": map[string]any{"val": 1.5}}); err == nil {
		t.Error("expected missing required field 'tag' on named typedef Reading to fail")
	}

	// Trailing garbage must fail validation
	if vr := r.Validate("fn f() -> int => 1 ) extra_garbage"); vr.Valid {
		t.Error("expected trailing tokens after function body to fail validation")
	}

	// Multi-function module with private helper fn
	moduleSrc := "fn double(x: int) -> int => x * 2\n\nfn entry(x: int) -> int => double(x) + 1"
	if err := r.Register("pkg::entry", moduleSrc); err != nil {
		t.Fatalf("register multi-fn module: %v", err)
	}
	modRes, err := r.Execute(context.Background(), "pkg::entry", map[string]any{"x": int64(5)})
	if err != nil || modRes.Value != int64(11) {
		t.Fatalf("multi-fn module = (%v, %v), want (11, nil)", modRes, err)
	}
}

func TestWaveA2_CompileTimeArityAndImplicitOwnPackNamespace(t *testing.T) {
	r := newTestRegistry()

	if vr := r.Validate("fn f() -> any => round()"); vr.Valid {
		t.Error("expected 0-arg call to round() to fail compile-time arity check")
	}
	if vr := r.Validate("fn f() -> any => round(1.2, 1, 99)"); vr.Valid {
		t.Error("expected 3-arg call to round() to fail compile-time arity check")
	}

	// Implicit own-pack namespace: app:com.muono.workpack::caller calls sibling helper without `use com.muono.workpack`
	if err := r.Register("app:com.muono.workpack::helper", `fn helper(x: int) -> int => x + 100`); err != nil {
		t.Fatalf("register helper: %v", err)
	}
	if err := r.Register("app:com.muono.workpack::caller", `fn caller(x: int) -> int => helper(x)`); err != nil {
		t.Fatalf("register caller without explicit use: %v", err)
	}
	res, err := r.Execute(context.Background(), "app:com.muono.workpack::caller", map[string]any{"x": int64(7)})
	if err != nil || res.Value != int64(107) {
		t.Fatalf("implicit own-pack call = (%v, %v), want (107, nil)", res, err)
	}
}

func TestWaveA2_TypedEqualityOptionalChainSpreadAndStdlib(t *testing.T) {
	r := newTestRegistry()

	eqCases := []struct {
		src  string
		want any
	}{
		{`fn f() -> bool => 42 == "42"`, false},
		{`fn f() -> bool => true == "true"`, false},
		{`fn f() -> bool => [1, 2] == "[1 2]"`, false},
		{`fn f() -> bool => [1, 2] == [1, 2]`, true},
		{`fn f() -> bool => {a: 1, b: "x"} == {b: "x", a: 1}`, true},
		{`fn f() -> bool => 9007199254740993 == 9007199254740992`, false},
		{`fn f() -> any => unique([1, "1", 1.0])`, []any{int64(1), "1"}},
		{`fn f(o: any) -> any => o?.a.b.c`, nil},
		{`fn f(a: any) -> any => a?.[0]?.name`, nil},
		{`fn f() -> any => let a = 1 in let base = {x: 10, y: 20} in {...base, y: 99, a}`, map[string]any{"x": int64(10), "y": int64(99), "a": int64(1)}},
		{`fn f() -> any => let xs = [2, 3] in [1, ...xs, 4]`, []any{int64(1), int64(2), int64(3), int64(4)}},
		{`fn f() -> any => append([1, 2], 3, 4)`, []any{int64(1), int64(2), int64(3), int64(4)}},
		{`fn f() -> any => [is_number(42), is_number(3.14), is_number("42"), is_number(true), is_number(null)]`, []any{true, true, false, false, false}},
		{`fn f() -> string => hash::hmac_sha256("The quick brown fox jumps over the lazy dog", "key")`, "f7bc83f430538424b13298e6aa6fb143ef4d59a14946175997479dbc2d1a3cd8"},
		{`fn f() -> string => encoding::base64url_decode("eyJhbGciOiJIUzI1NiJ9")`, `{"alg":"HS256"}`},
		{`fn f() -> string => format("2026-03-15T00:00:00Z", "YYYY-MM-DD")`, "2026-03-15"},
		{`fn f() -> any => mode([10, 2])`, int64(2)},
		{`fn f() -> any => mode([-10, -2])`, int64(-10)},
		{`fn f() -> any => [min(["cherry", "apple", "banana"]), max(["cherry", "apple", "banana"])]`, []any{"apple", "cherry"}},
		{`fn f() -> any => min_by([{k: "b"}, {k: "a"}], fn(r) => r.k)`, map[string]any{"k": "a"}},
	}

	for _, tc := range eqCases {
		res, err := r.ExecuteInline(context.Background(), tc.src, nil)
		if err != nil {
			t.Errorf("%s error: %v", tc.src, err)
			continue
		}
		if !reflect.DeepEqual(res.Value, tc.want) {
			t.Errorf("%s = %#v, want %#v", tc.src, res.Value, tc.want)
		}
	}
}

func TestWaveA2_CompileExprAndFreeIdentifiers(t *testing.T) {
	r := newTestRegistry()

	free, err := r.FreeIdentifiers(`let scale = 2 in (price * qty * scale) + round(tax, 2) + map(discounts, d => d.amount * scale)[0]`)
	if err != nil {
		t.Fatalf("FreeIdentifiers error: %v", err)
	}
	wantFree := []string{"discounts", "price", "qty", "tax"}
	if !reflect.DeepEqual(free, wantFree) {
		t.Errorf("FreeIdentifiers = %v, want %v", free, wantFree)
	}

	if _, err := r.CompileExpr("nonexistent_fn(x)"); err == nil {
		t.Error("expected CompileExpr to reject unknown functions at compile time")
	}

	ce, err := r.CompileExpr("price * qty + global.env.FEE")
	if err != nil {
		t.Fatalf("CompileExpr error: %v", err)
	}
	ctx := stdlib.WithGlobalVars(context.Background(), map[string]any{
		"env": map[string]any{"FEE": int64(5)},
	})
	// Row includes keys that are DTL keywords ("record", "in", "query") which broke synthetic fn _eval(...)
	row := map[string]any{
		"price":  int64(10),
		"qty":    int64(3),
		"record": "r1",
		"in":     "warehouse",
		"query":  "q",
	}
	got, err := ce.Eval(ctx, row)
	if err != nil {
		t.Fatalf("CompiledExpr.Eval error: %v", err)
	}
	if got != int64(35) {
		t.Errorf("CompiledExpr.Eval = %v, want 35", got)
	}
	if _, mutated := row["global"]; mutated {
		t.Error("CompiledExpr.Eval must not mutate caller row map")
	}
}

type loaderScopeKey struct{}

func TestWaveA2_SingleflightLoaderPreservesContext(t *testing.T) {
	r := newTestRegistry()
	var calls atomic.Int32
	gate := make(chan struct{})

	r.SetLoader(func(ctx context.Context, fullName string) (string, error) {
		calls.Add(1)
		<-gate
		ws, _ := ctx.Value(loaderScopeKey{}).(string)
		if ws != "ws_123" {
			t.Errorf("loader lost caller context: ws=%q, want ws_123", ws)
		}
		return `fn loaded(x: int) -> int => x + 1`, nil
	})

	ctx := context.WithValue(context.Background(), loaderScopeKey{}, "ws_123")
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cf, ok := r.GetCompiled(ctx, "pkg::loaded")
			if !ok || cf == nil {
				t.Error("expected compiled function from loader")
			}
		}()
	}
	close(gate)
	wg.Wait()

	if c := calls.Load(); c != 1 {
		t.Errorf("loader called %d times for concurrent miss, want 1 (singleflight)", c)
	}
}
