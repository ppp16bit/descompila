package language

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestInterpreterRunsFirstFunctionalProgram(t *testing.T) {
	source := strings.Join([]string{
		`var nome = "Ana"`,
		"var resultado = 2 + 3 * 4",
		`escreva "Olá, $nome! Resultado: $resultado"`,
	}, "\n")
	host := newMemoryExecutionHost()
	result := Run(context.Background(), source, host.callbacks())

	requireSuccessfulExecution(t, result)
	if got := host.output(); got != "Olá, Ana! Resultado: 14\n" {
		t.Fatalf("output = %q, want first functional result", got)
	}
	wantCategories := []EventCategory{
		EventExecutionStarted,
		EventDeclaration,
		EventBinaryOperation,
		EventBinaryOperation,
		EventDeclaration,
		EventOutput,
		EventExecutionFinished,
	}
	if got := eventCategories(host.events); !reflect.DeepEqual(got, wantCategories) {
		t.Fatalf("event order = %#v, want %#v", got, wantCategories)
	}
	if host.events[2].Operation.Operator != "*" || host.events[2].Operation.Result.Number != 12 {
		t.Fatalf("multiplication event = %#v", host.events[2])
	}
	if host.events[3].Operation.Operator != "+" || host.events[3].Operation.Result.Number != 14 {
		t.Fatalf("addition event = %#v", host.events[3])
	}
	if output := host.events[5].Output; output == nil || output.Text != "Olá, Ana! Resultado: 14\n" {
		t.Fatalf("output event = %#v", host.events[5])
	}
}

func TestInterpreterRepresentsAndFormatsPrimitiveValues(t *testing.T) {
	host := newMemoryExecutionHost()
	result := Run(context.Background(), strings.Join([]string{
		"escreva 10",
		"escreva 10.5",
		`escreva "texto"`,
		"escreva verdadeiro",
		"escreva falso",
	}, "\n"), host.callbacks())
	requireSuccessfulExecution(t, result)
	if got := host.output(); got != "10\n10.5\ntexto\nverdadeiro\nfalso\n" {
		t.Fatalf("formatted primitive output = %q", got)
	}

	outputs := eventsOfCategory(host.events, EventOutput)
	wantTypes := []TypeName{TypeNumber, TypeNumber, TypeText, TypeLogical, TypeLogical}
	if len(outputs) != len(wantTypes) {
		t.Fatalf("output event count = %d, want %d", len(outputs), len(wantTypes))
	}
	for index, want := range wantTypes {
		if outputs[index].Output == nil || outputs[index].Output.Value.Type != want {
			t.Fatalf("output value %d = %#v, want type %s", index, outputs[index], want)
		}
	}
}

func TestInterpreterPreservesExpressionPrecedenceGroupingAndAssociativity(t *testing.T) {
	host := newMemoryExecutionHost()
	result := Run(context.Background(), strings.Join([]string{
		"escreva 2 + 3 * 4",
		"escreva (2 + 3) * 4",
		"escreva 10 - 3 - 2",
		"escreva 20 / 5 / 2",
	}, "\n"), host.callbacks())
	requireSuccessfulExecution(t, result)
	if got := host.output(); got != "14\n20\n5\n2\n" {
		t.Fatalf("expression output = %q", got)
	}
}

func TestInterpreterEvaluatesOperandsFromLeftToRight(t *testing.T) {
	host := newMemoryExecutionHost()
	result := Run(context.Background(), "escreva (1 + 2) * (3 + 4)", host.callbacks())
	requireSuccessfulExecution(t, result)
	operations := eventsOfCategory(host.events, EventBinaryOperation)
	if len(operations) != 3 {
		t.Fatalf("operation event count = %d, want 3: %#v", len(operations), operations)
	}
	wantOperators := []string{"+", "+", "*"}
	wantResults := []float64{3, 7, 21}
	for index := range operations {
		operation := operations[index].Operation
		if operation == nil || operation.Operator != wantOperators[index] || operation.Result.Number != wantResults[index] {
			t.Fatalf("operation %d = %#v, want operator %q and result %v", index, operation, wantOperators[index], wantResults[index])
		}
	}
}

