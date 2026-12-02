package language

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestV2ExamplePrograms(t *testing.T) {
	tests := []struct {
		name   string
		inputs []string
		output string
	}{
		{"notas_acima_da_media", []string{"8", "6", "9", "5"}, "Média: 7\n8\n9\n"},
		{"notas_acima_da_media", []string{"7", "7", "7", "7"}, "Média: 7\n"},
		{"robo_com_obstaculos", []string{"4", "direita", "baixo", "direita", "baixo"}, "Robô em (2, 1)\n"},
		{"robo_com_obstaculos", []string{"3", "cima", "esquerda", "direita"}, "Robô em (0, 0)\n"},
		{"menu_do_cofrinho", []string{"1", "20", "2", "5", "3", "0"}, "Saldo: 15\n"},
		{"menu_do_cofrinho", []string{"1", "4", "2", "5", "8", "3", "0"}, "Saque recusado\nOpção inválida\nSaldo: 4\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source, err := os.ReadFile(filepath.Join("..", "..", "examples", "v2", tt.name+".cam"))
			if err != nil {
				t.Fatal(err)
			}
			host := &readExecutionHost{inputs: tt.inputs}
			result := Run(t.Context(), string(source), host.callbacks())
			requireSuccessfulExecution(t, result)
			if host.readCalls != len(tt.inputs) || host.output() != tt.output {
				t.Fatalf("reads=%d output=%q", host.readCalls, host.output())
			}
		})
	}
}

func TestV2RejectsInvalidProgramsBeforeExecution(t *testing.T) {
	tests := []struct{ name, source, want string }{
		{"old command", "exiba 1", "'='"},
		{"zero dimension", "var v[0]: texto", "inteiro positivo"},
		{"negative dimension", "var v[-2]: numero", "inteiro positivo"},
		{"fractional dimension", "var v[2.5]: numero", "inteiro positivo"},
		{"oversized dimension", "var v[9007199254740992]: numero", "maior tamanho permitido, 9007199254740991"},
		{"rank three", "var v[1][1][1]: logico", "duas para uma matriz"},
		{"missing element type", "var v[1] = {1}", "tipo dos elementos"},
		{"extra vector element", "var v[2]: numero = {1,2,3}", "precisa de 2 valores, mas recebeu 3"},
		{"missing vector element", "var v[1]: logico = {}", "recebeu 0"},
		{"wrong number of rows", "var m[2][2]: texto = {{\"a\",\"b\"}}", "precisa de 2 linhas, mas recebeu 1"},
		{"ragged matrix", "var m[2][2]: numero = {{1,2},{3}}", "linha 1"},
		{"wrong rank initializer", "var m[1][2]: numero = {1,2}", "uma lista por linha"},
		{"heterogeneous", "var v[2]: logico = {verdadeiro,1}", "recebeu numero"},
		{"element assignment type", "var v[1]: numero\nv[0] = falso", "recebeu logico"},
		{"below zero", "var v[3]: numero\nescreva v[-1]", "índice -1 de \"v\" é inválido. Use um número inteiro de 0 a 2"},
		{"past last column", "var m[2][3]: numero\nm[1][3]=0", "índice 3 de \"m\" é inválido. Use um número inteiro de 0 a 2"},
		{"fractional index", "var v[2]: numero\nescreva v[0.5]", "índice 0.5"},
		{"wrong type with dynamic extent", "var n=2\nvar v[n]:numero\nescreva v[\"fim\"]", "índice \"fim\" de \"v\" é inválido. Use um número inteiro de 0 a tamanho(v) - 1"},
		{"negative index with dynamic row count", "var n=2\nvar m[n][3]:numero\nescreva m[-1][0]", "de 0 a linhas(m) - 1"},
		{"non-numeric index", "var v[2]: numero\nescreva v[\"x\"]", "índice \"x\""},
		{"missing matrix index", "var m[1][1]: numero\nescreva m[0]", "dois índices"},
		{"dimension function rank", "var v[2]: numero\nescreva linhas(v)", "uma matriz"},
		{"collection is not scalar", "var v[2]: numero\nescreva v", "uma posição"},
		{"duplicate case", "escolha 1:\n    caso 1:\n        escreva 1\n    caso 1.0:\n        escreva 2", "linha 2, coluna 5"},
		{"case type", "escolha 1:\n    caso \"1\":\n        escreva 2", "tipo numero"},
		{"case with substitution", "var x=1\nescolha \"1\":\n    caso \"$x\":\n        escreva 2", "valor literal"},
		{"break in unlooped case", "escolha 1:\n    caso 1:\n        pare", "dentro de um laço"},
		{"break across calls", "funcao sair():\n    pare\nenquanto verdadeiro:\n    sair()", "dentro de um laço"},
		{"return type", "funcao f() como numero:\n    retorne falso", "recebeu logico"},
		{"bare typed return", "funcao f() como texto:\n    retorne", "com um valor"},
		{"falls through", "funcao f(logico: sim) como numero:\n    se sim:\n        retorne 1", "pode terminar"},
		{"choice with no default", "funcao f(numero: n) como numero:\n    escolha n:\n        caso 1:\n            retorne n", "pode terminar"},
		{"loop may not run", "funcao f(logico: sim) como numero:\n    enquanto sim:\n        retorne 1", "pode terminar"},
		{"break may reach end", "funcao f(logico: sim) como numero:\n    enquanto verdadeiro:\n        se sim:\n            pare\n        retorne 2", "pode terminar"},
		{"void used as value", "funcao f():\n    escreva 1\nescreva f()", "não devolve"},
		{"task returns value", "funcao f():\n    retorne 1", "declare o tipo"},
		{"return outside", "retorne 1", "dentro de uma função"},
		{"wrong arity", "funcao f(numero: x):\n    escreva x\nf()", "espera 1 argumento"},
		{"wrong argument type", "funcao f(numero: x):\n    escreva x\nf(\"1\")", "recebeu texto"},
		{"duplicate parameter", "funcao f(numero: x,texto: x):\n    escreva x", "mais de uma vez"},
		{"nested function", "funcao f():\n    funcao g():\n        escreva 1", "nível principal"},
		{"recursive cycle", "funcao a():\n    b()\nfuncao b():\n    a()", "sem recursão"},
		{"direct recursion", "funcao a():\n    a()", "sem recursão"},
		{"no collection parameters", "funcao f(numero: n):\n    escreva n\nvar v[1]:numero={1}\nf(v)", "uma posição"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			host := &readExecutionHost{}
			result := Run(t.Context(), tt.source, host.callbacks())
			issues := slices.Concat(result.LexicalDiagnostics, result.SyntacticDiagnostics, result.SemanticDiagnostics)
			found := slices.ContainsFunc(issues, func(d Diagnostic) bool { return d.Line > 0 && d.Column > 0 && strings.Contains(d.Message, tt.want) })
			if result.Started || !found || len(host.events) != 0 || host.readCalls != 0 || host.output() != "" {
				t.Fatalf("started=%v, want %q, diagnostics=%v", result.Started, tt.want, issues)
			}
			checked := Check(tt.source)
			editor := slices.Concat(checked.LexicalDiagnostics, checked.SyntacticDiagnostics, checked.SemanticDiagnostics)
			if !slices.ContainsFunc(editor, func(d SourceDiagnostic) bool { return strings.Contains(d.Message, tt.want) }) {
				t.Fatalf("editor diagnostics: %v", editor)
			}
		})
	}
}

