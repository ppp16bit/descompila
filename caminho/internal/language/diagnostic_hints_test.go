package language

import (
	"strings"
	"testing"
)

func TestCheckProvidesHintsForSourceDiagnostics(t *testing.T) {
	tests := []struct {
		stage, code, source string
	}{
		{"lexical", "unterminated_string", `exiba "Olá`},
		{"lexical", "inconsistent_indentation", "se verdadeiro:\n    exiba 1\n  exiba 2"},
		{"lexical", "standalone_exclamation", "exiba !verdadeiro"},
		{"lexical", "standalone_dot", "exiba 1."},
		{"lexical", "unknown_symbol", "exiba @"},
		{"lexical", "invisible_character", "\ufeff"},
		{"lexical", "invalid_utf8", "exiba \xff"},
		{"syntax", "unexpected_indentation", "    exiba 1"},
		{"syntax", "missing_indented_block", "se verdadeiro:\nexiba 1"},
		{"syntax", "orphaned_else", "senao:\n    exiba 1"},
		{"syntax", "unexpected_command_start", "2 + 3"},
		{"syntax", "unexpected_command_end", "exiba 1 exiba 2"},
		{"syntax", "missing_variable_name", "var"},
		{"syntax", "missing_assignment_equals", "idade 10"},
		{"syntax", "missing_assignment_value", "var idade ="},
		{"syntax", "invalid_type_name", "var idade: inteiro"},
		{"syntax", "missing_read_variable", "leia 10"},
		{"syntax", "missing_output_value", "exiba"},
		{"syntax", "missing_for_iterator", "para 1 em 1..3:\n    exiba 1"},
		{"syntax", "incomplete_for_range", "para i em 1 3:\n    exiba i"},
		{"syntax", "missing_repeat_condition", "repita:\n    exiba 1"},
		{"syntax", "missing_condition", "se:\n    exiba 1"},
		{"syntax", "incomplete_parentheses", "exiba (2 + 3"},
		{"syntax", "missing_unary_operand", "exiba nao"},
		{"syntax", "missing_binary_operand", "exiba 2 +"},
		{"syntax", "chained_comparison", "exiba 1 < 10 < 18"},
		{"syntax", "unexpected_expression_token", "exiba (:)"},
		{"syntax", "comment_inside_interpolation", `exiba "${1 # comentário}"`},
		{"syntax", "unclosed_interpolation", `exiba "Total: ${2 + 3"`},
		{"syntax", "nested_interpolation", `exiba "${${1}}"`},
		{"syntax", "invalid_interpolation_name", `exiba "$se"`},
		{"syntax", "invalid_interpolation_expression", `exiba "${}"`},
		{"syntax", "invalid_interpolation_symbol", `exiba "${2 + @}"`},
		{"syntax", "missing_binary_operand", `exiba "${2 + }"`},
		{"semantic", "break_outside_loop", "pare"},
		{"semantic", "missing_variable_type_or_value", "var idade"},
		{"semantic", "redeclared_variable", "var idade = 12\nvar idade = 13"},
		{"semantic", "redeclared_for_iterator", "var i = 0\npara i em 1..3:\n    exiba i"},
		{"semantic", "assignment_to_for_iterator", "para i em 1..3:\n    i = 2"},
		{"semantic", "read_into_for_iterator", "para i em 1..3:\n    leia i"},
		{"semantic", "read_without_variable_type", "var idade\nleia idade"},
		{"semantic", "uninitialized_variable", "var nome: texto\nexiba nome"},
	}
	for _, tt := range tests {
		t.Run(tt.stage+"/"+tt.code, func(t *testing.T) {
			result := Check(tt.source)
			var diagnostics []SourceDiagnostic
			switch tt.stage {
			case "lexical":
				diagnostics = result.LexicalDiagnostics
			case "syntax":
				diagnostics = result.SyntacticDiagnostics
			case "semantic":
				diagnostics = result.SemanticDiagnostics
			}
			for _, issue := range diagnostics {
				if issue.Hint != nil && issue.Hint.Code == tt.code && strings.TrimSpace(issue.Hint.Message) != "" {
					return
				}
			}
			t.Fatalf("no %s hint for %q: %+v", tt.code, tt.source, diagnostics)
		})
	}
}

func TestCheckKeepsHintAtThePositionInsideInterpolation(t *testing.T) {
	result := Check("exiba 1\n" + `exiba "😀 ${ 2 + @ }"`)
	if len(result.SyntacticDiagnostics) != 1 {
		t.Fatalf("syntax diagnostics: %+v", result.SyntacticDiagnostics)
	}
	issue := result.SyntacticDiagnostics[0]
	if issue.Line != 2 || issue.Column != 17 || issue.Hint == nil || issue.Hint.Code != "invalid_interpolation_symbol" {
		t.Fatalf("expected a hint on the embedded symbol: %+v", issue)
	}
}