func TestInterpreterExecutesUnaryArithmeticComparisonAndLogicalOperators(t *testing.T) {
	host := newMemoryExecutionHost()
	result := Run(context.Background(), strings.Join([]string{
		"escreva -5",
		"escreva +2",
		"escreva nao falso",
		"escreva 5 > 2",
		"escreva 2 <= 2",
		"escreva 1 == 1",
		`escreva "a" != "b"`,
		"escreva verdadeiro e verdadeiro",
		"escreva falso ou verdadeiro",
		"escreva 0.1 + 0.2 == 0.3",
	}, "\n"), host.callbacks())
	requireSuccessfulExecution(t, result)
	if got := host.output(); got != "-5\n2\nverdadeiro\nverdadeiro\nverdadeiro\nverdadeiro\nverdadeiro\nverdadeiro\nverdadeiro\nfalso\n" {
		t.Fatalf("operator output = %q", got)
	}
}

func TestInterpreterLogicalShortCircuitSkipsRightOperand(t *testing.T) {
	host := newMemoryExecutionHost()
	result := Run(context.Background(), strings.Join([]string{
		"escreva falso e (1 / 0 == 0)",
		"escreva verdadeiro ou (1 / 0 == 0)",
	}, "\n"), host.callbacks())
	requireSuccessfulExecution(t, result)
	if got := host.output(); got != "falso\nverdadeiro\n" {
		t.Fatalf("short-circuit output = %q", got)
	}
	shortCircuits := eventsOfCategory(host.events, EventShortCircuit)
	if len(shortCircuits) != 2 {
		t.Fatalf("short-circuit event count = %d, want 2: %#v", len(shortCircuits), host.events)
	}
	for _, event := range eventsOfCategory(host.events, EventBinaryOperation) {
		if event.Operation != nil && event.Operation.Operator == "/" {
			t.Fatalf("skipped division emitted an operation event: %#v", event)
		}
	}
}

func TestInterpreterStopsOnEvaluatedDivisionByZero(t *testing.T) {
	host := newMemoryExecutionHost()
	result := Run(context.Background(), "escreva 1 / 0", host.callbacks())
	requireRuntimeDiagnosticContaining(t, result, "dividir um número por zero")
	if result.RuntimeDiagnostics[0].Line != 1 || result.RuntimeDiagnostics[0].Column != 11 {
		t.Fatalf("division diagnostic position = %#v", result.RuntimeDiagnostics[0])
	}
	if host.output() != "" || len(eventsOfCategory(host.events, EventOutput)) != 0 {
		t.Fatalf("failed division produced output: writes=%#v events=%#v", host.writes, host.events)
	}
	if len(eventsOfCategory(host.events, EventRuntimeError)) != 1 ||
		len(eventsOfCategory(host.events, EventExecutionFinished)) != 0 {
		t.Fatalf("failure events = %#v", host.events)
	}
}

func TestInterpreterRejectsOutOfRangeAndNonFiniteNumbers(t *testing.T) {
	t.Run("literal outside float64", func(t *testing.T) {
		host := newMemoryExecutionHost()
		result := Run(context.Background(), "escreva "+strings.Repeat("9", 400), host.callbacks())
		requireRuntimeDiagnosticContaining(t, result, "fora do intervalo finito")
	})

	t.Run("operation result is infinite", func(t *testing.T) {
		operand := strings.Repeat("9", 200)
		host := newMemoryExecutionHost()
		result := Run(context.Background(), "escreva "+operand+" * "+operand, host.callbacks())
		requireRuntimeDiagnosticContaining(t, result, "resultado do operador")
		if len(eventsOfCategory(host.events, EventBinaryOperation)) != 0 {
			t.Fatal("non-finite operation emitted a successful result event")
		}
	})
}

func TestInterpreterDeclaresAssignsAndTracksUninitializedVariables(t *testing.T) {
	host := newMemoryExecutionHost()
	result := Run(context.Background(), strings.Join([]string{
		"var valor: numero",
		"valor = 10",
		"valor = 20",
		"escreva valor",
	}, "\n"), host.callbacks())
	requireSuccessfulExecution(t, result)
	if host.output() != "20\n" {
		t.Fatalf("assignment output = %q", host.output())
	}

	declarations := eventsOfCategory(host.events, EventDeclaration)
	if len(declarations) != 1 || declarations[0].Declaration.Initialized || declarations[0].Declaration.Value != nil {
		t.Fatalf("uninitialized declaration event = %#v", declarations)
	}
	assignments := eventsOfCategory(host.events, EventAssignment)
	if len(assignments) != 2 || assignments[0].Assignment.PreviousValue != nil {
		t.Fatalf("assignment events = %#v", assignments)
	}
	if previous := assignments[1].Assignment.PreviousValue; previous == nil || previous.Number != 10 {
		t.Fatalf("second previous value = %#v, want 10", previous)
	}
	if assignments[0].Assignment.NewValue.Number != 10 || assignments[1].Assignment.NewValue.Number != 20 {
		t.Fatalf("new assignment values = %#v", assignments)
	}
	// The first event must remain a snapshot after the second assignment.
	if assignments[0].Assignment.NewValue.Number != 10 {
		t.Fatalf("earlier event changed after reassignment: %#v", assignments[0])
	}
}

