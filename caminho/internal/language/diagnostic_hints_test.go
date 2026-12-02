package language

import (
	"strings"
	"testing"
)

func TestCheckProvidesHintsForSourceDiagnostics(t *testing.T) {
	tests := []struct {
		stage, code, source string
	}{
		{"lexical", "unterminated_string", `escreva "Olá`},
		{"lexical", "inconsistent_indentation", "se verdadeiro:\n    escreva 1\n  escreva 2"},
		{"lexical", "standalone_exclamation", "escreva !verdadeiro"},
		{"lexical", "standalone_dot", "escreva 1."},
		{"lexical", "unknown_symbol", "escreva @"},
		{"lexical", "invisible_character", "\ufeff"},
		{"lexical", "invalid_utf8", "escreva \xff"},
		{"syntax", "unexpected_indentation", "    escreva 1"},
		{"syntax", "missing_indented_block", "se verdadeiro:\nescreva 1"},
		{"syntax", "orphaned_else", "senao:\n    escreva 1"},
		{"syntax", "unexpected_command_start", "2 + 3"},
		{"syntax", "unexpected_command_end", "escreva 1 escreva 2"},
		{"syntax", "missing_variable_name", "var"},
		{"syntax", "missing_assignment_equals", "idade 10"},
		{"syntax", "missing_assignment_value", "var idade ="},
		{"syntax", "invalid_type_name", "var idade: inteiro"},
		{"syntax", "missing_read_variable", "leia 10"},
		{"syntax", "missing_output_value", "escreva"},
		{"syntax", "missing_for_iterator", "para 1 em 1..3:\n    escreva 1"},
		{"syntax", "incomplete_for_range", "para i em 1 3:\n    escreva i"},
		{"syntax", "missing_repeat_condition", "repita:\n    escreva 1"},
		{"syntax", "missing_condition", "se:\n    escreva 1"},
		{"syntax", "incomplete_parentheses", "escreva (2 + 3"},
		{"syntax", "missing_unary_operand", "escreva nao"},
		{"syntax", "missing_binary_operand", "escreva 2 +"},
		{"syntax", "chained_comparison", "escreva 1 < 10 < 18"},
		{"syntax", "unexpected_expression_token", "escreva (:)"},
		{"syntax", "comment_inside_interpolation", `escreva "${1 # comentário}"`},
		{"syntax", "unclosed_interpolation", `escreva "Total: ${2 + 3"`},
		{"syntax", "nested_interpolation", `escreva "${${1}}"`},
		{"syntax", "invalid_interpolation_name", `escreva "$se"`},
		{"syntax", "invalid_interpolation_expression", `escreva "${}"`},
		{"syntax", "invalid_interpolation_symbol", `escreva "${2 + @}"`},
		{"syntax", "missing_binary_operand", `escreva "${2 + }"`},
		{"semantic", "break_outside_loop", "pare"},
		{"semantic", "missing_variable_type_or_value", "var idade"},
		{"semantic", "redeclared_variable", "var idade = 12\nvar idade = 13"},
		{"semantic", "redeclared_for_iterator", "var i = 0\npara i em 1..3:\n    escreva i"},
		{"semantic", "assignment_to_for_iterator", "para i em 1..3:\n    i = 2"},
		{"semantic", "read_into_for_iterator", "para i em 1..3:\n    leia i"},
		{"semantic", "read_without_variable_type", "var idade\nleia idade"},
		{"semantic", "uninitialized_variable", "var nome: texto\nescreva nome"},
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
	result := Check("escreva 1\n" + `escreva "😀 ${ 2 + @ }"`)
	if len(result.SyntacticDiagnostics) != 1 {
		t.Fatalf("syntax diagnostics: %+v", result.SyntacticDiagnostics)
	}
	issue := result.SyntacticDiagnostics[0]
	if issue.Line != 2 || issue.Column != 19 || issue.Hint == nil || issue.Hint.Code != "invalid_interpolation_symbol" {
		t.Fatalf("expected a hint on the embedded symbol: %+v", issue)
	}
}
