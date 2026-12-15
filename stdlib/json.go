package stdlib

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/xraph/dtl/executor"
)

// JSON parsing and serialisation, for the common case of a host handing DTL a
// text column that happens to contain JSON.
func registerJSON(m map[string]*executor.BuiltinFunc) {
	register(m, "json::parse", 1, 1, fnJSONParse,
		"json::parse(s) -> any -- Parses a JSON string. Whole numbers stay ints. Errors on invalid input or excessive nesting")
	register(m, "json::stringify", 1, 2, fnJSONStringify,
		"json::stringify(value, indent?) -> string -- Serialises to JSON. indent is a space count; omitted or 0 is compact")
	register(m, "json::is_valid", 1, 1, fnJSONIsValid,
		"json::is_valid(s) -> bool -- Whether the string parses as JSON within the nesting limit")
}

// maxJSONDepth bounds how deeply nested a parsed document may be.
//
// The executor limits Timeout and MaxDepth, and neither constrains a parser, so
// without this a deeply nested untrusted payload is unbounded work on an
// unbounded stack. 64 is far past any structure a transformation realistically
// walks, while still stopping a document nested thousands deep.
const (
	maxJSONDepth  = 64
	maxJSONIndent = 32
)

// checkJSONRawDepth rejects deeply nested payloads before encoding/json
// allocates thousands of intermediate maps and slices.
func checkJSONRawDepth(s string, maxDepth int) error {
	depth := 0
	inStr := false
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inStr {
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
			} else if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{', '[':
			depth++
			if depth > maxDepth {
				return fmt.Errorf("json::parse: nesting deeper than %d levels", maxDepth)
			}
		case '}', ']':
			if depth > 0 {
				depth--
			}
		}
	}
	return nil
}

func fnJSONParse(args []any) (any, error) {
	s := executor.ToString(args[0])
	if err := checkJSONRawDepth(s, maxJSONDepth); err != nil {
		return nil, err
	}

	dec := json.NewDecoder(strings.NewReader(s))
	// UseNumber is what preserves integers. Without it encoding/json produces
	// float64 for every number, so an id of 12345 would come back as a float
	// and be visible as one through type_of and through arithmetic.
	dec.UseNumber()

	var raw any
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("json::parse: %w", err)
	}
	// Ensure no trailing tokens (including stray closing braces/brackets or second values) remain.
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("json::parse: unexpected trailing content after the top-level value")
	}

	return convertJSON(raw, 0)
}

// convertJSON rewrites the decoder's output into DTL's own value model:
// json.Number becomes int64 or float64, and maps and slices are rebuilt as the
// any-typed containers the executor expects.
func convertJSON(v any, depth int) (any, error) {
	if depth > maxJSONDepth {
		return nil, fmt.Errorf("json::parse: nesting deeper than %d levels", maxJSONDepth)
	}

	switch val := v.(type) {
	case json.Number:
		// An integer literal stays an integer. Anything with a fraction or an
		// exponent, or too large for an int64, becomes a float.
		if i, err := val.Int64(); err == nil {
			return i, nil
		}
		f, err := val.Float64()
		if err != nil {
			return nil, fmt.Errorf("json::parse: %q is not a representable number", val.String())
		}
		return f, nil

	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			converted, err := convertJSON(item, depth+1)
			if err != nil {
				return nil, err
			}
			out[k] = converted
		}
		return out, nil

	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			converted, err := convertJSON(item, depth+1)
			if err != nil {
				return nil, err
			}
			out[i] = converted
		}
		return out, nil

	default:
		// Strings, bools and null need no rewriting.
		return val, nil
	}
}

type limitedJSONBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (b *limitedJSONBuffer) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > b.limit {
		return 0, fmt.Errorf("serialized output exceeds maximum %d bytes", b.limit)
	}
	return b.buf.Write(p)
}

// checkJSONEncodeBudget bounds both nesting depth and serialized byte size
// before encoding/json buffers the entire output in its internal encodeState.
func checkJSONEncodeBudget(v any, indent, depth int, budget *int) error {
	if depth > maxJSONDepth {
		return fmt.Errorf("nesting deeper than %d levels", maxJSONDepth)
	}
	switch val := v.(type) {
	case nil:
		*budget -= 4
	case bool:
		*budget -= 5
	case string:
		*budget -= len(val) + 2
	case int, int64, float64, json.Number:
		*budget -= 8
	case []any:
		*budget -= 2 + len(val)*(1+indent*(depth+1))
		if *budget < 0 {
			return fmt.Errorf("serialized output exceeds maximum %d bytes", executor.MaxStringBytes)
		}
		for _, item := range val {
			if err := checkJSONEncodeBudget(item, indent, depth+1, budget); err != nil {
				return err
			}
		}
	case map[string]any:
		*budget -= 2 + len(val)*(4+indent*(depth+1))
		if *budget < 0 {
			return fmt.Errorf("serialized output exceeds maximum %d bytes", executor.MaxStringBytes)
		}
		for k, item := range val {
			*budget -= len(k) + 3
			if *budget < 0 {
				return fmt.Errorf("serialized output exceeds maximum %d bytes", executor.MaxStringBytes)
			}
			if err := checkJSONEncodeBudget(item, indent, depth+1, budget); err != nil {
				return err
			}
		}
	default:
		*budget -= 8
	}
	if *budget < 0 {
		return fmt.Errorf("serialized output exceeds maximum %d bytes", executor.MaxStringBytes)
	}
	return nil
}

func fnJSONStringify(args []any) (any, error) {
	indent := 0
	if len(args) > 1 {
		rawIndent := executor.ToInt(args[1])
		if rawIndent > maxJSONIndent {
			return nil, fmt.Errorf("json::stringify: indent %d exceeds maximum %d", rawIndent, maxJSONIndent)
		}
		if rawIndent > 0 {
			indent = int(rawIndent)
		}
	}

	budget := executor.MaxStringBytes
	if err := checkJSONEncodeBudget(args[0], indent, 0, &budget); err != nil {
		return nil, fmt.Errorf("json::stringify: %w", err)
	}

	lb := limitedJSONBuffer{limit: executor.MaxStringBytes}
	enc := json.NewEncoder(&lb)
	// Without this, encoding/json escapes <, > and & into \u003c and friends,
	// which corrupts any string carrying markup for no benefit here.
	enc.SetEscapeHTML(false)
	if indent > 0 {
		enc.SetIndent("", strings.Repeat(" ", indent))
	}

	if err := enc.Encode(args[0]); err != nil {
		return nil, fmt.Errorf("json::stringify: %w", err)
	}
	// Encode always appends a newline; callers want the document alone.
	return strings.TrimSuffix(lb.buf.String(), "\n"), nil
}

func fnJSONIsValid(args []any) (any, error) {
	if _, err := fnJSONParse(args); err != nil {
		return false, nil
	}
	return true, nil
}
