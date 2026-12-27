package views

import (
	"math"
	"strings"
	"testing"
)

func TestEvalFormulaArithmetic(t *testing.T) {
	row := map[string]any{
		"a": 10.0,
		"b": 5.0,
	}

	tests := []struct {
		expr     string
		expected float64
	}{
		{"a + b", 15.0},
		{"a - b", 5.0},
		{"a * b", 50.0},
		{"a / b", 2.0},
	}

	for _, tt := range tests {
		result, err := EvalFormula(tt.expr, row)
		if err != nil {
			t.Errorf("EvalFormula(%q) error: %v", tt.expr, err)
			continue
		}
		if result != tt.expected {
			t.Errorf("EvalFormula(%q) = %v, want %v", tt.expr, result, tt.expected)
		}
	}
}

func TestEvalFormulaLength(t *testing.T) {
	row := map[string]any{
		"text": "hello",
		"list": []any{1, 2, 3},
	}

	tests := []struct {
		expr     string
		expected int
	}{
		{"length(text)", 5},
		{"length(list)", 3},
	}

	for _, tt := range tests {
		result, err := EvalFormula(tt.expr, row)
		if err != nil {
			t.Errorf("EvalFormula(%q) error: %v", tt.expr, err)
			continue
		}
		if result != tt.expected {
			t.Errorf("EvalFormula(%q) = %v, want %v", tt.expr, result, tt.expected)
		}
	}
}

func TestEvalFormulaRound(t *testing.T) {
	row := map[string]any{
		"value": 3.14159,
	}

	tests := []struct {
		expr     string
		expected float64
	}{
		{"round(value)", 3.0},
		{"round(value, 2)", 3.14},
	}

	for _, tt := range tests {
		result, err := EvalFormula(tt.expr, row)
		if err != nil {
			t.Errorf("EvalFormula(%q) error: %v", tt.expr, err)
			continue
		}
		if result != tt.expected {
			t.Errorf("EvalFormula(%q) = %v, want %v", tt.expr, result, tt.expected)
		}
	}
}

func TestEvalFormulaIf(t *testing.T) {
	row := map[string]any{
		"status": "done",
		"empty":  "",
	}

	tests := []struct {
		expr     string
		expected string
	}{
		{`if(status, "yes", "no")`, "yes"},
		{`if(empty, "yes", "no")`, "no"},
	}

	for _, tt := range tests {
		result, err := EvalFormula(tt.expr, row)
		if err != nil {
			t.Errorf("EvalFormula(%q) error: %v", tt.expr, err)
			continue
		}
		if result != tt.expected {
			t.Errorf("EvalFormula(%q) = %v, want %v", tt.expr, result, tt.expected)
		}
	}
}

func TestEvalFormulaFieldReference(t *testing.T) {
	row := map[string]any{
		"count": 42.0,
	}

	result, err := EvalFormula("count", row)
	if err != nil {
		t.Fatalf("EvalFormula error: %v", err)
	}
	if result != 42.0 {
		t.Errorf("expected 42.0, got %v", result)
	}
}

func TestEvalFormulaLiteral(t *testing.T) {
	row := map[string]any{}

	result, err := EvalFormula("100", row)
	if err != nil {
		t.Fatalf("EvalFormula error: %v", err)
	}
	if result != 100.0 {
		t.Errorf("expected 100.0, got %v", result)
	}
}

func TestEvalFormulaDivisionByZero(t *testing.T) {
	row := map[string]any{
		"a": 10.0,
	}

	_, err := EvalFormula("a / 0", row)
	if err == nil {
		t.Fatal("expected division by zero error")
	}
	if !strings.Contains(err.Error(), "division by zero") {
		t.Errorf("expected division by zero error, got: %v", err)
	}
}

// --- Additional edge case tests ---

func TestFormulaOperatorPrecedence(t *testing.T) {
	row := map[string]any{}
	result, err := EvalFormula("2 + 3 * 4", row)
	if err != nil {
		t.Fatal(err)
	}
	f := result.(float64)
	if f != 14.0 {
		t.Errorf("2 + 3 * 4 = %v, want 14", f)
	}
}

func TestFormulaLeftAssociativity(t *testing.T) {
	row := map[string]any{}
	result, err := EvalFormula("10 - 3 - 2", row)
	if err != nil {
		t.Fatal(err)
	}
	f := result.(float64)
	if f != 5.0 {
		t.Errorf("10 - 3 - 2 = %v, want 5", f)
	}
}

func TestFormulaMixedPrecedence(t *testing.T) {
	row := map[string]any{}
	result, err := EvalFormula("1 + 2 * 3 + 4", row)
	if err != nil {
		t.Fatal(err)
	}
	f := result.(float64)
	if f != 11.0 {
		t.Errorf("1 + 2 * 3 + 4 = %v, want 11", f)
	}
}

func TestFormulaNestedRound(t *testing.T) {
	row := map[string]any{"x": 3.14159}
	result, err := EvalFormula("round(x, 2)", row)
	if err != nil {
		t.Fatal(err)
	}
	if result.(float64) != 3.14 {
		t.Errorf("round(3.14159, 2) = %v, want 3.14", result)
	}
}

