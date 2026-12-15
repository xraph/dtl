package main

import "testing"

func TestDiagnostics_UTF16ColumnAfterEmojiAndSignatureHelp(t *testing.T) {
	c := newConversation(t)
	// "🌍" is 4 UTF-8 bytes, 1 rune, 2 UTF-16 code units.
	// `fn f() -> string => "🌍" + bad_var`
	// Prefix before `bad_var`: `fn f() -> string => "` (21) + `🌍` (2 UTF-16 units) + `" + ` (4) = 27 UTF-16 code units!
	// Wait: string + unknown var triggers undefined_var at `bad_var`.
	src := `fn f() -> any => ["🌍", bad_var]`
	msgs := c.send(
		req(1, "initialize", "{}"),
		note("textDocument/didOpen", `{"textDocument":{"uri":"file:///utf16.dtl","text":`+jsonString(src)+`}}`),
		req(2, "textDocument/signatureHelp", `{"textDocument":{"uri":"file:///utf16.dtl"},"position":{"line":0,"character":0}}`),
	)

	var initCaps map[string]any
	var diagStartChar float64 = -1
	var sawSigResp bool
	for _, m := range msgs {
		if m["id"] == float64(1) {
			initCaps, _ = m["result"].(map[string]any)["capabilities"].(map[string]any)
		}
		if m["method"] == "textDocument/publishDiagnostics" {
			diags := m["params"].(map[string]any)["diagnostics"].([]any)
			if len(diags) > 0 {
				rng := diags[0].(map[string]any)["range"].(map[string]any)
				diagStartChar = rng["start"].(map[string]any)["character"].(float64)
			}
		}
		if m["id"] == float64(2) {
			if _, hasErr := m["error"]; !hasErr {
				sawSigResp = true
			}
		}
	}

	if _, ok := initCaps["signatureHelpProvider"]; !ok {
		t.Error("expected signatureHelpProvider to be advertised in initialize capabilities")
	}
	if !sawSigResp {
		t.Error("expected textDocument/signatureHelp to succeed without method-not-found error")
	}
	// `fn f() -> any => ["` = 19 chars, `🌍` = 2 UTF-16 units (21), `", ` = 3 chars -> `bad_var` starts at UTF-16 col 24 (not rune col 23!).
	if diagStartChar != 24 {
		t.Errorf("diagnostic start character = %v, want 24 (UTF-16 code units)", diagStartChar)
	}
}