func TestInterpreterUsesStructuredInterpolation(t *testing.T) {
	source := strings.Join([]string{
		"var quantidade = 10",
		`var nome = "Ana"`,
		"var ativo = verdadeiro",
		`escreva "Número: $quantidade; nome: ${nome}; ativo: $ativo; soma: ${quantidade + 2}"`,
	}, "\n")
	program := parseAndAnalyzeForExecution(t, source)
	show := program.Statements[3].(*ShowStatement)
	literal := show.Expression.(*StringLiteral)
	literal.Raw = `"conteúdo bruto que não deve ser reanalisado"`
	literal.Value = "conteúdo bruto que não deve ser reanalisado"

	host := newMemoryExecutionHost()
	result := Execute(context.Background(), program, host.callbacks())
	requireSuccessfulExecution(t, result)
	if got := host.output(); got != "Número: 10; nome: Ana; ativo: verdadeiro; soma: 12\n" {
		t.Fatalf("structured interpolation output = %q", got)
	}
}

func TestInterpreterResolvesCanonicalUnicodeNames(t *testing.T) {
	composed := "média"
	decomposed := "me\u0301dia"
	host := newMemoryExecutionHost()
	result := Run(context.Background(), strings.Join([]string{
		"var " + composed + " = 10",
		decomposed + " = 20",
		`escreva "Valor: $` + decomposed + `"`,
	}, "\n"), host.callbacks())
	requireSuccessfulExecution(t, result)
	if host.output() != "Valor: 20\n" {
		t.Fatalf("Unicode identity output = %q", host.output())
	}
}

func TestEnvironmentAssignsResolvedVariableInEnclosingScope(t *testing.T) {
	composed := "média"
	decomposed := "me\u0301dia"
	outer := NewEnvironment(nil)
	initial := numberValue(10)
	variable, err := outer.define(composed, composed, TypeNumber, &initial)
	if err != nil {
		t.Fatalf("define outer variable: %v", err)
	}
	inner := NewEnvironment(outer)
	updated := numberValue(20)
	resolved, previous, err := inner.assign(decomposed, composed, updated)
	if err != nil {
		t.Fatalf("assign enclosing variable: %v", err)
	}
	if resolved != variable || previous == nil || previous.Number != 10 || variable.Value.Number != 20 {
		t.Fatalf("enclosing assignment result: variable=%#v previous=%#v", variable, previous)
	}
}

func TestInterpreterShowWritesBeforeEmittingOutputEvent(t *testing.T) {
	var order []string
	host := Host{
		Write: func(_ context.Context, text string) error {
			order = append(order, "write:"+text)
			return nil
		},
		Emit: func(_ context.Context, event Event) error {
			if event.Category == EventOutput {
				order = append(order, "event:"+event.Output.Text)
			}
			return nil
		},
	}
	result := Run(context.Background(), "escreva 10.5", host)
	requireSuccessfulExecution(t, result)
	if want := []string{"write:10.5\n", "event:10.5\n"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("write/output-event order = %#v, want %#v", order, want)
	}
}

