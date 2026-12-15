package lang

import (
	"sort"
	"strings"

	"github.com/xraph/dtl/lexer"
)

// Complete returns the suggestions for a cursor position in source.
//
// Ordering is deliberate and part of the contract: keywords first, then
// functions, then types, then everything else, alphabetically within each
// group. Editors that do their own sorting will override it; those that do not
// get a usable list.
func Complete(source string, position int, ctx Context) []Item {
	prefix := extractWordPrefix(source, position)
	wantsNamespaced := strings.Contains(prefix, ":")

	items := make([]Item, 0, 64)

	for _, kw := range keywords {
		items = append(items, Item{Label: kw, Kind: KindKeyword, Detail: "keyword", Doc: keywordDoc(kw)})
	}
	for _, typ := range types {
		items = append(items, Item{Label: typ, Kind: KindType, Detail: "type"})
	}

	for _, fn := range ctx.Functions {
		detail := "function"
		if fn.Builtin {
			detail = "builtin"
			// Namespaced builtins are skipped on bare completions, and offered
			// once the author types a namespace prefix containing `:`.
			if strings.Contains(fn.Name, "::") && !wantsNamespaced {
				continue
			}
		}
		doc := fn.Doc
		if doc == "" && fn.Builtin {
			doc = builtinDocs(fn.Name)
		}
		items = append(items, Item{
			Label:      fn.Name,
			Kind:       KindFunction,
			Detail:     detail,
			InsertText: fn.Name + "()",
			Doc:        doc,
		})
	}

	for _, g := range ctx.Globals {
		items = append(items, Item{Label: g.Name, Kind: KindVariable, Detail: "global", Doc: g.Doc})
		for _, key := range g.Keys {
			items = append(items, Item{
				Label:  g.Name + "." + key,
				Kind:   KindProperty,
				Detail: g.Name + " key",
			})
		}
	}

	for _, ds := range ctx.Datasets {
		detail := ds.Detail
		if detail == "" {
			detail = "dataset"
		}
		insert := ds.InsertText
		if insert == "" {
			insert = ds.Name
		}
		items = append(items, Item{
			Label:      ds.Name,
			Kind:       KindVariable,
			Detail:     detail,
			InsertText: insert,
		})
	}

	// Offer parameters and local `let` bindings declared earlier in source.
	for _, local := range extractLocalVariables(source, position) {
		items = append(items, Item{
			Label:  local,
			Kind:   KindVariable,
			Detail: "local",
		})
	}

	// Narrow to what the cursor is actually typing. Done after collection so
	// every source contributes on equal terms.
	if prefix != "" {
		filtered := items[:0]
		for _, it := range items {
			if strings.HasPrefix(strings.ToLower(it.Label), strings.ToLower(prefix)) {
				filtered = append(filtered, it)
			}
		}
		items = filtered
	}

	sort.SliceStable(items, func(i, j int) bool {
		ki, kj := kindOrder(string(items[i].Kind)), kindOrder(string(items[j].Kind))
		if ki != kj {
			return ki < kj
		}
		return items[i].Label < items[j].Label
	})

	return items
}

// Hover returns documentation for the token under the cursor, or nil when the
// cursor is not on something documented.
func Hover(source string, position int, ctx Context) *HoverInfo {
	word := extractWordAtPosition(source, position)
	if word == "" {
		return nil
	}

	// A dotted path resolves against the ambient globals first — `env.FOO`
	// should describe the key, not the word `FOO`.
	if dotted := expandDottedPath(source, position); dotted != "" {
		if doc := globalObjectDoc(source, position, dotted); doc != "" {
			return &HoverInfo{Word: dotted, Doc: doc}
		}
	}

	if doc := keywordDoc(word); doc != "" {
		return &HoverInfo{Word: word, Doc: doc}
	}
	if doc := builtinDocs(word); doc != "" {
		return &HoverInfo{Word: word, Doc: doc}
	}
	for _, fn := range ctx.Functions {
		if fn.Name == word && fn.Doc != "" {
			return &HoverInfo{Word: word, Doc: fn.Doc}
		}
	}
	return nil
}

// HoverInfo is documentation for one token.
type HoverInfo struct {
	Word string `json:"word"`
	Doc  string `json:"documentation"`
}

// Signature reports the parameter count for a callable, so an editor can show
// signature help. ok is false when the name is not callable here.
func Signature(name string, ctx Context) (params int, ok bool) {
	for _, fn := range ctx.Functions {
		if fn.Name == name {
			return fn.Params, true
		}
	}
	return 0, false
}

// SignatureInfo describes the active call signature at a cursor position.
type SignatureInfo struct {
	Label           string   `json:"label"`
	Doc             string   `json:"documentation,omitempty"`
	Parameters      []string `json:"parameters,omitempty"`
	ActiveParameter int      `json:"activeParameter"`
}

