package registry_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/xraph/dtl/registry"
)

// The traps below were each found by porting real feature packs to DTL. Every
// one of them let a pack misbehave without an error: validation that accepted
// near-miss values, sorts that silently did nothing, patterns that never
// matched. These tests run the language end to end, the way a pack does.

func runErr(t *testing.T, src string, args map[string]any) error {
	t.Helper()
	reg := registry.New(registry.Config{})
	if err := reg.Register("f", src); err != nil {
		return err
	}
	_, err := reg.Execute(context.Background(), "f", args)
	return err
}

func TestContains_listIsMembership(t *testing.T) {
	statuses := []any{"Serviceable", "Repairable"}
	tests := []struct {
		name  string
		value any
		want  bool
	}{
		{"member", "Serviceable", true},
		{"fragment of a member", "able", false},
		{"empty string", "", false},
		{"text spanning two members", "Serviceable Repairable", false},
		{"not a member", "Scrap", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := run(t, `fn f(xs: any, v: any) -> bool => contains(xs, v)`,
				map[string]any{"xs": statuses, "v": tt.value})
			if got != tt.want {
				t.Errorf("contains(%v, %q) = %v, want %v", statuses, tt.value, got, tt.want)
			}
		})
	}

	// Text keeps its substring meaning.
	if got := run(t, `fn f() -> bool => contains("Serviceable", "able")`, nil); got != true {
		t.Errorf("contains on a string = %v, want true", got)
	}
}

func TestIndexOf_listIsElementPosition(t *testing.T) {
	got := run(t, `fn f() -> int => index_of(["draft", "open", "closed"], "open")`, nil)
	if got != int64(1) {
		t.Errorf("index_of on a list = %v, want 1", got)
	}
	got = run(t, `fn f() -> int => index_of(["draft", "open"], "pen")`, nil)
	if got != int64(-1) {
		t.Errorf("index_of of a fragment = %v, want -1", got)
	}
}

func TestSort_ordersStringsAndDatetimes(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want any
	}{
		{"strings ascending", `sort(["pear", "apple", "fig"])`, []any{"apple", "fig", "pear"}},
		{"strings descending", `sort(["pear", "apple", "fig"], "desc")`, []any{"pear", "fig", "apple"}},
		{"ISO times as text", `sort(["2026-03-01T00:00:00Z", "2026-01-01T00:00:00Z"])`,
			[]any{"2026-01-01T00:00:00Z", "2026-03-01T00:00:00Z"}},
		{"numbers still numeric", `sort([10, 9, 100])`, []any{int64(9), int64(10), int64(100)}},
		{"nulls last ascending", `sort([3, null, 1])`, []any{int64(1), int64(3), nil}},
		{"nulls last descending", `sort([3, null, 1], "desc")`, []any{int64(3), int64(1), nil}},
		{"datetimes", `map(sort([as_datetime("2026-05-02"), as_datetime("2026-05-01")]), d => dt_format(d, "YYYY-MM-DD"))`,
			[]any{"2026-05-01", "2026-05-02"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := run(t, "fn f() -> any => "+tt.src, nil)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("%s\n got  %#v\n want %#v", tt.src, got, tt.want)
			}
		})
	}
}

func TestSortBy_textFieldAndLambda(t *testing.T) {
	shifts := []any{
		map[string]any{"name": "night", "start_at": "2026-05-01T22:00:00Z", "rank": 2.0},
		map[string]any{"name": "day", "start_at": "2026-05-01T06:00:00Z", "rank": 3.0},
		map[string]any{"name": "swing", "start_at": "2026-05-01T14:00:00Z", "rank": 1.0},
	}
	tests := []struct {
		name string
		expr string
		want []any
	}{
		{"text field", `sort_by(xs, "start_at")`, []any{"day", "swing", "night"}},
		{"text field descending", `sort_by(xs, "start_at", "desc")`, []any{"night", "swing", "day"}},
		{"lambda", `sort_by(xs, x => x.rank)`, []any{"swing", "night", "day"}},
		{"lambda descending", `sort_by(xs, x => x.name, "desc")`, []any{"swing", "night", "day"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := run(t, "fn f(xs: any) -> any => map("+tt.expr+", x => x.name)",
				map[string]any{"xs": shifts})
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("%s = %v, want %v", tt.expr, got, tt.want)
			}
		})
	}
}

func TestSortBy_lambdaErrorSurfaces(t *testing.T) {
	err := runErr(t, `fn f() -> any => sort_by([1, 2], x => raise("boom"))`, nil)
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("err = %v, want the lambda's error", err)
	}
}

func TestHashSHA384(t *testing.T) {
	got := run(t, `fn f() -> string => hash::sha384("abc")`, nil)
	const want = "cb00753f45a35e8bb5a03d699ac65007272c32ab0eded1631a8b605a43ff5bed8086072ba1e7cc2358baeca134c825a7"
	if got != want {
		t.Errorf("hash::sha384(\"abc\") = %v, want %s", got, want)
	}
}

