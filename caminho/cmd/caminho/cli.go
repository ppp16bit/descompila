package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/ppp16bit/descompila/caminho/internal/language"
)

const (
	exitSuccess   = 0
	exitFailure   = 1
	exitUsage     = 2
	exitInterrupt = 130
)

type cliDependencies struct {
	stdin    io.Reader
	stdout   io.Writer
	stderr   io.Writer
	readFile func(string) ([]byte, error)
}

type cliConfig struct {
	filename string
	explain  bool
	help     bool
}

func runCLI(ctx context.Context, args []string, dependencies cliDependencies) int {
	dependencies = dependencies.withDefaults()
	config, err := parseArguments(args)
	if err != nil {
		writeError(dependencies.stderr, err.Error())
		writeTextIgnoringError(dependencies.stderr, usageText)
		return exitUsage
	}
	if config.help {
		if err := writeText(dependencies.stdout, helpText); err != nil {
			writeError(dependencies.stderr, fmt.Sprintf("não foi possível apresentar a ajuda: %v", err))
			return exitFailure
		}
		return exitSuccess
	}

	source, err := dependencies.readFile(config.filename)
	if err != nil {
		writeError(dependencies.stderr, fmt.Sprintf("não foi possível ler %q: %v", config.filename, err))
		return exitFailure
	}

	input := newLineInput(dependencies.stdin)
	defer input.Close()
	host := language.Host{
		Read: input.Read,
		Write: func(_ context.Context, text string) error {
			return writeText(dependencies.stdout, text)
		},
	}
	if config.explain {
		host.Emit = func(_ context.Context, event language.Event) error {
			message, err := explainEvent(event)
			if err != nil {
				return err
			}
			if message == "" {
				return nil
			}
			return writeText(dependencies.stderr, message+"\n")
		}
	}

	result := language.Run(ctx, string(source), host)
	return presentResult(dependencies.stderr, config.filename, result)
}

func (dependencies cliDependencies) withDefaults() cliDependencies {
	if dependencies.stdin == nil {
		dependencies.stdin = os.Stdin
	}
	if dependencies.stdout == nil {
		dependencies.stdout = io.Discard
	}
	if dependencies.stderr == nil {
		dependencies.stderr = io.Discard
	}
	if dependencies.readFile == nil {
		dependencies.readFile = os.ReadFile
	}
	return dependencies
}

func parseArguments(args []string) (cliConfig, error) {
	if len(args) == 0 {
		return cliConfig{}, errors.New("informe um arquivo para executar")
	}

	var config cliConfig
	for _, argument := range args {
		switch argument {
		case "--help":
			config.help = true
		case "--explicar":
			if config.explain {
				return cliConfig{}, errors.New("a opção --explicar foi informada mais de uma vez")
			}
			config.explain = true
		default:
			if len(argument) > 0 && argument[0] == '-' {
				return cliConfig{}, fmt.Errorf("opção desconhecida: %s", argument)
			}
			if config.filename != "" {
				return cliConfig{}, errors.New("somente um arquivo pode ser executado por vez")
			}
			config.filename = argument
		}
	}

	if config.help {
		if len(args) != 1 {
			return cliConfig{}, errors.New("--help deve ser usado sem arquivo ou outras opções")
		}
		return config, nil
	}
	if config.filename == "" {
		return cliConfig{}, errors.New("informe um arquivo para executar")
	}
	return config, nil
}

func presentResult(stderr io.Writer, filename string, result language.ExecutionResult) int {
	for _, diagnostics := range [][]language.Diagnostic{
		result.LexicalDiagnostics,
		result.SyntacticDiagnostics,
		result.SemanticDiagnostics,
		result.RuntimeDiagnostics,
	} {
		for _, diagnostic := range diagnostics {
			writeDiagnostic(stderr, filename, diagnostic)
		}
	}

	if result.Cancelled {
		writeError(stderr, fmt.Sprintf("%s: execução interrompida", filename))
		for _, external := range independentErrors(result.Err) {
			writeExternalError(stderr, filename, external)
		}
		return exitInterrupt
	}
	if result.Err != nil {
		for _, external := range independentErrors(result.Err) {
			writeExternalError(stderr, filename, external)
		}
		return exitFailure
	}
	if len(result.LexicalDiagnostics) != 0 ||
		len(result.SyntacticDiagnostics) != 0 ||
		len(result.SemanticDiagnostics) != 0 ||
		len(result.RuntimeDiagnostics) != 0 {
		return exitFailure
	}
	if !result.Succeeded() {
		writeError(stderr, fmt.Sprintf("%s: a execução não foi concluída", filename))
		return exitFailure
	}
	return exitSuccess
}

func independentErrors(err error) []error {
	seen := make(map[string]bool)
	var result []error
	var visit func(error)
	visit = func(current error) {
		if current == nil || current == context.Canceled || current == context.DeadlineExceeded {
			return
		}
		var hostError *language.HostError
		if errors.As(current, &hostError) && current == hostError {
			key := hostError.Error()
			if !seen[key] {
				seen[key] = true
				result = append(result, hostError)
			}
			return
		}
		if joined, ok := current.(interface{ Unwrap() []error }); ok {
			for _, cause := range joined.Unwrap() {
				visit(cause)
			}
			return
		}
		if cause := errors.Unwrap(current); cause != nil {
			visit(cause)
			return
		}
		key := current.Error()
		if !seen[key] {
			seen[key] = true
			result = append(result, current)
		}
	}
	visit(err)
	return result
}

func writeDiagnostic(writer io.Writer, filename string, diagnostic language.Diagnostic) {
	writeTextIgnoringError(writer, fmt.Sprintf("%s:%d:%d: %s\n", filename, diagnostic.Line, diagnostic.Column, diagnostic.Message))
}

func writeExternalError(writer io.Writer, filename string, err error) {
	var hostError *language.HostError
	if errors.As(err, &hostError) && hostError.Position.Line > 0 && hostError.Position.Column > 0 {
		writeTextIgnoringError(writer, fmt.Sprintf("%s:%d:%d: %v\n", filename, hostError.Position.Line, hostError.Position.Column, hostError))
		return
	}
	writeError(writer, fmt.Sprintf("%s: %v", filename, err))
}

func writeError(writer io.Writer, message string) {
	writeTextIgnoringError(writer, "Erro: "+message+"\n")
}

func writeTextIgnoringError(writer io.Writer, text string) {
	_ = writeText(writer, text)
}

func writeText(writer io.Writer, text string) error {
	data := []byte(text)
	written, err := writer.Write(data)
	if written < 0 || written > len(data) {
		return errors.New("o destino informou uma quantidade inválida de bytes escritos")
	}
	if err != nil {
		return err
	}
	if written != len(data) {
		return io.ErrShortWrite
	}
	return nil
}

const usageText = `Uso:
  caminho arquivo.cam
  caminho --explicar arquivo.cam
  caminho --help
`

const helpText = `Caminho executa um arquivo da linguagem Caminho.

Uso:
  caminho arquivo.cam
  caminho --explicar arquivo.cam
  caminho arquivo.cam --explicar
  caminho --help

Opções:
  --explicar  apresenta em stderr explicações da execução
  --help      apresenta esta ajuda e termina

Somente um arquivo é aceito. A extensão .cam é recomendada, mas opcional.
--explicar pode aparecer antes ou depois do arquivo. O código-fonte não é lido
da entrada padrão, que permanece reservada para comandos leia.
`
