package stdlib

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/xraph/dtl/executor"
)

func registerFormatting(m map[string]*executor.BuiltinFunc) {
	register(m, "format_number", 1, 3, fnFormatNumber,
		"format_number(n, decimals?, separator?) -> string -- Formats a number with a thousands separator (default ',')")
	register(m, "format_currency", 1, 3, fnFormatCurrency,
		"format_currency(n, currency?, locale?) -> string -- Formats a number as currency (USD, EUR, GBP, ...)")
	register(m, "format_percent", 1, 2, fnFormatPercent,
		"format_percent(n, decimals?) -> string -- Formats a number as a percentage")

	// Legacy namespace spellings, aliased so they cannot drift from the bare names.
	alias(m, "system::formatting::format_number", "format_number")
	alias(m, "system::formatting::format_currency", "format_currency")
	alias(m, "system::formatting::format_percent", "format_percent")
}

const maxFormatDecimals = 100

func fnFormatNumber(args []any) (any, error) {
	n := executor.ToFloat(args[0])
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return strconv.FormatFloat(n, 'g', -1, 64), nil
	}
	decimals := 2
	if len(args) > 1 {
		rawDec := executor.ToInt(args[1])
		if rawDec > maxFormatDecimals {
			return nil, fmt.Errorf("format_number: decimals %d exceeds maximum %d", rawDec, maxFormatDecimals)
		}
		if rawDec < 0 {
			rawDec = 0
		}
		decimals = int(rawDec)
	}
	separator := ","
	if len(args) > 2 {
		separator = executor.ToString(args[2])
	}

	decimalSep := "."
	if separator == "." {
		decimalSep = ","
	}

	negative := n < 0
	n = math.Abs(n)

	raw := strconv.FormatFloat(n, 'f', decimals, 64)
	intStr := raw
	var decPart string
	if dot := strings.IndexByte(raw, '.'); dot >= 0 {
		intStr = raw[:dot]
		decPart = raw[dot+1:]
	}
	if intStr == "0" && (decPart == "" || strings.Trim(decPart, "0") == "") {
		negative = false
	}

	if separator != "" && len(intStr) > 3 {
		var sb strings.Builder
		start := len(intStr) % 3
		if start > 0 {
			sb.WriteString(intStr[:start])
		}
		for i := start; i < len(intStr); i += 3 {
			if sb.Len() > 0 {
				sb.WriteString(separator)
			}
			sb.WriteString(intStr[i : i+3])
		}
		intStr = sb.String()
	}

	result := intStr
	if decimals > 0 {
		result += decimalSep + decPart
	}

	if negative {
		result = "-" + result
	}
	return result, nil
}

func fnFormatCurrency(args []any) (any, error) {
	n := executor.ToFloat(args[0])
	currency := "USD"
	if len(args) > 1 {
		currency = strings.ToUpper(executor.ToString(args[1]))
	}

	// Get currency symbol
	symbol := currency
	switch currency {
	case "USD":
		symbol = "$"
	case "EUR":
		symbol = "€"
	case "GBP":
		symbol = "£"
	case "JPY", "CNY":
		symbol = "¥"
	case "KRW":
		symbol = "₩"
	case "INR":
		symbol = "₹"
	case "BRL":
		symbol = "R$"
	}

	// Format magnitude with 2 decimal places and place negative sign before symbol.
	formatted, err := fnFormatNumber([]any{math.Abs(n), int64(2), ","})
	if err != nil {
		return nil, err
	}
	numStr := executor.ToString(formatted)
	if n < 0 && numStr != "0.00" {
		return "-" + symbol + numStr, nil
	}
	return symbol + numStr, nil
}

func fnFormatPercent(args []any) (any, error) {
	n := executor.ToFloat(args[0])
	decimals := 1
	if len(args) > 1 {
		rawDec := executor.ToInt(args[1])
		if rawDec > maxFormatDecimals {
			return nil, fmt.Errorf("format_percent: decimals %d exceeds maximum %d", rawDec, maxFormatDecimals)
		}
		if rawDec < 0 {
			rawDec = 0
		}
		decimals = int(rawDec)
	}

	// If value looks like a ratio (between -1 and 1 exclusive, and not 0), multiply by 100
	if n != 0 && n > -1 && n < 1 {
		n *= 100
	}

	return strconv.FormatFloat(n, 'f', decimals, 64) + "%", nil
}