func TestInterpreterHandlesMissingAndFailingHostCallbacks(t *testing.T) {
	t.Run("events are optional", func(t *testing.T) {
		var output string
		result := Run(context.Background(), "escreva 1", Host{
			Write: func(_ context.Context, text string) error {
				output += text
				return nil
			},
		})
		requireSuccessfulExecution(t, result)
		if output != "1\n" {
			t.Fatalf("output without Emit = %q", output)
		}
	})

	t.Run("missing Write", func(t *testing.T) {
		host := newMemoryExecutionHost()
		callbacks := host.callbacks()
		callbacks.Write = nil
		result := Run(context.Background(), "escreva 1", callbacks)
		if !errors.Is(result.Err, ErrWriteCallbackMissing) || result.Cancelled {
			t.Fatalf("missing Write result = %#v", result)
		}
		if len(eventsOfCategory(host.events, EventRuntimeError)) != 1 ||
			len(eventsOfCategory(host.events, EventOutput)) != 0 {
			t.Fatalf("missing Write events = %#v", host.events)
		}
	})

	t.Run("Write error preserves cause", func(t *testing.T) {
		cause := errors.New("saída indisponível")
		host := newMemoryExecutionHost()
		host.writeErr = cause
		result := Run(context.Background(), "escreva 1", host.callbacks())
		if !errors.Is(result.Err, cause) || result.Cancelled {
			t.Fatalf("Write error result = %#v", result)
		}
		if len(eventsOfCategory(host.events, EventOutput)) != 0 ||
			len(eventsOfCategory(host.events, EventRuntimeError)) != 1 {
			t.Fatalf("Write failure events = %#v", host.events)
		}
	})

	t.Run("Emit error stops execution without recursion", func(t *testing.T) {
		cause := errors.New("eventos indisponíveis")
		host := newMemoryExecutionHost()
		host.emitErr = cause
		host.emitFailAt = 0
		result := Run(context.Background(), "escreva 1", host.callbacks())
		if !errors.Is(result.Err, cause) || result.Started || host.output() != "" {
			t.Fatalf("Emit error result = %#v, output=%q", result, host.output())
		}
		if host.emitCalls != 1 {
			t.Fatalf("Emit called %d times after its own failure, want 1", host.emitCalls)
		}
	})
}

func TestInterpreterHandlesCancellation(t *testing.T) {
	t.Run("context already cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		host := newMemoryExecutionHost()
		result := Run(ctx, "escreva 1", host.callbacks())
		if !result.Cancelled || !errors.Is(result.Err, context.Canceled) || result.Started {
			t.Fatalf("pre-cancelled result = %#v", result)
		}
		if host.output() != "" || len(eventsOfCategory(host.events, EventCancelled)) != 1 {
			t.Fatalf("pre-cancelled effects: output=%q events=%#v", host.output(), host.events)
		}
	})

	t.Run("callback observes cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		var events []Event
		host := Host{
			Write: func(ctx context.Context, _ string) error {
				cancel()
				return ctx.Err()
			},
			Emit: func(_ context.Context, event Event) error {
				events = append(events, event)
				return nil
			},
		}
		result := Run(ctx, "escreva 1", host)
		if !result.Cancelled || !errors.Is(result.Err, context.Canceled) {
			t.Fatalf("callback cancellation result = %#v", result)
		}
		if len(eventsOfCategory(events, EventCancelled)) != 1 ||
			len(eventsOfCategory(events, EventOutput)) != 0 {
			t.Fatalf("callback cancellation events = %#v", events)
		}
	})

	t.Run("Emit cancellation is not retried", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		calls := 0
		host := Host{
			Write: func(context.Context, string) error { return nil },
			Emit: func(ctx context.Context, _ Event) error {
				calls++
				cancel()
				return ctx.Err()
			},
		}
		result := Run(ctx, "escreva 1", host)
		if !result.Cancelled || !errors.Is(result.Err, context.Canceled) {
			t.Fatalf("Emit cancellation result = %#v", result)
		}
		if calls != 1 {
			t.Fatalf("Emit called %d times after its own cancellation, want 1", calls)
		}
	})
}

