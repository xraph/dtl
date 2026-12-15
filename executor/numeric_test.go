package executor

import (
	"math"
	"testing"
)

func TestNormalizeNumber_widths(t *testing.T) {
	tests := []struct {
		name   string
		in     any
		want   any
		wantOK bool
	}{
		{"int64 unchanged", int64(-7), int64(-7), true},
		{"float64 unchanged", 2.5, 2.5, true},
		{"int", int(-7), int64(-7), true},
		{"int8", int8(-7), int64(-7), true},
		{"int16", int16(-7), int64(-7), true},
		{"int32", int32(-7), int64(-7), true},
		{"uint", uint(7), int64(7), true},
		{"uint8", uint8(7), int64(7), true},
		{"uint16", uint16(7), int64(7), true},
		{"uint32", uint32(7), int64(7), true},
		{"uint64 in range", uint64(7), int64(7), true},
		{"uint64 past int64", uint64(math.MaxUint64), float64(math.MaxUint64), true},
		{"float32 keeps its decimal", float32(0.1), 0.1, true},
		{"string passes through", "7", "7", false},
		{"bool passes through", true, true, false},
		{"nil passes through", nil, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := NormalizeNumber(tt.in)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if got != tt.want {
				t.Fatalf("got %v (%T), want %v (%T)", got, got, tt.want, tt.want)
			}
		})
	}
}

// A Postgres int4 column reaches DTL as int32. Before NormalizeNumber the
// comparison failed with "cannot compare int32 and int64 with <".
func TestExecute_int32Comparison(t *testing.T) {
	tests := []struct {
		name string
		expr string
		vars map[string]any
		want any
	}{
		{"less than literal", "n < 0", map[string]any{"n": int32(-3)}, true},
		{"greater than literal", "n > 0", map[string]any{"n": int32(-3)}, false},
		{"equal literal", "n == 12", map[string]any{"n": int32(12)}, true},
		{"not equal literal", "n != 12", map[string]any{"n": int32(12)}, false},
		{"against float", "n <= 2.5", map[string]any{"n": int32(2)}, true},
		{"two narrow widths", "a < b", map[string]any{"a": int16(1), "b": uint32(2)}, true},
		{"float32 against literal", "f >= 0.1", map[string]any{"f": float32(0.1)}, true},
		{
			"the cip-evidence compute",
			`if days_remaining < 0 then "overdue" else "ok"`,
			map[string]any{"days_remaining": int32(-4)},
			"overdue",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := evalExpr(t, tt.expr, tt.vars)
			if got != tt.want {
				t.Fatalf("%s = %v (%T), want %v", tt.expr, got, got, tt.want)
			}
		})
	}
}

func TestExecute_int32Arithmetic(t *testing.T) {
	tests := []struct {
		name string
		expr string
		vars map[string]any
		want any
	}{
		{"add literal", "n + 1", map[string]any{"n": int32(41)}, int64(42)},
		{"subtract", "n - m", map[string]any{"n": int32(10), "m": int8(3)}, int64(7)},
		{"multiply", "n * 2", map[string]any{"n": int32(-6)}, int64(-12)},
		{"integer divide", "n / 3", map[string]any{"n": int32(10)}, int64(3)},
		{"modulo", "n % 3", map[string]any{"n": int32(10)}, int64(1)},
		{"mixed with float", "n * 0.5", map[string]any{"n": int32(5)}, 2.5},
		{"negate", "-n", map[string]any{"n": int32(5)}, int64(-5)},
		{"unsigned", "n + 1", map[string]any{"n": uint16(9)}, int64(10)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := evalExpr(t, tt.expr, tt.vars)
			if got != tt.want {
				t.Fatalf("%s = %v (%T), want %v (%T)", tt.expr, got, got, tt.want, tt.want)
			}
		})
	}
}

func TestExecute_int32DivisionByZero(t *testing.T) {
	err := evalExprError(t, "n / z", map[string]any{"n": int32(1), "z": int32(0)})
	if err == nil {
		t.Fatal("expected division by zero")
	}
}

func TestToHelpers_narrowNumbers(t *testing.T) {
	tests := []struct {
		name       string
		in         any
		wantInt    int64
		wantFloat  float64
		wantBool   bool
		wantString string
	}{
		{"int32 negative", int32(-12), -12, -12, true, "-12"},
		{"int32 zero", int32(0), 0, 0, false, "0"},
		{"int zero", int(0), 0, 0, false, "0"},
		{"uint8", uint8(200), 200, 200, true, "200"},
		{"float32 whole", float32(3), 3, 3, true, "3.0"},
		{"float32 fraction", float32(1.5), 1, 1.5, true, "1.5"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ToInt(tt.in); got != tt.wantInt {
				t.Errorf("ToInt = %d, want %d", got, tt.wantInt)
			}
			if got := ToFloat(tt.in); got != tt.wantFloat {
				t.Errorf("ToFloat = %v, want %v", got, tt.wantFloat)
			}
			if got := ToBool(tt.in); got != tt.wantBool {
				t.Errorf("ToBool = %v, want %v", got, tt.wantBool)
			}
			if got := ToString(tt.in); got != tt.wantString {
				t.Errorf("ToString = %q, want %q", got, tt.wantString)
			}
		})
	}
}

func TestOrder_int32SortsAsNumber(t *testing.T) {
	if got := Order(int32(2), int64(10)); got >= 0 {
		t.Fatalf("Order(int32(2), int64(10)) = %d, want negative", got)
	}
	if got := Order(int32(5), "a"); got >= 0 {
		t.Fatalf("Order(int32(5), \"a\") = %d, want a number before a string", got)
	}
}