func TestFormulaEmptyString(t *testing.T) {
	_, err := EvalFormula("", map[string]any{})
	if err == nil {
		t.Error("expected error for empty expression")
	}
}

func TestFormulaFieldReference(t *testing.T) {
	row := map[string]any{"name": "hello"}
	result, err := EvalFormula("name", row)
	if err != nil {
		t.Fatal(err)
	}
	if result != "hello" {
		t.Errorf("field reference = %v, want 'hello'", result)
	}
}

func TestEvalFormulaParenthesesAndComposition(t *testing.T) {
	row := map[string]any{
		"a":            10.0,
		"b":            5.0,
		"text":         "hello",
		"list":         []any{1, 2, 3},
		"value":        3.14159,
		"story-points": 5.0,
		"status":       "done",
	}

	tests := []struct {
		expr string
		want float64
	}{
		{"(a + b) * 2", 30.0},
		{"2 * (a + b)", 30.0},
		{"((a + b) * (a - b))", 75.0},
		{"(1 + 2) * (3 + 4)", 21.0},
		{"1 + length(text)", 6.0},
		{"length(text) + 1", 6.0},
		{"length(text) + length(list)", 8.0},
		{"round(value * 2, 2) + 1", 7.28},
		{"round((a + b) / 4, 1) * 2", 7.6},
		{"10 + -5", 5.0},
		{"10 - -5", 15.0},
		{"10 * -2", -20.0},
		{"-(a + b)", -15.0},
		{"-5 + 3", -2.0},
		{"1e-3 + 2", 2.001},
		{"story-points", 5.0},
		{"story-points * 2", 10.0},
		{"story-points - 2", 3.0},
		{"-story-points", -5.0},
		{"a + -story-points", 5.0},
		{`length("hello (world)") + 1`, 14.0},
		{`if(status, (a + b) * 2, 0)`, 30.0},
		{`if(status, round(value, 2), 0)`, 3.14},
	}

	for _, tt := range tests {
		got, err := EvalFormula(tt.expr, row)
		if err != nil {
			t.Errorf("EvalFormula(%q) error: %v", tt.expr, err)
			continue
		}
		gotFloat, ok := got.(float64)
		if !ok {
			t.Errorf("EvalFormula(%q) returned %T (%v), want float64", tt.expr, got, got)
			continue
		}
		if math.Abs(gotFloat-tt.want) > 1e-9 {
			t.Errorf("EvalFormula(%q) = %v, want %v", tt.expr, gotFloat, tt.want)
		}
	}
}

func TestEvalFormulaQuotesAndUnicode(t *testing.T) {
	row := map[string]any{
		"status": "done",
		"ī_val":  7.0,
		"ĭ_val":  4.0,
	}

	strTests := []struct {
		expr string
		want string
	}{
		{`"hello (world)"`, "hello (world)"},
		{`'hello (world)'`, "hello (world)"},
		{`if(status, "it's ok, really", "no")`, "it's ok, really"},
		{`if(status, 'say "hi, there"', "no")`, `say "hi, there"`},
		{`if(status, "", "fallback")`, ""},
		{`"ī+ĭ"`, "ī+ĭ"},
	}

	for _, tt := range strTests {
		got, err := EvalFormula(tt.expr, row)
		if err != nil {
			t.Errorf("EvalFormula(%q) error: %v", tt.expr, err)
			continue
		}
		if got != tt.want {
			t.Errorf("EvalFormula(%q) = %q, want %q", tt.expr, got, tt.want)
		}
	}

	got, err := EvalFormula("ī_val + ĭ_val", row)
	if err != nil {
		t.Fatalf("EvalFormula Unicode field error: %v", err)
	}
	if got != 11.0 {
		t.Errorf("EvalFormula(ī_val + ĭ_val) = %v, want 11", got)
	}
}

func TestEvalFormulaErrorPropagation(t *testing.T) {
	row := map[string]any{"a": 10.0}

	_, err := EvalFormula("1 + a / 0", row)
	if err == nil || !strings.Contains(err.Error(), "division by zero") {
		t.Errorf("EvalFormula(1 + a / 0) err = %v, want division by zero", err)
	}

	_, err = EvalFormula("1 + missing", row)
	if err == nil || err.Error() != "unknown expression: missing" {
		t.Errorf("EvalFormula(1 + missing) err = %v, want %q", err, "unknown expression: missing")
	}
}

func TestEvalFormulaMalformedInputs(t *testing.T) {
	row := map[string]any{
		"a":     10.0,
		"b":     5.0,
		"text":  "hello",
		"list":  []any{1, 2},
		"value": 3.14,
	}

	badExprs := []string{
		`"`,
		`'`,
		`"unclosed`,
		`"a" "b"`,
		`()`,
		`(a + b`,
		`a + b)`,
		`length(text) extra`,
		`length(text) length(list)`,
		`(1 + 2)(3 + 4)`,
		`length()`,
		`length(text, list)`,
		`round(value, 2, 3)`,
		`round(value, )`,
		`a +`,
	}

	for _, expr := range badExprs {
		got, err := EvalFormula(expr, row)
		if err == nil {
			t.Errorf("EvalFormula(%q) = %v, want error", expr, got)
		}
	}
}
