package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestInitializationFailsBeforeServing(t *testing.T) {
	if path := os.Getenv("CAMINHO_TEST_INVALID_DB"); path != "" {
		os.Args = []string{"api", "-db", path, "-addr", "127.0.0.1:0"}
		main()
		return
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, "-test.run=^TestInitializationFailsBeforeServing$")
	cmd.Env = append(os.Environ(), "CAMINHO_TEST_INVALID_DB="+t.TempDir())
	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatal(ctx.Err())
	}
	if err == nil || !strings.Contains(string(output), "Failed to initialize database:") || strings.Contains(string(output), "Caminho API listening on") {
		t.Fatalf("err=%v output=%s", err, output)
	}
}