func TestInterpreterDetectsCancellationAfterSuccessfulCallbacks(t *testing.T) {
	t.Run("Write without Emit", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		var writes []string
		result := Run(ctx, "escreva 1", Host{
			Write: func(_ context.Context, text string) error {
				writes = append(writes, text)
				cancel()
				return nil
			},
		})

		if !result.Cancelled || result.Succeeded() || !errors.Is(result.Err, context.Canceled) {
			t.Fatalf("cancellation after Write = %#v", result)
		}
		if !reflect.DeepEqual(writes, []string{"1\n"}) {
			t.Fatalf("writes after cancellation = %#v", writes)
		}
	})

	t.Run("Write with Emit", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		var writes []string
		var events []Event
		result := Run(ctx, "escreva 1\nescreva 2", Host{
			Write: func(_ context.Context, text string) error {
				writes = append(writes, text)
				cancel()
				return nil
			},
			Emit: func(_ context.Context, event Event) error {
				events = append(events, event)
				return nil
			},
		})

		if !result.Cancelled || result.Succeeded() || !errors.Is(result.Err, context.Canceled) {
			t.Fatalf("cancellation after Write = %#v", result)
		}
		if !reflect.DeepEqual(writes, []string{"1\n"}) {
			t.Fatalf("writes after cancellation = %#v", writes)
		}
		want := []EventCategory{EventExecutionStarted, EventCancelled}
		if got := eventCategories(events); !reflect.DeepEqual(got, want) {
			t.Fatalf("events after Write cancellation = %#v, want %#v", got, want)
		}
	})

	t.Run("Emit", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		var events []Event
		result := Run(ctx, "escreva 1", Host{
			Write: func(context.Context, string) error {
				t.Fatal("Write called after cancellation in Emit")
				return nil
			},
			Emit: func(_ context.Context, event Event) error {
				events = append(events, event)
				if event.Category == EventExecutionStarted {
					cancel()
				}
				return nil
			},
		})

		if !result.Cancelled || result.Succeeded() || result.Started || !errors.Is(result.Err, context.Canceled) {
			t.Fatalf("cancellation after Emit = %#v", result)
		}
		want := []EventCategory{EventExecutionStarted, EventCancelled}
		if got := eventCategories(events); !reflect.DeepEqual(got, want) {
			t.Fatalf("events after Emit cancellation = %#v, want %#v", got, want)
		}
	})

	t.Run("final event", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		var events []Event
		result := Run(ctx, "var valor = 1", Host{
			Emit: func(_ context.Context, event Event) error {
				events = append(events, event)
				if event.Category == EventExecutionFinished {
					cancel()
				}
				return nil
			},
		})

		if !result.Cancelled || result.Succeeded() || !errors.Is(result.Err, context.Canceled) {
			t.Fatalf("cancellation while delivering final event = %#v", result)
		}
		want := []EventCategory{
			EventExecutionStarted,
			EventDeclaration,
			EventExecutionFinished,
			EventCancelled,
		}
		if got := eventCategories(events); !reflect.DeepEqual(got, want) {
			t.Fatalf("final cancellation events = %#v, want %#v", got, want)
		}
	})
}

func TestInterpreterPreservesCallbackFailureDuringCancellation(t *testing.T) {
	tests := []struct {
		name      string
		operation string
		host      func(context.CancelFunc, error, *[]Event) Host
		started   bool
		writes    int
		emitCalls int
	}{
		{
			name:      "Write",
			operation: "produzir saída",
			started:   true,
			writes:    1,
			emitCalls: 2,
			host: func(cancel context.CancelFunc, cause error, events *[]Event) Host {
				return Host{
					Write: func(context.Context, string) error {
						cancel()
						return cause
					},
					Emit: func(_ context.Context, event Event) error {
						*events = append(*events, event)
						return nil
					},
				}
			},
		},
		{
			name:      "Emit",
			operation: "emitir evento",
			emitCalls: 1,
			host: func(cancel context.CancelFunc, cause error, events *[]Event) Host {
				return Host{
					Write: func(context.Context, string) error {
						t.Fatal("Write called after Emit failed")
						return nil
					},
					Emit: func(_ context.Context, event Event) error {
						*events = append(*events, event)
						cancel()
						return cause
					},
				}
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cause := errors.New("falha externa independente")
			var events []Event
			host := test.host(cancel, cause, &events)
			writeCalls := 0
			originalWrite := host.Write
			if originalWrite != nil {
				host.Write = func(ctx context.Context, text string) error {
					writeCalls++
					return originalWrite(ctx, text)
				}
			}

			result := Run(ctx, "escreva 1", host)
			if !result.Cancelled || result.Succeeded() || result.Started != test.started {
				t.Fatalf("simultaneous cancellation result = %#v", result)
			}
			if !errors.Is(result.Err, context.Canceled) || !errors.Is(result.Err, cause) {
				t.Fatalf("combined error = %v; context=%v cause=%v", result.Err, errors.Is(result.Err, context.Canceled), errors.Is(result.Err, cause))
			}
			var hostError *HostError
			if !errors.As(result.Err, &hostError) || hostError.Operation != test.operation {
				t.Fatalf("HostError = %#v, want operation %q", hostError, test.operation)
			}
			if writeCalls != test.writes || len(events) != test.emitCalls {
				t.Fatalf("callback calls: writes=%d events=%#v", writeCalls, eventCategories(events))
			}
		})
	}
}

