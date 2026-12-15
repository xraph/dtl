package stdlib

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestRangeAndSeq_SignedOverflowDoesNotPanic(t *testing.T) {
	m := setup()
	if err := callBuiltinError(t, m, "range", int64(-5_000_000_000_000_000_000), int64(5_000_000_000_000_000_000)); err == nil {
		t.Error("expected oversized signed-overflow range to return an error")
	}
	if err := callBuiltinError(t, m, "seq", int64(-5_000_000_000_000_000_000), int64(5_000_000_000_000_000_000), int64(1)); err == nil {
		t.Error("expected oversized signed-overflow seq to return an error")
	}
}

func TestTopN_NonPositiveDoesNotPanic(t *testing.T) {
	m := setup()
	for _, n := range []int64{-5, -1, 0} {
		got, ok := callBuiltin(t, m, "top_n", []any{int64(3), int64(1), int64(2)}, n).([]any)
		if !ok || len(got) != 0 {
			t.Errorf("top_n(..., %d) = %#v, want empty slice", n, got)
		}
	}
}

func TestSubstr_NegativeAndOverflowLength(t *testing.T) {
	m := setup()
	if got := callBuiltin(t, m, "substr", "hello", int64(2), int64(-5)); got != "" {
		t.Errorf("substr(\"hello\", 2, -5) = %#v, want \"\"", got)
	}
	if got := callBuiltin(t, m, "substr", "hello", int64(2), int64(math.MaxInt64)); got != "llo" {
		t.Errorf("substr(\"hello\", 2, MaxInt64) = %#v, want \"llo\"", got)
	}
}

func TestPadAndTruncate_BoundsAndNegativeLengths(t *testing.T) {
	m := setup()
	if got := callBuiltin(t, m, "pad_left", "hi", int64(-2)); got != "" {
		t.Errorf("pad_left(\"hi\", -2) = %#v, want \"\"", got)
	}
	if got := callBuiltin(t, m, "pad_right", "hi", int64(-2)); got != "" {
		t.Errorf("pad_right(\"hi\", -2) = %#v, want \"\"", got)
	}
	if got := callBuiltin(t, m, "truncate", "hello world", int64(-3)); got != "" {
		t.Errorf("truncate(\"hello world\", -3) = %#v, want \"\"", got)
	}
	if err := callBuiltinError(t, m, "pad_left", "hi", int64(50_000_000)); err == nil {
		t.Error("expected oversized pad_left to return an error")
	}
	if err := callBuiltinError(t, m, "pad_right", "hi", int64(50_000_000)); err == nil {
		t.Error("expected oversized pad_right to return an error")
	}
	if err := callBuiltinError(t, m, "repeat", "abcd", int64(10_000_000)); err == nil {
		t.Error("expected oversized repeat to return an error")
	}
	if err := callBuiltinError(t, m, "repeat", "a", int64(math.MaxInt64)); err == nil {
		t.Error("expected MaxInt64 repeat to return an error")
	}
}

func TestRandomInt_FullInt64SpanDoesNotPanic(t *testing.T) {
	m := setup()
	_ = callBuiltin(t, m, "random_int", int64(0), int64(math.MaxInt64))
	_ = callBuiltin(t, m, "random_int", int64(math.MinInt64), int64(math.MaxInt64))
}

func TestGCD_MinInt64(t *testing.T) {
	m := setup()
	got := callBuiltin(t, m, "gcd", int64(math.MinInt64), int64(4))
	if got != int64(4) {
		t.Errorf("gcd(MinInt64, 4) = %#v, want 4", got)
	}
}

func TestHistogramAndWindows_Bounds(t *testing.T) {
	m := setup()
	if err := callBuiltinError(t, m, "histogram", []any{1.0, 2.0, 3.0}, int64(100_000)); err == nil {
		t.Error("expected oversized histogram bins to return an error")
	}
	arr := make([]any, 50_000)
	if err := callBuiltinError(t, m, "windows", arr, int64(25_000)); err == nil {
		t.Error("expected oversized windows allocation to return an error")
	}
}

