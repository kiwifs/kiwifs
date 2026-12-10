package views

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
)

// EvalFormula evaluates a simple formula expression against a row of data.
// Supported operations: +, -, *, /, parentheses, length(), round(), if()
func EvalFormula(expr string, row map[string]any) (any, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil, fmt.Errorf("empty expression")
	}

	// Unwrap matching outer parentheses, e.g. "(a + b)" or "((a + b))".
	for {
		inner, ok := stripOuterParens(expr)
		if !ok {
			break
		}
		expr = strings.TrimSpace(inner)
		if expr == "" {
			return nil, fmt.Errorf("empty expression")
		}
	}

	// Check direct field reference before operator splitting so hyphenated
	// frontmatter keys (e.g. "story-points") resolve cleanly.
	if val, ok := row[expr]; ok {
		return val, nil
	}

	// Split on lowest-precedence operator (+ and - before * and /), picking
	// the rightmost top-level operator so left-associativity is preserved
	// (e.g. 3-2-1 = 0). Parenthesized sub-expressions and quoted strings are skipped.
	if result, err := splitOnOperator(expr, row, []rune{'+', '-'}); err == nil {
		return result, nil
	} else if !errors.Is(err, errNoSplit) {
		return nil, err
	}
	if result, err := splitOnOperator(expr, row, []rune{'*', '/'}); err == nil {
		return result, nil
	} else if !errors.Is(err, errNoSplit) {
		return nil, err
	}

	// Try to parse as string literal (quoted) before function calls so quoted
	// strings containing parentheses (e.g. "hello (world)") are preserved.
	if str, ok := parseQuotedString(expr); ok {
		return str, nil
	}

	// Try to parse as number (handles negative numeric literals such as "-5").
	if num, err := strconv.ParseFloat(expr, 64); err == nil {
		return num, nil
	}

	// Handle unary negation on sub-expressions, e.g. "-a" or "-(a + b)".
	if strings.HasPrefix(expr, "-") {
		rest := strings.TrimSpace(expr[1:])
		if rest == "" {
			return nil, fmt.Errorf("unknown expression: %s", expr)
		}
		val, err := EvalFormula(rest, row)
		if err != nil {
			return nil, err
		}
		return -toFloat(val), nil
	}

	// Check for function calls.
	if strings.Contains(expr, "(") {
		return evalFunction(expr, row)
	}

	return nil, fmt.Errorf("unknown expression: %s", expr)
}