func TestV2ComputedDimensionsAndIndices(t *testing.T) {
	tests := []struct{ source, want string }{
		{"var n=0\nvar v[n]:numero", "dimensão 0"},
		{"var n=2\nvar v[n]:numero={1}", "precisa de 2 valores"},
		{"var n=2\nvar v[n]:numero\nv[0]=0\nescreva v[1]", "v[1] ainda não recebeu"},
		{"var m[2][2]:texto\nm[1][0]=\"\"\nescreva m[0][1]", "m[0][1] ainda não recebeu"},
		{"var n=-1\nvar v[2]:numero\nescreva v[n]", "índice -1 de \"v\" é inválido. Use um número inteiro de 0 a 1"},
		{"var n=1.5\nvar m[3][4]:numero\nm[0][n]=1", "índice 1.5 de \"m\" é inválido. Use um número inteiro de 0 a 3"},
	}
	for _, tt := range tests {
		host := &readExecutionHost{}
		r := Run(t.Context(), tt.source, host.callbacks())
		if !r.Started || len(r.RuntimeDiagnostics) != 1 || !strings.Contains(r.RuntimeDiagnostics[0].Message, tt.want) {
			t.Errorf("%s: %v / %v", tt.source, r.SemanticDiagnostics, r.RuntimeDiagnostics)
		}
	}
}