func TestInterpreterDoesNotRetryFailingEventEmitter(t *testing.T) {
	tests := []struct {
		name       string
		failAt     EventCategory
		wantCalls  int
		wantOutput string
	}{
		{name: "intermediate event", failAt: EventDeclaration, wantCalls: 2},
		{name: "final event", failAt: EventExecutionFinished, wantCalls: 4, wantOutput: "1\n"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cause := errors.New("emissor indisponível")
			calls := 0
			var output string
			result := Run(context.Background(), "var valor = 1\nescreva valor", Host{
				Write: func(_ context.Context, text string) error {
					output += text
					return nil
				},
				Emit: func(_ context.Context, event Event) error {
					calls++
					if event.Category == test.failAt {
						return cause
					}
					return nil
				},
			})

			if !errors.Is(result.Err, cause) || result.Cancelled || result.Succeeded() {
				t.Fatalf("Emit failure result = %#v", result)
			}
			var hostError *HostError
			if !errors.As(result.Err, &hostError) || hostError.Operation != "emitir evento" {
				t.Fatalf("HostError = %#v", hostError)
			}
			if calls != test.wantCalls || output != test.wantOutput {
				t.Fatalf("calls=%d output=%q, want calls=%d output=%q", calls, output, test.wantCalls, test.wantOutput)
			}
		})
	}
}

func TestInterpreterPreservesFailureOfCancellationEvent(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	terminalCause := errors.New("falha ao registrar cancelamento")
	var events []EventCategory
	var output string
	result := Run(ctx, "escreva 1", Host{
		Write: func(_ context.Context, text string) error {
			output += text
			cancel()
			return nil
		},
		Emit: func(_ context.Context, event Event) error {
			events = append(events, event.Category)
			if event.Category == EventCancelled {
				return terminalCause
			}
			return nil
		},
	})

	if !result.Cancelled || result.Succeeded() ||
		!errors.Is(result.Err, context.Canceled) || !errors.Is(result.Err, terminalCause) {
		t.Fatalf("terminal event failure result = %#v", result)
	}
	var hostError *HostError
	if !errors.As(result.Err, &hostError) || hostError.Operation != "emitir evento terminal" {
		t.Fatalf("terminal HostError = %#v", hostError)
	}
	wantEvents := []EventCategory{EventExecutionStarted, EventCancelled}
	if !reflect.DeepEqual(events, wantEvents) || output != "1\n" {
		t.Fatalf("terminal callback effects: events=%#v output=%q", events, output)
	}
}

func TestInterpreterFailedAssignmentPreservesPreviousValue(t *testing.T) {
	runner := &interpreter{
		ctx:         context.Background(),
		environment: NewEnvironment(nil),
	}
	initial := numberValue(10)
	variable, err := runner.environment.define("valor", "valor", TypeNumber, &initial)
	if err != nil {
		t.Fatalf("define runtime variable: %v", err)
	}
	assignment := &Assignment{
		Name:          "valor",
		CanonicalName: "valor",
		Position:      SourcePosition{Line: 1, Column: 1},
		Value: &BinaryExpression{
			Left:     &NumberLiteral{Raw: "1", Position: SourcePosition{Line: 1, Column: 9}},
			Operator: Token{Type: TokenSlash, Lexeme: "/", Line: 1, Column: 11},
			Right:    &NumberLiteral{Raw: "0", Position: SourcePosition{Line: 1, Column: 13}},
			Position: SourcePosition{Line: 1, Column: 9},
		},
	}

	if err := runner.executeAssignment(assignment); err == nil {
		t.Fatal("assignment with division by zero succeeded")
	}
	if !variable.Initialized || variable.Value.Type != TypeNumber || variable.Value.Number != 10 {
		t.Fatalf("variable changed after failed assignment: %#v", variable)
	}
}

func TestInterpreterPreservesOutputBeforeRuntimeError(t *testing.T) {
	host := newMemoryExecutionHost()
	result := Run(context.Background(), strings.Join([]string{
		"escreva 1",
		"escreva 2 / 0",
		"escreva 3",
	}, "\n"), host.callbacks())
	requireRuntimeDiagnosticContaining(t, result, "dividir um número por zero")
	if host.output() != "1\n" {
		t.Fatalf("output before failure = %q, want only first line", host.output())
	}
	if len(eventsOfCategory(host.events, EventOutput)) != 1 {
		t.Fatalf("output events after failure = %#v", host.events)
	}
}

