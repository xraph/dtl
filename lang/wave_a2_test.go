package lang

import "testing"

func TestWaveA2_NamespacedCompletionsHoverLocalVarsAndSignatureHelp(t *testing.T) {
	ctx := Context{
		Functions: []Function{
			{Name: "json::parse", Params: 1, Builtin: true, Doc: "json::parse(s) -> any -- Parses a JSON string"},
			{Name: "json::stringify", Params: 2, Builtin: true, Doc: "json::stringify(value, indent?) -> string -- Serialises to JSON"},
			{Name: "round", Params: 2, Builtin: true, Doc: "round(x, decimals?) -> float -- Rounds x"},
		},
	}

	// Typing `json::` or `json:p` must offer json::* builtins
	src := "fn f(total_cost: float) -> any:\n  let unit_price = total_cost / 2\n  return json::p"
	items := Complete(src, len(src), ctx)
	var sawJSONParse bool
	for _, it := range items {
		if it.Label == "json::parse" {
			sawJSONParse = true
		}
	}
	if !sawJSONParse {
		t.Errorf("typing json::p did not offer json::parse; items=%+v", items)
	}

	// Typing `unit_` or `tot` inside body offers local let bindings and parameters
	srcVar := "fn f(total_cost: float) -> any:\n  let unit_price = total_cost / 2\n  return unit_"
	varItems := Complete(srcVar, len(srcVar), ctx)
	var sawUnitPrice bool
	for _, it := range varItems {
		if it.Label == "unit_price" && it.Kind == KindVariable {
			sawUnitPrice = true
		}
	}
	if !sawUnitPrice {
		t.Errorf("local let variable unit_price not offered; items=%+v", varItems)
	}

	// Hover on `json::parse` resolves full namespaced word
	hoverSrc := `fn f(s: string) -> any => json::parse(s)`
	h := Hover(hoverSrc, 33, ctx) // cursor inside `parse` of `json::parse`
	if h == nil || h.Word != "json::parse" {
		t.Errorf("Hover on json::parse = %+v, want Word=json::parse", h)
	}

	// SignatureHelp parses parameter labels and active comma index
	sigSrc := `fn f(x: float) -> float => round(x, `
	sh := SignatureHelp(sigSrc, len(sigSrc), ctx)
	if sh == nil {
		t.Fatal("expected non-nil SignatureHelp inside round(x, ")
	}
	if sh.ActiveParameter != 1 || len(sh.Parameters) != 2 {
		t.Errorf("SignatureHelp = %+v, want ActiveParameter=1, 2 params", sh)
	}
}