func stripOuterParens(expr string) (string, bool) {
	runes := []rune(expr)
	if len(runes) < 2 || runes[0] != '(' || runes[len(runes)-1] != ')' {
		return expr, false
	}
	depth := 0
	var quoteChar rune
	for i, ch := range runes {
		if quoteChar != 0 {
			if ch == quoteChar {
				quoteChar = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quoteChar = ch
			continue
		}
		if ch == '(' {
			depth++
		} else if ch == ')' {
			depth--
			if depth == 0 && i < len(runes)-1 {
				return expr, false
			}
			if depth < 0 {
				return expr, false
			}
		}
	}
	if depth != 0 || quoteChar != 0 {
		return expr, false
	}
	return string(runes[1 : len(runes)-1]), true
}

func parseQuotedString(expr string) (string, bool) {
	if len(expr) < 2 {
		return "", false
	}
	quote := expr[0]
	if (quote != '"' && quote != '\'') || expr[len(expr)-1] != quote {
		return "", false
	}
	inner := expr[1 : len(expr)-1]
	if strings.IndexByte(inner, quote) != -1 {
		return "", false
	}
	return inner, true
}

func evalFunction(expr string, row map[string]any) (any, error) {
	expr = strings.TrimSpace(expr)
	runes := []rune(expr)

	// Find the first '(' outside quotes and verify its matching ')' is at the very end.
	openIdx := -1
	var quoteChar rune
	for i, ch := range runes {
		if quoteChar != 0 {
			if ch == quoteChar {
				quoteChar = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quoteChar = ch
			continue
		}
		if ch == '(' {
			openIdx = i
			break
		}
	}
	if openIdx <= 0 || runes[len(runes)-1] != ')' {
		return nil, fmt.Errorf("invalid function syntax: %s", expr)
	}

	depth := 0
	quoteChar = 0
	matchIdx := -1
	for i := openIdx; i < len(runes); i++ {
		ch := runes[i]
		if quoteChar != 0 {
			if ch == quoteChar {
				quoteChar = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quoteChar = ch
			continue
		}
		if ch == '(' {
			depth++
		} else if ch == ')' {
			depth--
			if depth == 0 {
				matchIdx = i
				break
			}
		}
	}
	if matchIdx != len(runes)-1 {
		return nil, fmt.Errorf("invalid function syntax: %s", expr)
	}

	funcName := strings.ToLower(strings.TrimSpace(string(runes[:openIdx])))
	argsStr := strings.TrimSpace(string(runes[openIdx+1 : matchIdx]))

	switch funcName {
	case "length":
		args := splitArgs(argsStr)
		if len(args) != 1 {
			return nil, fmt.Errorf("length requires 1 argument")
		}
		arg, err := EvalFormula(args[0], row)
		if err != nil {
			return nil, err
		}
		return length(arg), nil

	case "round":
		args := splitArgs(argsStr)
		if len(args) < 1 || len(args) > 2 {
			return nil, fmt.Errorf("round requires 1 or 2 arguments")
		}
		val, err := EvalFormula(args[0], row)
		if err != nil {
			return nil, err
		}
		precision := 0
		if len(args) == 2 {
			precVal, err := EvalFormula(args[1], row)
			if err != nil {
				return nil, err
			}
			precision = int(toFloat(precVal))
		}
		return round(toFloat(val), precision), nil

	case "if":
		args := splitArgs(argsStr)
		if len(args) != 3 {
			return nil, fmt.Errorf("if requires 3 arguments: condition, true_value, false_value")
		}
		// Simple condition evaluation (field != empty)
		condField := strings.TrimSpace(args[0])
		val, ok := row[condField]
		if ok && val != nil && val != "" {
			return EvalFormula(args[1], row)
		}
		return EvalFormula(args[2], row)

	default:
		return nil, fmt.Errorf("unknown function: %s", funcName)
	}
}

// splitOnOperator scans expr left-to-right for the rightmost top-level
// operator in ops, respecting parenthesis depth and quoted strings. Returns
// the evaluated result if an operator was found, errNoSplit if no matching
// operator exists, or an error on unbalanced syntax / evaluation failure.
var errNoSplit = fmt.Errorf("no split")

func splitOnOperator(expr string, row map[string]any, ops []rune) (any, error) {
	depth := 0
	var quoteChar rune
	var prevNonSpace rune
	runes := []rune(expr)
	splitIdx := -1

	for i, ch := range runes {
		if quoteChar != 0 {
			if ch == quoteChar {
				quoteChar = 0
				prevNonSpace = ch
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quoteChar = ch
			continue
		}
		if ch == '(' {
			depth++
			prevNonSpace = ch
			continue
		}
		if ch == ')' {
			depth--
			if depth < 0 {
				return nil, fmt.Errorf("unbalanced parentheses in expression: %s", expr)
			}
			prevNonSpace = ch
			continue
		}

		if depth == 0 {
			for _, op := range ops {
				if ch != op {
					continue
				}
				// Skip unary +/- at start of expression or after another operator.
				if (op == '-' || op == '+') && (prevNonSpace == 0 ||
					prevNonSpace == '+' || prevNonSpace == '-' ||
					prevNonSpace == '*' || prevNonSpace == '/' || prevNonSpace == '(') {
					break
				}
				// Skip exponent signs in numeric literals such as 1e-3 or 1.5E+2.
				if (op == '-' || op == '+') && isExponentSign(runes, i) {
					break
				}
				// Skip hyphens inside existing frontmatter keys such as "story-points".
				if op == '-' && isHyphenatedField(runes, i, row) {
					break
				}
				splitIdx = i
				break
			}
		}

		if !unicode.IsSpace(ch) {
			prevNonSpace = ch
		}
	}

	if quoteChar != 0 {
		return nil, fmt.Errorf("unterminated string literal in expression: %s", expr)
	}
	if depth != 0 {
		return nil, fmt.Errorf("unbalanced parentheses in expression: %s", expr)
	}
	if splitIdx == -1 {
		return nil, errNoSplit
	}

	left := strings.TrimSpace(string(runes[:splitIdx]))
	right := strings.TrimSpace(string(runes[splitIdx+1:]))
	if left == "" || right == "" {
		return nil, fmt.Errorf("invalid expression: %s", expr)
	}

	leftVal, err := EvalFormula(left, row)
	if err != nil {
		return nil, err
	}
	rightVal, err := EvalFormula(right, row)
	if err != nil {
		return nil, err
	}
	return evalArithmetic(leftVal, rightVal, string(runes[splitIdx]))
}

func isExponentSign(runes []rune, idx int) bool {
	if idx <= 0 || idx >= len(runes)-1 {
		return false
	}
	if runes[idx-1] != 'e' && runes[idx-1] != 'E' {
		return false
	}
	if !unicode.IsDigit(runes[idx+1]) {
		return false
	}
	seenDigit := false
	seenDot := false
	j := idx - 2
	for j >= 0 {
		r := runes[j]
		if r >= '0' && r <= '9' {
			seenDigit = true
			j--
			continue
		}
		if r == '.' && !seenDot {
			seenDot = true
			j--
			continue
		}
		break
	}
	if !seenDigit {
		return false
	}
	if j >= 0 && (unicode.IsLetter(runes[j]) || runes[j] == '_' || runes[j] == '.') {
		return false
	}
	return true
}

func isHyphenatedField(runes []rune, idx int, row map[string]any) bool {
	if len(row) == 0 || idx <= 0 || idx >= len(runes)-1 {
		return false
	}
	if unicode.IsSpace(runes[idx-1]) || unicode.IsSpace(runes[idx+1]) {
		return false
	}
	isFieldChar := func(r rune) bool {
		return !unicode.IsSpace(r) &&
			r != '(' && r != ')' && r != ',' &&
			r != '+' && r != '*' && r != '/' &&
			r != '"' && r != '\''
	}
	start := idx
	for start > 0 && isFieldChar(runes[start-1]) {
		// Stop before a leading unary minus (e.g. "-story-points" or "a + -story-points").
		if runes[start-1] == '-' && (start-1 == 0 || !isFieldChar(runes[start-2]) || runes[start-2] == '-') {
			break
		}
		start--
	}
	end := idx + 1
	for end < len(runes) && isFieldChar(runes[end]) {
		end++
	}
	_, ok := row[string(runes[start:end])]
	return ok
}

func evalArithmetic(left, right any, op string) (any, error) {
	l := toFloat(left)
	r := toFloat(right)

	switch op {
	case "+":
		return l + r, nil
	case "-":
		return l - r, nil
	case "*":
		return l * r, nil
	case "/":
		if r == 0 {
			return nil, fmt.Errorf("division by zero")
		}
		return l / r, nil
	default:
		return nil, fmt.Errorf("unknown operator: %s", op)
	}
}

func toFloat(v any) float64 {
	switch val := v.(type) {
	case float64:
		return val
	case float32:
		return float64(val)
	case int:
		return float64(val)
	case int64:
		return float64(val)
	case int32:
		return float64(val)
	case string:
		if f, err := strconv.ParseFloat(val, 64); err == nil {
			return f
		}
	}
	return 0
}

func length(v any) int {
	switch val := v.(type) {
	case string:
		return len(val)
	case []any:
		return len(val)
	default:
		return 0
	}
}

func round(val float64, precision int) float64 {
	multiplier := math.Pow(10, float64(precision))
	return math.Round(val*multiplier) / multiplier
}

func splitArgs(argsStr string) []string {
	var args []string
	var current strings.Builder
	depth := 0
	var quoteChar rune

	for _, ch := range argsStr {
		if quoteChar != 0 {
			if ch == quoteChar {
				quoteChar = 0
			}
			current.WriteRune(ch)
			continue
		}
		if ch == '"' || ch == '\'' {
			quoteChar = ch
			current.WriteRune(ch)
			continue
		}
		if ch == '(' {
			depth++
		}
		if ch == ')' {
			depth--
		}
		if depth == 0 && ch == ',' {
			args = append(args, strings.TrimSpace(current.String()))
			current.Reset()
			continue
		}
		current.WriteRune(ch)
	}
	if current.Len() > 0 || len(args) > 0 {
		args = append(args, strings.TrimSpace(current.String()))
	}
	return args
}