func TestCompare_datetimes(t *testing.T) {
	early := time.Date(2026, 5, 1, 9, 0, 0, 0, time.UTC)
	late := early.Add(time.Hour)
	// Same instant as early, written in another zone.
	earlyLagos := early.In(time.FixedZone("WAT", 3600))

	tests := []struct {
		op   string
		a, b time.Time
		want bool
	}{
		{"<", early, late, true},
		{"<", late, early, false},
		{"<=", early, earlyLagos, true},
		{">", late, early, true},
		{">=", early, late, false},
		{"==", early, earlyLagos, true},
		{"!=", early, late, true},
	}
	for _, tt := range tests {
		t.Run(tt.op, func(t *testing.T) {
			got := run(t, "fn f(a: any, b: any) -> bool => a "+tt.op+" b",
				map[string]any{"a": tt.a, "b": tt.b})
			if got != tt.want {
				t.Errorf("%v %s %v = %v, want %v", tt.a, tt.op, tt.b, got, tt.want)
			}
		})
	}

	got := run(t, `fn f() -> bool => as_datetime("2026-05-01T09:00:00Z") < as_datetime("2026-05-01T10:00")`, nil)
	if got != true {
		t.Errorf("parsed datetimes compared = %v, want true", got)
	}
}

func TestUse_hyphenatedPackCallsItsOwnFunction(t *testing.T) {
	reg := registry.New(registry.Config{})
	if err := reg.Register("app:com.muono.work-control::double", `fn double(n: int) -> int => n * 2`); err != nil {
		t.Fatalf("register helper: %v", err)
	}
	src := "fn caller() -> int:\n  use com.muono.work-control\n  return double(21)\n"
	if err := reg.Register("app:com.muono.work-control::caller", src); err != nil {
		t.Fatalf("register caller: %v", err)
	}
	res, err := reg.Execute(context.Background(), "app:com.muono.work-control::caller", nil)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if res.Value != int64(42) {
		t.Errorf("got %v, want 42", res.Value)
	}
}

func TestLet_boundLambdaIsCallable(t *testing.T) {
	src := "fn f(xs: any) -> any:\n  let double = fn(x) => x * 2\n  return [double(3), xs | map(double)]\n"
	got := run(t, src, map[string]any{"xs": []any{1.0, 2.0}})
	want := []any{int64(6), []any{2.0, 4.0}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

// A builtin's name bound to a plain value must not stop the builtin working.
func TestLet_nonLambdaDoesNotShadowBuiltin(t *testing.T) {
	src := "fn f() -> int:\n  let count = 5\n  return count([1, 2]) + count\n"
	if got := run(t, src, nil); got != int64(7) {
		t.Errorf("got %v, want 7", got)
	}
}

func TestStringLiteral_regexQuantifierIsLiteral(t *testing.T) {
	tests := []struct {
		name, src string
		want      any
	}{
		{"exact count", `regex::test("2026", "^[0-9]{4}$")`, true},
		{"range", `regex::test("ab", "^[a-z]{1,3}$")`, true},
		{"open range", `regex::test("abcd", "^[a-z]{2,}$")`, true},
		{"literal text", `"x{4}y"`, "x{4}y"},
		{"interpolation still works", `"n={1 + 1}"`, "n=2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := run(t, "fn f() -> any => "+tt.src, nil)
			if got != tt.want {
				t.Errorf("%s = %#v, want %#v", tt.src, got, tt.want)
			}
		})
	}
}

func TestAsDatetime_withoutSeconds(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"2026-10-17T09:42", "2026-10-17 09:42:00"},
		{"2026-10-17T09:42+01:00", "2026-10-17 08:42:00"},
		{"2026-10-17T09:42Z", "2026-10-17 09:42:00"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got := run(t, `fn f(s: string) -> any => as_datetime(s)`, map[string]any{"s": tt.in})
			ts, ok := got.(time.Time)
			if !ok {
				t.Fatalf("as_datetime(%q) = %#v, want a datetime", tt.in, got)
			}
			if s := ts.UTC().Format(time.DateTime); s != tt.want {
				t.Errorf("as_datetime(%q) = %s UTC, want %s", tt.in, s, tt.want)
			}
		})
	}
}

// The date functions read the same seconds-less shape, so to_unix(s) and
// to_unix(as_datetime(s)) agree.
func TestToUnix_withoutSeconds(t *testing.T) {
	got := run(t, `fn f() -> any => [to_unix("2026-10-17T09:42"), to_unix(as_datetime("2026-10-17T09:42"))]`, nil)
	want := time.Date(2026, 10, 17, 9, 42, 0, 0, time.UTC).Unix()
	arr, ok := got.([]any)
	if !ok || len(arr) != 2 || arr[0] != arr[1] || arr[0] != want {
		t.Errorf("got %#v, want both %d", got, want)
	}
}