func TestFormatting_DecimalsBoundsAndNegativeCurrency(t *testing.T) {
	m := setup()
	if err := callBuiltinError(t, m, "format_number", 1.23, int64(1_000_000)); err == nil {
		t.Error("expected oversized format_number decimals to return an error")
	}
	if err := callBuiltinError(t, m, "format_percent", 0.5, int64(1_000_000)); err == nil {
		t.Error("expected oversized format_percent decimals to return an error")
	}
	got := callBuiltin(t, m, "format_currency", -1234.50, "USD")
	if got != "-$1,234.50" {
		t.Errorf("format_currency(-1234.50, USD) = %q, want %q", got, "-$1,234.50")
	}
}

func TestJSON_StrictTrailingDepthAndDAGBounds(t *testing.T) {
	m := setup()
	for _, bad := range []string{"123}", "123]", "true false", `{"a":1}}`} {
		if err := callBuiltinError(t, m, "json::parse", bad); err == nil {
			t.Errorf("json::parse(%q) should have failed on trailing tokens", bad)
		}
		if valid := callBuiltin(t, m, "json::is_valid", bad); valid != false {
			t.Errorf("json::is_valid(%q) = %v, want false", bad, valid)
		}
	}

	if err := callBuiltinError(t, m, "json::stringify", map[string]any{"a": 1}, int64(1000)); err == nil {
		t.Error("expected oversized json::stringify indent to return an error")
	}

	// Build a 25-level shared DAG ("billion laughs" pointer graph -> 2^25 nodes).
	var node any = "leaf-value-padding"
	for range 25 {
		node = map[string]any{"l": node, "r": node}
	}
	if err := callBuiltinError(t, m, "json::stringify", node); err == nil {
		t.Error("expected DAG amplification in json::stringify to hit output size limit")
	}
}

func TestPathAndDeepMerge_RecursionDepthBounds(t *testing.T) {
	m := setup()
	deepPath := strings.Repeat("a.", 100) + "b"
	if err := callBuiltinError(t, m, "path::set", map[string]any{}, deepPath, int64(1)); err == nil {
		t.Error("expected deep path::set to return an error")
	}
	if err := callBuiltinError(t, m, "path::delete", map[string]any{"a": map[string]any{}}, deepPath); err == nil {
		t.Error("expected deep path::delete to return an error")
	}

	// Build 80-deep nested object.
	var deepObj map[string]any = map[string]any{"leaf": int64(1)}
	for range 80 {
		deepObj = map[string]any{"a": deepObj}
	}
	if err := callBuiltinError(t, m, "path::flatten", deepObj); err == nil {
		t.Error("expected deep path::flatten to return an error")
	}
	if err := callBuiltinError(t, m, "deep_merge", deepObj, deepObj); err == nil {
		t.Error("expected deep deep_merge to return an error")
	}
}

func TestBusinessDaysBetween_ClosedFormFastAndExact(t *testing.T) {
	m := setup()
	// Verify closed-form matches day-by-day reference for every start/end offset in 0..30 days across all 7 weekdays.
	base := time.Date(2026, 1, 5, 9, 30, 0, 0, time.UTC) // Monday
	refCount := func(s, e time.Time) int64 {
		var c int64
		for cur := s; cur.Before(e); cur = cur.AddDate(0, 0, 1) {
			if wd := cur.Weekday(); wd != time.Saturday && wd != time.Sunday {
				c++
			}
		}
		return c
	}
	for startOff := 0; startOff < 7; startOff++ {
		s := base.AddDate(0, 0, startOff)
		for span := -3; span <= 25; span++ {
			e := s.AddDate(0, 0, span)
			// Also test partial-day timestamps!
			ePartial := e.Add(4 * time.Hour)
			for _, target := range []time.Time{e, ePartial} {
				got := callBuiltin(t, m, "business_days_between", s, target)
				want := refCount(s, target)
				if got != want {
					t.Fatalf("business_days_between(%s, %s) = %v, want %v", s.Format(time.RFC3339), target.Format(time.RFC3339), got, want)
				}
			}
		}
	}

	// 9,000-year span must complete in < 5ms (O(1) math, not 3.3M-iteration loop).
	t0 := time.Now()
	got := callBuiltin(t, m, "business_days_between", "0001-01-01T00:00:00Z", "9999-12-31T00:00:00Z")
	elapsed := time.Since(t0)
	if elapsed > 5*time.Millisecond {
		t.Errorf("business_days_between over 9999 years took %s, expected O(1) < 5ms (got=%v)", elapsed, got)
	}
}
