package language

import (
	"runtime"
	"strings"
	"testing"
)

const benchmarkProgramBlocks = 2_000

func BenchmarkLexerLargeProgram(b *testing.B) {
	source := buildBenchmarkProgram(benchmarkProgramBlocks)

	b.ReportAllocs()
	b.SetBytes(int64(len(source)))

	for b.Loop() {
		tokens, diagnostics := Lex(source)
		if len(diagnostics) != 0 {
			b.Fatalf("unexpected diagnostics: %#v", diagnostics)
		}
		runtime.KeepAlive(tokens)
	}

	runtime.KeepAlive(source)
}

func buildBenchmarkProgram(blocks int) string {
	const block = "var média_final = 8.5\n" +
		"se média_final >= 7:\n" +
		"    escreva \"Resultado\"\n" +
		"\n"

	var source strings.Builder
	source.Grow(blocks * len(block))
	for range blocks {
		source.WriteString(block)
	}
	return source.String()
}
