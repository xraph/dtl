package stdlib

import (
	"context"
	"testing"
	"time"

	"github.com/xraph/dtl/executor"
	"github.com/xraph/dtl/parser"
)

// evalWithStdlib runs src through a real executor, so the test sees the same
// argument handling a host query does, not just the builtin in isolation.
func evalWithStdlib(t *testing.T, src string, vars map[string]any) any {
	t.Helper()
	expr, errs := parser.ParseExpression(src)
	if len(errs) > 0 {
		t.Fatalf("parse %q: %v", src, errs)
	}
	ex := executor.New(setup(), nil, executor.ExecConfig{Timeout: 5 * time.Second, MaxDepth: 100})
	got, err := ex.ExecuteExpr(context.Background(), expr, vars)
	if err != nil {
		t.Fatalf("execute %q: %v", src, err)
	}
	return got
}

// Postgres int4 and float4 columns arrive as int32 and float32. as_int and
// as_float used to read them as 0, and abs turned every integer into a float.
func TestBuiltins_narrowNumbers(t *testing.T) {
	tests := []struct {
		name string
		expr string
		vars map[string]any
		want any
	}{
		{"as_int int32", "as_int(n)", map[string]any{"n": int32(-12)}, int64(-12)},
		{"to_int int32", "to_int(n)", map[string]any{"n": int32(7)}, int64(7)},
		{"as_int float32", "as_int(f)", map[string]any{"f": float32(2.75)}, int64(2)},
		{"as_float int32", "as_float(n)", map[string]any{"n": int32(-12)}, -12.0},
		{"as_float uint16", "as_float(n)", map[string]any{"n": uint16(3)}, 3.0},
		{"as_float float32", "as_float(f)", map[string]any{"f": float32(0.1)}, 0.1},
		{"to_string int32", "to_string(n)", map[string]any{"n": int32(-12)}, "-12"},
		{"as_string float32", "as_string(f)", map[string]any{"f": float32(2)}, "2.0"},
		{"abs int32", "abs(n)", map[string]any{"n": int32(-12)}, int64(12)},
		{"abs int64 literal", "abs(-12)", nil, int64(12)},
		{"abs float", "abs(-1.5)", nil, 1.5},
		{"abs prints as an int", "to_string(abs(n))", map[string]any{"n": int32(-12)}, "12"},
		{"type_of int32", "type_of(n)", map[string]any{"n": int32(1)}, "int"},
		{"type_of float32", "type_of(f)", map[string]any{"f": float32(1)}, "float"},
		{
			"compute without the string round-trip",
			`if days_remaining < 0 then abs(days_remaining) else 0`,
			map[string]any{"days_remaining": int32(-4)},
			int64(4),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := evalWithStdlib(t, tt.expr, tt.vars)
			if got != tt.want {
				t.Fatalf("%s = %v (%T), want %v (%T)", tt.expr, got, got, tt.want, tt.want)
			}
		})
	}
}

// The builtins are also called directly by hosts, past the executor's
// argument normalisation, so the conversions must hold on their own.
func TestAsIntAsFloat_directInt32(t *testing.T) {
	m := setup()
	if got := callBuiltin(t, m, "as_int", int32(-12)); got != int64(-12) {
		t.Fatalf("as_int(int32(-12)) = %v (%T)", got, got)
	}
	if got := callBuiltin(t, m, "as_float", int32(-12)); got != -12.0 {
		t.Fatalf("as_float(int32(-12)) = %v (%T)", got, got)
	}
	if got := callBuiltin(t, m, "abs", int32(-12)); got != int64(12) {
		t.Fatalf("abs(int32(-12)) = %v (%T)", got, got)
	}
}
