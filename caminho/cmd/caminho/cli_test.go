package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
)

func TestCLIHelpAndUsage(t *testing.T) {
	t.Run("help", func(t *testing.T) {
		stdout, stderr, code := runCLIForTest(t, []string{"--help"}, "", "")
		if code != exitSuccess || !strings.Contains(stdout, "caminho --explicar arquivo.cam") || stderr != "" {
			t.Fatalf("help: code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
	})

	for _, test := range []struct {
		name string
		args []string
		want string
	}{
		{name: "missing file", want: "informe um arquivo"},
		{name: "unknown option", args: []string{"--desconhecida"}, want: "opção desconhecida"},
		{name: "extra file", args: []string{"um.cam", "dois.cam"}, want: "somente um arquivo"},
		{name: "help with file", args: []string{"--help", "programa.cam"}, want: "--help deve ser usado"},
		{name: "duplicate explain", args: []string{"--explicar", "programa.cam", "--explicar"}, want: "mais de uma vez"},
	} {
		t.Run(test.name, func(t *testing.T) {
			stdout, stderr, code := runCLIForTest(t, test.args, "", "")
			if code != exitUsage || stdout != "" || !strings.Contains(stderr, test.want) || !strings.Contains(stderr, "Uso:") {
				t.Fatalf("usage: code=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
		})
	}
}

func TestCLIReadsOneFileAndAcceptsExplainOnEitherSide(t *testing.T) {
	for _, args := range [][]string{{"--explicar", "programa"}, {"programa", "--explicar"}} {
		stdout, stderr, code := runCLIForTest(t, args, "escreva 42", "")
		if code != exitSuccess || stdout != "42\n" || !strings.Contains(stderr, "Execução iniciada") {
			t.Fatalf("args=%v code=%d stdout=%q stderr=%q", args, code, stdout, stderr)
		}
	}
}

func TestCLIMissingFile(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := runCLI(context.Background(), []string{"ausente.cam"}, cliDependencies{
		stdout: &stdout,
		stderr: &stderr,
		readFile: func(string) ([]byte, error) {
			return nil, os.ErrNotExist
		},
	})
	if code != exitFailure || stdout.Len() != 0 || !strings.Contains(stderr.String(), "não foi possível ler") {
		t.Fatalf("missing file: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestCLIRunsValidProgramWithoutExplanations(t *testing.T) {
	stdout, stderr, code := runCLIForTest(t, []string{"programa.cam"}, `escreva "Olá"`, "")
	if code != exitSuccess || stdout != "Olá\n" || stderr != "" {
		t.Fatalf("valid program: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestCLIReportsEachDiagnosticStageOnce(t *testing.T) {
	for _, test := range []struct {
		name, source, message string
	}{
		{name: "lexical", source: "escreva @", message: "não é reconhecido pela linguagem"},
		{name: "syntactic", source: "escreva", message: "expressão"},
		{name: "semantic", source: "escreva ausente", message: "não foi declarada"},
		{name: "runtime", source: "escreva 1 / 0", message: "dividir um número por zero"},
	} {
		t.Run(test.name, func(t *testing.T) {
			stdout, stderr, code := runCLIForTest(t, []string{"--explicar", "erro.cam"}, test.source, "")
			if code != exitFailure || stdout != "" || !strings.Contains(stderr, "erro.cam:1:") {
				t.Fatalf("diagnostic: code=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
			if count := strings.Count(strings.ToLower(stderr), strings.ToLower(test.message)); count != 1 {
				t.Fatalf("message %q count=%d in %q", test.message, count, stderr)
			}
		})
	}
}

func TestCLIExplainModePreservesEventOrderAndValues(t *testing.T) {
	source := strings.Join([]string{
		"var idade: numero",
		"leia idade",
		"se idade >= 18:",
		`    escreva "adulto"`,
		"senao:",
		`    escreva "jovem"`,
		"para i em 1..2:",
		`    escreva "i=$i"`,
	}, "\n")
	stdout, stderr, code := runCLIForTest(t, []string{"--explicar", "programa.cam"}, source, "15\n")
	if code != exitSuccess || stdout != "jovem\ni=1\ni=2\n" {
		t.Fatalf("explain: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	wantInOrder := []string{
		"Execução iniciada",
		`A variável "idade" foi declarada como numero, sem valor`,
		`Aguardando um valor numero para "idade"`,
		`"idade" recebeu 15`,
		"Operação: 15 >= 18 → falso",
		"O ramo senao foi selecionado",
		"Saída do programa concluída",
		`O laço para usará "i" de 1 até 2, direção crescente e passo 1`,
		`Iteração 1 de para iniciada com "i" = 1`,
		`Iteração 2 de para iniciada com "i" = 2`,
		"intervalo concluído",
		"Execução concluída",
	}
	position := 0
	for _, part := range wantInOrder {
		index := strings.Index(stderr[position:], part)
		if index < 0 {
			t.Fatalf("missing %q after byte %d in:\n%s", part, position, stderr)
		}
		position += index + len(part)
	}
	if strings.Contains(stderr, "jovem\n") || strings.Contains(stderr, "i=1\n") {
		t.Fatalf("explanations repeated program output: %q", stderr)
	}
}

func TestCLIReadsPrimitiveInputsAndLineEndings(t *testing.T) {
	for _, test := range []struct {
		name, declaration, input, want string
	}{
		{name: "number LF", declaration: "numero", input: "12.5\n", want: "12.5\n"},
		{name: "logical CRLF", declaration: "logico", input: "verdadeiro\r\n", want: "verdadeiro\n"},
		{name: "text spaces", declaration: "texto", input: "  texto  \n", want: "  texto  \n"},
		{name: "empty text", declaration: "texto", input: "\n", want: "\n"},
		{name: "last line without terminator", declaration: "texto", input: "final", want: "final\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := "var valor: " + test.declaration + "\nleia valor\nescreva valor"
			stdout, stderr, code := runCLIForTest(t, []string{"entrada.cam"}, source, test.input)
			if code != exitSuccess || stdout != test.want || stderr != "" {
				t.Fatalf("input: code=%d stdout=%q stderr=%q", code, stdout, stderr)
			}
		})
	}
}

func TestCLIAcceptsInputLongerThanScannerLimit(t *testing.T) {
	line := strings.Repeat("á", 70_000)
	stdout, stderr, code := runCLIForTest(t, []string{"longo.cam"}, "var valor: texto\nleia valor\nescreva valor", line+"\n")
	if code != exitSuccess || stdout != line+"\n" || stderr != "" {
		t.Fatalf("long input: code=%d outputBytes=%d stderr=%q", code, len(stdout), stderr)
	}
}

func TestCLIEOFAndReadFailure(t *testing.T) {
	for _, test := range []struct {
		name   string
		reader io.Reader
		want   string
	}{
		{name: "empty EOF", reader: strings.NewReader(""), want: "nenhuma entrada disponível"},
		{name: "reader error", reader: errorReader{err: errors.New("falha física")}, want: "falha física"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := runCLI(context.Background(), []string{"entrada.cam"}, cliDependencies{
				stdin:    test.reader,
				stdout:   &stdout,
				stderr:   &stderr,
				readFile: sourceFile("var valor: texto\nleia valor"),
			})
			if code != exitFailure || stdout.Len() != 0 || !strings.Contains(stderr.String(), test.want) {
				t.Fatalf("read failure: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
		})
	}
}

func TestCLIReadFailurePreservesPreviousOutput(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := runCLI(context.Background(), []string{"entrada.cam"}, cliDependencies{
		stdin:    errorReader{err: errors.New("falha física")},
		stdout:   &stdout,
		stderr:   &stderr,
		readFile: sourceFile("escreva 1\nvar valor: texto\nleia valor\nescreva 2"),
	})
	if code != exitFailure || stdout.String() != "1\n" || !strings.Contains(stderr.String(), "falha física") {
		t.Fatalf("read failure after output: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestCLIInvalidInputDoesNotRetry(t *testing.T) {
	reader := &oneByteReader{data: []byte("inválido\n12\n")}
	var stdout, stderr bytes.Buffer
	code := runCLI(context.Background(), []string{"entrada.cam"}, cliDependencies{
		stdin:    reader,
		stdout:   &stdout,
		stderr:   &stderr,
		readFile: sourceFile("var valor: numero\nleia valor"),
	})
	if code != exitFailure || stdout.Len() != 0 || !strings.Contains(stderr.String(), "não é válida") {
		t.Fatalf("invalid input: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if remaining := string(reader.data[reader.position:]); remaining != "12\n" {
		t.Fatalf("input was retried or consumed ahead: remaining=%q", remaining)
	}
}

func TestCLIWriteFailuresAndPreviousOutput(t *testing.T) {
	t.Run("partial write with error", func(t *testing.T) {
		var stderr bytes.Buffer
		writer := &failingWriter{limit: 2, err: io.ErrClosedPipe}
		code := runCLI(context.Background(), []string{"saida.cam"}, cliDependencies{
			stdout:   writer,
			stderr:   &stderr,
			readFile: sourceFile(`escreva "texto"`),
		})
		if code != exitFailure || writer.output.String() != "te" || !strings.Contains(stderr.String(), "closed pipe") {
			t.Fatalf("write failure: code=%d output=%q stderr=%q", code, writer.output.String(), stderr.String())
		}
	})

	t.Run("partial write without error", func(t *testing.T) {
		var stderr bytes.Buffer
		writer := &failingWriter{limit: 2}
		code := runCLI(context.Background(), []string{"saida.cam"}, cliDependencies{
			stdout:   writer,
			stderr:   &stderr,
			readFile: sourceFile(`escreva "texto"`),
		})
		if code != exitFailure || writer.output.String() != "te" || !strings.Contains(stderr.String(), io.ErrShortWrite.Error()) {
			t.Fatalf("partial write: code=%d output=%q stderr=%q", code, writer.output.String(), stderr.String())
		}
	})

	t.Run("output before runtime error", func(t *testing.T) {
		stdout, stderr, code := runCLIForTest(t, []string{"erro.cam"}, "escreva 1\nescreva 1 / 0\nescreva 2", "")
		if code != exitFailure || stdout != "1\n" || !strings.Contains(stderr, "dividir um número por zero") {
			t.Fatalf("previous output: code=%d stdout=%q stderr=%q", code, stdout, stderr)
		}
	})
}

func TestCLICancellationStopsExecutionWithoutEmit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	writer := &cancelWriter{cancel: cancel}
	var stderr bytes.Buffer
	code := runCLI(ctx, []string{"infinito.cam"}, cliDependencies{
		stdout:   writer,
		stderr:   &stderr,
		readFile: sourceFile("enquanto verdadeiro:\n    escreva 1"),
	})
	if code != exitInterrupt || writer.writes != 1 || !strings.Contains(stderr.String(), "execução interrompida") {
		t.Fatalf("execution cancellation: code=%d writes=%d stderr=%q", code, writer.writes, stderr.String())
	}
}

func TestCLICancellationPreservesIndependentWriteFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cause := &markedError{message: "falha independente"}
	writer := &cancelErrorWriter{cancel: cancel, err: cause}
	var stderr bytes.Buffer
	code := runCLI(ctx, []string{"cancelado.cam"}, cliDependencies{
		stdout:   writer,
		stderr:   &stderr,
		readFile: sourceFile(`escreva "texto"`),
	})
	if code != exitInterrupt || writer.writes != 1 {
		t.Fatalf("combined cancellation: code=%d writes=%d stderr=%q", code, writer.writes, stderr.String())
	}
	if count := strings.Count(stderr.String(), cause.Error()); count != 1 {
		t.Fatalf("independent cause count=%d in %q", count, stderr.String())
	}
	if !strings.Contains(stderr.String(), "execução interrompida") ||
		!strings.Contains(stderr.String(), "produzir saída") {
		t.Fatalf("combined cancellation details missing: %q", stderr.String())
	}
}

func TestCLICancellationReleasesBlockedRead(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	reader := newBlockingReader()
	result := make(chan int, 1)
	var stderr bytes.Buffer
	go func() {
		result <- runCLI(ctx, []string{"espera.cam"}, cliDependencies{
			stdin:    reader,
			stdout:   io.Discard,
			stderr:   &stderr,
			readFile: sourceFile("var valor: texto\nleia valor"),
		})
	}()
	<-reader.started
	cancel()
	code := <-result
	close(reader.release)
	if code != exitInterrupt || !strings.Contains(stderr.String(), "execução interrompida") {
		t.Fatalf("blocked read cancellation: code=%d stderr=%q", code, stderr.String())
	}
}

func runCLIForTest(t *testing.T, args []string, source, input string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := runCLI(context.Background(), args, cliDependencies{
		stdin:    strings.NewReader(input),
		stdout:   &stdout,
		stderr:   &stderr,
		readFile: sourceFile(source),
	})
	return stdout.String(), stderr.String(), code
}

func sourceFile(source string) func(string) ([]byte, error) {
	return func(string) ([]byte, error) {
		return []byte(source), nil
	}
}

type errorReader struct{ err error }

func (reader errorReader) Read([]byte) (int, error) { return 0, reader.err }

type oneByteReader struct {
	data     []byte
	position int
}

func (reader *oneByteReader) Read(buffer []byte) (int, error) {
	if reader.position == len(reader.data) {
		return 0, io.EOF
	}
	buffer[0] = reader.data[reader.position]
	reader.position++
	return 1, nil
}

type failingWriter struct {
	output bytes.Buffer
	limit  int
	err    error
}

func (writer *failingWriter) Write(data []byte) (int, error) {
	if len(data) > writer.limit {
		data = data[:writer.limit]
	}
	written, _ := writer.output.Write(data)
	return written, writer.err
}

type cancelWriter struct {
	cancel context.CancelFunc
	writes int
}

func (writer *cancelWriter) Write(data []byte) (int, error) {
	writer.writes++
	writer.cancel()
	return len(data), nil
}

type markedError struct{ message string }

func (err *markedError) Error() string { return err.message }

type cancelErrorWriter struct {
	cancel context.CancelFunc
	err    error
	writes int
}

func (writer *cancelErrorWriter) Write(data []byte) (int, error) {
	writer.writes++
	writer.cancel()
	return len(data), writer.err
}

type blockingReader struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func newBlockingReader() *blockingReader {
	return &blockingReader{started: make(chan struct{}), release: make(chan struct{})}
}

func (reader *blockingReader) Read([]byte) (int, error) {
	reader.once.Do(func() { close(reader.started) })
	<-reader.release
	return 0, io.EOF
}