func TestInterpreterExecutionsOfSameASTAreIndependent(t *testing.T) {
	source := "var valor = 0\npara i em 1..3:\n    valor = valor + i\nescreva valor"
	program := parseAndAnalyzeForExecution(t, source)
	wantAST := parseAndAnalyzeForExecution(t, source)

	firstHost := newMemoryExecutionHost()
	secondHost := newMemoryExecutionHost()
	first := Execute(context.Background(), program, firstHost.callbacks())
	second := Execute(context.Background(), program, secondHost.callbacks())
	requireSuccessfulExecution(t, first)
	requireSuccessfulExecution(t, second)
	if firstHost.output() != "6\n" || secondHost.output() != "6\n" {
		t.Fatalf("independent outputs = %q and %q", firstHost.output(), secondHost.output())
	}
	if !reflect.DeepEqual(program, wantAST) {
		t.Fatal("execution mutated the AST")
	}
}

func TestCheckReportsErrorsBeforeAndAfterIncompleteCommands(t *testing.T) {
	source := strings.Join([]string{
		`var idade = 11`,
		`var total = idade + pontos`,
		`se idade >= "dez"`,
		`    escreva premio`,
		`    calculo =`,
		`senao:`,
		`    escreva saldo`,
		`escreva mensagem`,
	}, "\n")
	result := Check(source)
	if result.Program.Valid || len(result.SyntacticDiagnostics) != 2 ||
		result.SyntacticDiagnostics[0].Line != 3 || result.SyntacticDiagnostics[1].Line != 5 {
		t.Fatalf("expected syntax errors on lines 3 and 5: %+v", result.SyntacticDiagnostics)
	}
	want := map[int]string{2: `"pontos"`, 3: `">="`, 4: `"premio"`, 7: `"saldo"`, 8: `"mensagem"`}
	for _, issue := range result.SemanticDiagnostics {
		if part, ok := want[issue.Line]; !ok || !strings.Contains(issue.Message, part) {
			t.Fatalf("unexpected semantic diagnostic: %+v", issue)
		}
		delete(want, issue.Line)
	}
	if len(want) != 0 {
		t.Fatalf("missing semantic diagnostics: %v", want)
	}

	host := newMemoryExecutionHost()
	run := Run(context.Background(), source, host.callbacks())
	if run.Started || len(run.SemanticDiagnostics) != 0 || len(host.events) != 0 || host.output() != "" {
		t.Fatalf("execution used the recovered program: %+v", run)
	}
}

func TestCheckDefersWarningsThatDependOnAnIncompleteValue(t *testing.T) {
	for _, setup := range []string{"var valor: numero\nvalor =", "var valor: numero ="} {
		source := setup + "\nescreva valor\nvar saldo: numero\nescreva saldo"
		result := Check(source)
		if len(result.SyntacticDiagnostics) != 1 || len(result.SemanticDiagnostics) != 1 ||
			!strings.Contains(result.SemanticDiagnostics[0].Message, `"saldo" ainda não foi inicializada`) {
			t.Fatalf("%q: syntax=%+v, semantics=%+v", setup, result.SyntacticDiagnostics, result.SemanticDiagnostics)
		}
	}
}

func TestInterpreterPipelineHasNoEffectsForRejectedPrograms(t *testing.T) {
	tests := []struct {
		name   string
		source string
		stage  string
	}{
		{name: "lexical", source: "escreva 1 @", stage: "lexical"},
		{name: "syntactic", source: "escreva", stage: "syntactic"},
		{name: "semantic", source: "escreva ausente", stage: "semantic"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			host := newMemoryExecutionHost()
			result := Run(context.Background(), test.source, host.callbacks())
			if result.Started || host.output() != "" || len(host.events) != 0 {
				t.Fatalf("rejected %s program had execution effects: result=%#v host=%#v", test.stage, result, host)
			}
			switch test.stage {
			case "lexical":
				if len(result.LexicalDiagnostics) == 0 || len(result.SemanticDiagnostics) != 0 {
					t.Fatalf("lexical result = %#v", result)
				}
			case "syntactic":
				if len(result.SyntacticDiagnostics) == 0 || len(result.SemanticDiagnostics) != 0 {
					t.Fatalf("syntactic result = %#v", result)
				}
			case "semantic":
				if len(result.SemanticDiagnostics) == 0 {
					t.Fatalf("semantic result = %#v", result)
				}
			}
		})
	}
}