// SignatureHelp locates the enclosing function call around position and returns
// its signature, parameter labels, and active parameter index, or nil when the
// cursor is not inside a known function call.
func SignatureHelp(source string, position int, ctx Context) *SignatureInfo {
	if position < 0 {
		position = 0
	}
	if position > len(source) {
		position = len(source)
	}

	callName, commaCount, ok := findEnclosingCall(source[:position])
	if !ok || callName == "" {
		return nil
	}

	var matched *Function
	for i := range ctx.Functions {
		if ctx.Functions[i].Name == callName {
			matched = &ctx.Functions[i]
			break
		}
	}
	doc := ""
	paramCount := 0
	if matched != nil {
		doc = matched.Doc
		paramCount = matched.Params
	}
	if doc == "" {
		doc = builtinDocs(callName)
	}
	if matched == nil && doc == "" {
		return nil
	}

	label, desc, params := parseDocSignature(callName, doc, paramCount)
	active := commaCount
	if len(params) > 0 && active >= len(params) {
		last := params[len(params)-1]
		if strings.Contains(last, "...") {
			active = len(params) - 1
		}
	}
	return &SignatureInfo{
		Label:           label,
		Doc:             desc,
		Parameters:      params,
		ActiveParameter: active,
	}
}

func findEnclosingCall(prefix string) (string, int, bool) {
	parenDepth := 0
	bracketDepth := 0
	braceDepth := 0
	commas := 0
	inStr := false

	for i := len(prefix) - 1; i >= 0; i-- {
		ch := prefix[i]
		if inStr {
			if ch == '"' && (i == 0 || prefix[i-1] != '\\') {
				inStr = false
			}
			continue
		}
		switch ch {
		case '"':
			inStr = true
		case ')':
			parenDepth++
		case ']':
			bracketDepth++
		case '}':
			braceDepth++
		case '[':
			if bracketDepth > 0 {
				bracketDepth--
			}
		case '{':
			if braceDepth > 0 {
				braceDepth--
			}
		case ',':
			if parenDepth == 0 && bracketDepth == 0 && braceDepth == 0 {
				commas++
			}
		case '(':
			if parenDepth > 0 {
				parenDepth--
				continue
			}
			// Found unmatched opening paren; extract function name before it.
			end := i
			for end > 0 && (prefix[end-1] == ' ' || prefix[end-1] == '\t') {
				end--
			}
			name := extractWordAtPosition(prefix[:end], end)
			return name, commas, name != ""
		}
	}
	return "", 0, false
}

func parseDocSignature(name, doc string, fallbackParams int) (string, string, []string) {
	if doc != "" {
		sigPart := doc
		descPart := ""
		if idx := strings.Index(doc, " -- "); idx >= 0 {
			sigPart = strings.TrimSpace(doc[:idx])
			descPart = strings.TrimSpace(doc[idx+4:])
		}
		openIdx := strings.IndexByte(sigPart, '(')
		closeIdx := strings.IndexByte(sigPart, ')')
		if openIdx >= 0 && closeIdx > openIdx {
			rawParams := strings.TrimSpace(sigPart[openIdx+1 : closeIdx])
			var params []string
			if rawParams != "" {
				for _, p := range strings.Split(rawParams, ",") {
					if trimmed := strings.TrimSpace(p); trimmed != "" && trimmed != "..." {
						params = append(params, trimmed)
					} else if trimmed == "..." && len(params) > 0 {
						params[len(params)-1] += ", ..."
					}
				}
			}
			return sigPart, descPart, params
		}
	}

	params := make([]string, fallbackParams)
	for i := range params {
		params[i] = "arg" + string(rune('1'+i))
	}
	return name + "(" + strings.Join(params, ", ") + ")", doc, params
}

func extractLocalVariables(source string, position int) []string {
	if source == "" || position <= 0 {
		return nil
	}
	if position > len(source) {
		position = len(source)
	}
	tokens, _ := lexer.Tokenize(source[:position])
	if len(tokens) == 0 {
		return nil
	}

	seen := make(map[string]bool)
	var vars []string
	add := func(name string) {
		if name != "" && name != "_" && !seen[name] {
			seen[name] = true
			vars = append(vars, name)
		}
	}

	for i := 0; i < len(tokens); i++ {
		switch tokens[i].Type {
		case lexer.TokenLet:
			if i+1 < len(tokens) && tokens[i+1].Type == lexer.TokenIdent {
				add(tokens[i+1].Val)
			}
		case lexer.TokenFor:
			if i+1 < len(tokens) && tokens[i+1].Type == lexer.TokenIdent {
				add(tokens[i+1].Val)
				if i+3 < len(tokens) && tokens[i+2].Type == lexer.TokenComma && tokens[i+3].Type == lexer.TokenIdent {
					add(tokens[i+3].Val)
				}
			}
		case lexer.TokenFn:
			// Scan parameter list: fn [name] (p1: t1, p2: t2)
			j := i + 1
			if j < len(tokens) && tokens[j].Type == lexer.TokenIdent {
				j++
			}
			if j < len(tokens) && tokens[j].Type == lexer.TokenLParen {
				j++
				for j < len(tokens) && tokens[j].Type != lexer.TokenRParen && tokens[j].Type != lexer.TokenEOF {
					if tokens[j].Type == lexer.TokenEllipsis {
						j++
					}
					if j < len(tokens) && tokens[j].Type == lexer.TokenIdent {
						add(tokens[j].Val)
						j++
					}
					for j < len(tokens) && tokens[j].Type != lexer.TokenComma && tokens[j].Type != lexer.TokenRParen && tokens[j].Type != lexer.TokenEOF {
						j++
					}
					if j < len(tokens) && tokens[j].Type == lexer.TokenComma {
						j++
					}
				}
			}
		}
	}
	return vars
}