func TestV2ChoiceOnceAndFunctionFrames(t *testing.T) {
	source := `funcao proxima() como texto:
    var escolha_lida: texto
    leia escolha_lida
    retorne escolha_lida
var x = 90
escolha proxima():
    caso "a":
        escreva dobro(dobro(2))
    caso "b":
        escreva 99
escolha -1:
    caso -2:
        escreva 100
escreva x
funcao dobro(numero: x) como numero:
    x = x * 2
    retorne x`
	host := &readExecutionHost{inputs: []string{"a"}}
	requireSuccessfulExecution(t, Run(t.Context(), source, host.callbacks()))
	if host.readCalls != 1 || host.output() != "8\n90\n" {
		t.Fatalf("reads=%d output=%q", host.readCalls, host.output())
	}
	calls := eventsOfCategory(host.events, EventFunctionCall)
	returns := eventsOfCategory(host.events, EventFunctionReturn)
	choices := eventsOfCategory(host.events, EventChoice)
	if len(calls) != 3 || calls[1].Function.Arguments[0].Value != numberValue(2) || calls[2].Function.Arguments[0].Value != numberValue(4) ||
		*returns[2].Function.Result != numberValue(8) || len(choices) != 2 || choices[0].Position.Line != 7 || choices[0].Choice.Branch != "caso" || choices[1].Choice.Branch != "nenhum" {
		t.Fatal("wrong call or selection events")
	}
}

func TestV2ReturnsAndNearestLoop(t *testing.T) {
	source := `funcao primeira() como numero:
    para i em 3..5:
        retorne i
funcao pronta() como logico:
    repita:
        retorne verdadeiro
    enquanto falso
funcao nome(logico: valor) como texto:
    escolha valor:
        caso verdadeiro:
            retorne "sim"
        caso falso:
            retorne "não"
funcao tarefa():
    enquanto verdadeiro:
        pare
    retorne
para n em 1..2:
    tarefa()
    enquanto verdadeiro:
        escolha n:
            caso 1:
                pare
            outro:
                pare
    escreva n
escreva primeira(), nome(pronta())`
	host := &readExecutionHost{}
	requireSuccessfulExecution(t, Run(t.Context(), source, host.callbacks()))
	if host.output() != "1\n2\n3 sim\n" {
		t.Fatal(host.output())
	}
	breaks := eventsOfCategory(host.events, EventLoopBreak)
	if len(breaks) != 4 || breaks[0].LoopBreak.LoopPosition.Line != 15 || breaks[1].LoopBreak.LoopPosition.Line != 20 {
		t.Fatalf("breaks=%v", breaks)
	}
}

func TestV2ReturnsOnReachablePaths(t *testing.T) {
	source := `funcao literal() como numero:
    escolha 1:
        caso 2:
            escreva "outro valor"
        caso 1:
            retorne 5
funcao ambos(logico: ativo) como numero:
    escolha ativo:
        caso verdadeiro:
            retorne 6
        caso falso:
            retorne 7
        outro:
            escreva "sem correspondência"
funcao ultima() como numero:
    var n: numero
    enquanto falso:
        escreva n
    para i em 2..1:
        n = i
    retorne n
escreva literal(), ambos(falso), ultima()`
	host := &readExecutionHost{}
	requireSuccessfulExecution(t, Run(t.Context(), source, host.callbacks()))
	if got := host.output(); got != "5 7 1\n" {
		t.Fatal(got)
	}
}

func TestV2ElementEventsAndInterpolation(t *testing.T) {
	source := `var n=2
var grade[n][2]:texto={{"a","b"},{"c","d"}}
n=1
leia grade[0][1]
escreva "${grade[0][1]}", linhas(grade), colunas(grade)`
	host := &readExecutionHost{inputs: []string{"Olá"}}
	requireSuccessfulExecution(t, Run(t.Context(), source, host.callbacks()))
	writes := eventsOfCategory(host.events, EventElementWrite)
	reads := eventsOfCategory(host.events, EventElementRead)
	if len(writes) != 5 || writes[1].Element.Value != textValue("b") || len(reads) != 1 || !slices.Equal(reads[0].Element.Indices, []int64{0, 1}) || reads[0].Element.Value != textValue("Olá") || host.output() != "Olá 2 2\n" {
		t.Fatalf("writes=%d reads=%d output=%q", len(writes), len(reads), host.output())
	}
}

func TestV2IndexedReadPreservesHostFailure(t *testing.T) {
	failure := errors.New("event sink failed")
	host := Host{Read: func(context.Context, InputRequest) (string, error) { return "3", nil }, Emit: func(_ context.Context, e Event) error {
		if e.Category == EventElementWrite {
			return failure
		}
		return nil
	}}
	r := Run(t.Context(), "var v[1]:numero\nleia v[0]", host)
	if !errors.Is(r.Err, failure) || len(r.RuntimeDiagnostics) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestV2IncompleteProgramsAreSafeToCheck(t *testing.T) {
	for _, name := range []string{"notas_acima_da_media", "robo_com_obstaculos", "menu_do_cofrinho"} {
		src, err := os.ReadFile(filepath.Join("..", "..", "examples", "v2", name+".cam"))
		if err != nil {
			t.Fatal(err)
		}
		for offset := range string(src) {
			Check(string(src[:offset]))
		}
	}
}