func TestInterpreterReportsUnknownStatementsExplicitly(t *testing.T) {
	program := &Program{
		Statements: []Statement{unknownStatement{position: SourcePosition{Line: 1, Column: 1}}},
		Position:   SourcePosition{Line: 1, Column: 1},
		Valid:      true,
	}
	result := Execute(context.Background(), program, Host{})
	requireRuntimeDiagnosticContaining(t, result, "ainda não pode ser executado")
}

type unknownStatement struct {
	position SourcePosition
}

func (unknownStatement) statementNode() {}

func (s unknownStatement) NodePosition() SourcePosition { return s.position }

func TestExecuteRejectsMissingOrSyntacticallyInvalidASTWithoutEvents(t *testing.T) {
	for _, program := range []*Program{nil, {Valid: false}} {
		host := newMemoryExecutionHost()
		result := Execute(context.Background(), program, host.callbacks())
		if len(result.RuntimeDiagnostics) != 1 || result.Started || len(host.events) != 0 {
			t.Fatalf("invalid direct input result = %#v events=%#v", result, host.events)
		}
	}
}

type memoryExecutionHost struct {
	writes     []string
	events     []Event
	writeErr   error
	emitErr    error
	emitFailAt int
	emitCalls  int
}

func newMemoryExecutionHost() *memoryExecutionHost {
	return &memoryExecutionHost{emitFailAt: -1}
}

func (h *memoryExecutionHost) callbacks() Host {
	return Host{
		Write: func(_ context.Context, text string) error {
			if h.writeErr != nil {
				return h.writeErr
			}
			h.writes = append(h.writes, text)
			return nil
		},
		Emit: func(_ context.Context, event Event) error {
			call := h.emitCalls
			h.emitCalls++
			if h.emitErr != nil && call == h.emitFailAt {
				return h.emitErr
			}
			h.events = append(h.events, event)
			return nil
		},
	}
}

func (h *memoryExecutionHost) output() string {
	return strings.Join(h.writes, "")
}

func parseAndAnalyzeForExecution(t *testing.T, source string) *Program {
	t.Helper()
	tokens, lexical := Lex(source)
	if len(lexical) != 0 {
		t.Fatalf("unexpected lexical diagnostics: %#v", lexical)
	}
	program, syntactic := Parse(tokens)
	if len(syntactic) != 0 || program == nil || !program.Valid {
		t.Fatalf("unexpected syntactic result: program=%#v diagnostics=%#v", program, syntactic)
	}
	if semantic := Analyze(program); len(semantic) != 0 {
		t.Fatalf("unexpected semantic diagnostics: %#v", semantic)
	}
	return program
}

func requireSuccessfulExecution(t *testing.T, result ExecutionResult) {
	t.Helper()
	if !result.Succeeded() {
		t.Fatalf("execution did not succeed: %#v", result)
	}
}

func requireRuntimeDiagnosticContaining(t *testing.T, result ExecutionResult, part string) {
	t.Helper()
	if len(result.RuntimeDiagnostics) != 1 {
		t.Fatalf("runtime diagnostic count = %d, want 1: %#v", len(result.RuntimeDiagnostics), result)
	}
	if !strings.Contains(result.RuntimeDiagnostics[0].Message, part) {
		t.Fatalf("runtime diagnostic %#v does not contain %q", result.RuntimeDiagnostics[0], part)
	}
	if result.RuntimeDiagnostics[0].Line < 1 || result.RuntimeDiagnostics[0].Column < 1 {
		t.Fatalf("runtime diagnostic has invalid position: %#v", result.RuntimeDiagnostics[0])
	}
}

func eventCategories(events []Event) []EventCategory {
	categories := make([]EventCategory, len(events))
	for index, event := range events {
		categories[index] = event.Category
	}
	return categories
}

func eventsOfCategory(events []Event, category EventCategory) []Event {
	var matching []Event
	for _, event := range events {
		if event.Category == category {
			matching = append(matching, event)
		}
	}
	return matching
}
