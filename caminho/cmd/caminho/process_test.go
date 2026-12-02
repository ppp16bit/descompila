package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCLIProcessHandlesInterrupt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("os.Interrupt is not supported by os.Process.Signal on Windows")
	}

	binary := filepath.Join(t.TempDir(), "caminho")
	build := exec.Command("go", "build", "-o", binary, ".")
	build.Env = append(os.Environ(), "GOCACHE="+filepath.Join(t.TempDir(), "gocache"))
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}

	for _, test := range []struct {
		name, source, ready string
	}{
		{name: "running loop", source: "enquanto verdadeiro:\n    escreva 1", ready: "Iteração 1 de enquanto iniciada"},
		{name: "waiting for leia", source: "var valor: texto\nleia valor", ready: "Aguardando um valor texto"},
	} {
		t.Run(test.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "programa.cam")
			if err := os.WriteFile(file, []byte(test.source), 0o600); err != nil {
				t.Fatalf("write source: %v", err)
			}

			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, binary, "--explicar", file)
			stdin, err := command.StdinPipe()
			if err != nil {
				t.Fatalf("stdin pipe: %v", err)
			}
			defer stdin.Close()
			stderr, err := command.StderrPipe()
			if err != nil {
				t.Fatalf("stderr pipe: %v", err)
			}
			var stdout bytes.Buffer
			command.Stdout = &stdout
			if err := command.Start(); err != nil {
				t.Fatalf("start CLI: %v", err)
			}

			reader := bufio.NewReader(stderr)
			var explanation strings.Builder
			for !strings.Contains(explanation.String(), test.ready) {
				line, readErr := reader.ReadString('\n')
				explanation.WriteString(line)
				if readErr != nil {
					t.Fatalf("waiting for readiness %q: %v; stderr=%q", test.ready, readErr, explanation.String())
				}
			}
			if err := command.Process.Signal(os.Interrupt); err != nil {
				t.Fatalf("send interrupt: %v", err)
			}
			rest, _ := io.ReadAll(reader)
			explanation.Write(rest)
			err = command.Wait()
			var exitError *exec.ExitError
			if !errors.As(err, &exitError) || exitError.ExitCode() != exitInterrupt {
				t.Fatalf("interrupt result: err=%v stderr=%q stdout=%q", err, explanation.String(), stdout.String())
			}
			if !strings.Contains(explanation.String(), "execução interrompida") {
				t.Fatalf("missing cancellation message: %q", explanation.String())
			}
		})
	}
}
