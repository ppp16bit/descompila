package language

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestInterpreterExecutesWhile(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "condicao inicialmente falsa",
			source: strings.Join([]string{
				"var contador = 1",
				"enquanto contador < 1:",
				"    escreva contador",
				`escreva "Fim"`,
			}, "\n"),
			want: "Fim\n",
		},
		{
			name: "uma iteracao",
			source: strings.Join([]string{
				"var contador = 0",
				"enquanto contador < 1:",
				"    escreva contador",
				"    contador = contador + 1",
			}, "\n"),
			want: "0\n",
		},
		{
			name: "varias iteracoes",
			source: strings.Join([]string{
				"var contador = 1",
				"enquanto contador <= 3:",
				"    escreva contador",
				"    contador = contador + 1",
				`escreva "Fim"`,
			}, "\n"),
			want: "1\n2\n3\nFim\n",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			host := newMemoryExecutionHost()
			result := Run(context.Background(), test.source, host.callbacks())
			requireSuccessfulExecution(t, result)
			if got := host.output(); got != test.want {
				t.Fatalf("while output = %q, want %q", got, test.want)
			}
		})
	}
}

func TestInterpreterWhileRecreatesIterationScopeAndDiscardsLocals(t *testing.T) {
	program := parseAndAnalyzeForExecution(t, strings.Join([]string{
		"var contador = 0",
		"enquanto contador < 3:",
		"    var local = contador",
		"    escreva local",
		"    contador = contador + 1",
	}, "\n"))
	host := newMemoryExecutionHost()
	root := NewEnvironment(nil)
	runner := &interpreter{
		ctx:         context.Background(),
		host:        host.callbacks(),
		environment: root,
	}

	outcome := runner.executeStatements(program.Statements)
	if outcome.err != nil || outcome.flow != statementFlowNext {
		t.Fatalf("while outcome = %#v", outcome)
	}
	if got := host.output(); got != "0\n1\n2\n" {
		t.Fatalf("iteration-local output = %q", got)
	}
	if runner.environment != root {
		t.Fatal("current environment was not restored after enquanto")
	}
	if _, exists := root.resolve("local", "local"); exists {
		t.Fatal("iteration-local variable escaped into the outer environment")
	}
	counter, exists := root.resolve("contador", "contador")
	if !exists || counter.Value.Number != 3 {
		t.Fatalf("outer counter = %#v, exists=%v", counter, exists)
	}
}

func TestInterpreterReadsAndInterpolatesInsideWhile(t *testing.T) {
	host := &readExecutionHost{inputs: []string{"Ana"}}
	result := Run(context.Background(), strings.Join([]string{
		"var continuar = verdadeiro",
		`var nome = "antes"`,
		"enquanto continuar:",
		"    leia nome",
		`    escreva "Olá, $nome"`,
		"    continuar = falso",
		"escreva nome",
	}, "\n"), host.callbacks())

	requireSuccessfulExecution(t, result)
	if host.readCalls != 1 || host.output() != "Olá, Ana\nAna\n" {
		t.Fatalf("while Read effects: reads=%d output=%q", host.readCalls, host.output())
	}
}

func TestInterpreterWhileStopsOnConditionOrBodyError(t *testing.T) {
	t.Run("condition", func(t *testing.T) {
		host := newMemoryExecutionHost()
		result := Run(context.Background(), strings.Join([]string{
			`escreva "antes"`,
			"enquanto 1 / 0 == 0:",
			`    escreva "corpo"`,
			`escreva "depois"`,
		}, "\n"), host.callbacks())
		requireRuntimeDiagnosticContaining(t, result, "dividir um número por zero")
		if host.output() != "antes\n" || len(eventsOfCategory(host.events, EventLoopCondition)) != 0 {
			t.Fatalf("condition failure effects: output=%q events=%#v", host.output(), host.events)
		}
	})

	t.Run("body preserves completed outer update", func(t *testing.T) {
		program := parseAndAnalyzeForExecution(t, strings.Join([]string{
			"var valor = 0",
			"enquanto valor < 1:",
			"    valor = valor + 1",
			"    escreva 1 / 0",
		}, "\n"))
		root := NewEnvironment(nil)
		runner := &interpreter{
			ctx:         context.Background(),
			host:        newMemoryExecutionHost().callbacks(),
			environment: root,
		}
		outcome := runner.executeStatements(program.Statements)
		var runtime *runtimeFailure
		if !errors.As(outcome.err, &runtime) || !strings.Contains(runtime.diagnostic.Message, "dividir um número por zero") {
			t.Fatalf("body failure outcome = %#v", outcome)
		}
		value, exists := root.resolve("valor", "valor")
		if !exists || value.Value.Number != 1 || runner.environment != root {
			t.Fatalf("outer state after body error: value=%#v exists=%v", value, exists)
		}
	})
}

func TestInterpreterExecutesWhileWithoutEventCallback(t *testing.T) {
	var output string
	result := Run(context.Background(), strings.Join([]string{
		"var contador = 0",
		"enquanto contador < 2:",
		"    escreva contador",
		"    contador = contador + 1",
	}, "\n"), Host{
		Write: func(_ context.Context, text string) error {
			output += text
			return nil
		},
	})
	requireSuccessfulExecution(t, result)
	if output != "0\n1\n" {
		t.Fatalf("while output without Emit = %q", output)
	}
}

func TestInterpreterBreakStopsNearestWhile(t *testing.T) {
	t.Run("direct break", func(t *testing.T) {
		host := newMemoryExecutionHost()
		result := Run(context.Background(), strings.Join([]string{
			"enquanto verdadeiro:",
			"    pare",
			`    escreva "ignorado"`,
			`escreva "depois"`,
		}, "\n"), host.callbacks())
		requireSuccessfulExecution(t, result)
		if host.output() != "depois\n" {
			t.Fatalf("direct pare output = %q", host.output())
		}
		if len(eventsOfCategory(host.events, EventLoopCondition)) != 1 ||
			len(eventsOfCategory(host.events, EventLoopBreak)) != 1 {
			t.Fatalf("direct pare events = %#v", host.events)
		}
	})

	t.Run("through nested decisions", func(t *testing.T) {
		host := newMemoryExecutionHost()
		result := Run(context.Background(), strings.Join([]string{
			"var contador = 0",
			"enquanto verdadeiro:",
			"    contador = contador + 1",
			"    se contador == 3:",
			"        se verdadeiro:",
			"            pare",
			"        escreva 100",
			"    escreva contador",
			`escreva "Terminou"`,
		}, "\n"), host.callbacks())
		requireSuccessfulExecution(t, result)
		if host.output() != "1\n2\nTerminou\n" {
			t.Fatalf("nested-decision pare output = %q", host.output())
		}
		if len(eventsOfCategory(host.events, EventLoopBreak)) != 1 ||
			len(eventsOfCategory(host.events, EventLoopCondition)) != 3 {
			t.Fatalf("nested-decision pare events = %#v", host.events)
		}
	})

	t.Run("nested loops consume their own break", func(t *testing.T) {
		host := newMemoryExecutionHost()
		result := Run(context.Background(), strings.Join([]string{
			"var externo = 0",
			"enquanto externo < 2:",
			"    externo = externo + 1",
			"    var interno = 0",
			"    enquanto verdadeiro:",
			"        interno = interno + 1",
			"        pare",
			`    escreva "${externo}:${interno}"`,
			`escreva "Fim"`,
		}, "\n"), host.callbacks())
		requireSuccessfulExecution(t, result)
		if host.output() != "1:1\n2:1\nFim\n" {
			t.Fatalf("nested loops output = %q", host.output())
		}
		breaks := eventsOfCategory(host.events, EventLoopBreak)
		if len(breaks) != 2 {
			t.Fatalf("nested loop break events = %#v", breaks)
		}
		for _, event := range breaks {
			if event.LoopBreak == nil || event.LoopBreak.Loop != LoopKindWhile ||
				event.LoopBreak.LoopPosition != (SourcePosition{Line: 5, Column: 5}) {
				t.Fatalf("break targeted wrong loop: %#v", event)
			}
		}
	})
}

func TestInterpreterRejectsBreakOutsideLoopWithoutCallbacks(t *testing.T) {
	callbackCalls := 0
	result := Run(context.Background(), "pare", Host{
		Write: func(context.Context, string) error {
			callbackCalls++
			return nil
		},
		Emit: func(context.Context, Event) error {
			callbackCalls++
			return nil
		},
	})
	if len(result.SemanticDiagnostics) != 1 || result.Started || callbackCalls != 0 {
		t.Fatalf("pare outside loop result=%#v callbacks=%d", result, callbackCalls)
	}

	program := &Program{
		Statements: []Statement{&BreakStatement{Position: SourcePosition{Line: 1, Column: 1}}},
		Position:   SourcePosition{Line: 1, Column: 1},
		Valid:      true,
	}
	direct := Execute(context.Background(), program, Host{})
	requireRuntimeDiagnosticContaining(t, direct, "não encontrou um laço")
}

func TestInterpreterWhileEventsDescribeConditionsIterationsAndExit(t *testing.T) {
	host := newMemoryExecutionHost()
	result := Run(context.Background(), strings.Join([]string{
		"var contador = 0",
		"enquanto contador < 2:",
		"    contador = contador + 1",
	}, "\n"), host.callbacks())
	requireSuccessfulExecution(t, result)

	conditions := eventsOfCategory(host.events, EventLoopCondition)
	if len(conditions) != 3 {
		t.Fatalf("loop condition events = %#v", conditions)
	}
	for index, event := range conditions {
		wantResult := index < 2
		if event.Position != (SourcePosition{Line: 2, Column: 10}) || event.LoopCondition == nil ||
			event.LoopCondition.Loop != LoopKindWhile ||
			event.LoopCondition.LoopPosition != (SourcePosition{Line: 2, Column: 1}) ||
			event.LoopCondition.ConditionEvaluation != index+1 || event.LoopCondition.Result != wantResult {
			t.Fatalf("condition event %d = %#v", index, event)
		}
	}

	iterations := eventsOfCategory(host.events, EventLoopIteration)
	if len(iterations) != 2 {
		t.Fatalf("loop iteration events = %#v", iterations)
	}
	for index, event := range iterations {
		if event.Position != (SourcePosition{Line: 2, Column: 1}) || event.LoopIteration == nil ||
			event.LoopIteration.Iteration != index+1 {
			t.Fatalf("iteration event %d = %#v", index, event)
		}
	}

	exits := eventsOfCategory(host.events, EventLoopExit)
	if len(exits) != 1 || exits[0].Position != (SourcePosition{Line: 2, Column: 1}) || exits[0].LoopExit == nil ||
		exits[0].LoopExit.Reason != LoopExitConditionFalse || exits[0].LoopExit.Iterations != 2 ||
		exits[0].LoopExit.ConditionEvaluations != 3 {
		t.Fatalf("loop exit events = %#v", exits)
	}
	if len(eventsOfCategory(host.events, EventLoopBreak)) != 0 {
		t.Fatalf("normal loop emitted break: %#v", host.events)
	}
}

func TestInterpreterWhileEventsDescribeBreakExit(t *testing.T) {
	host := newMemoryExecutionHost()
	result := Run(context.Background(), strings.Join([]string{
		"enquanto verdadeiro:",
		"    se verdadeiro:",
		"        pare",
	}, "\n"), host.callbacks())
	requireSuccessfulExecution(t, result)

	breaks := eventsOfCategory(host.events, EventLoopBreak)
	exits := eventsOfCategory(host.events, EventLoopExit)
	if len(breaks) != 1 || breaks[0].Position != (SourcePosition{Line: 3, Column: 9}) || breaks[0].LoopBreak == nil ||
		breaks[0].LoopBreak.LoopPosition != (SourcePosition{Line: 1, Column: 1}) || breaks[0].LoopBreak.Iteration != 1 {
		t.Fatalf("pare events = %#v", breaks)
	}
	if len(exits) != 1 || exits[0].LoopExit == nil || exits[0].LoopExit.Reason != LoopExitBreak ||
		exits[0].LoopExit.Iterations != 1 || exits[0].LoopExit.ConditionEvaluations != 1 {
		t.Fatalf("break exit events = %#v", exits)
	}
	if len(eventsOfCategory(host.events, EventLoopCondition)) != 1 {
		t.Fatalf("condition was reevaluated after pare: %#v", host.events)
	}
}

func TestInterpreterLoopEventFailuresStopExecution(t *testing.T) {
	for _, category := range []EventCategory{
		EventLoopCondition,
		EventLoopIteration,
		EventLoopBreak,
		EventLoopExit,
	} {
		t.Run(string(category), func(t *testing.T) {
			cause := errors.New("falha no evento de laço")
			failed := false
			afterFailure := 0
			result := Run(context.Background(), strings.Join([]string{
				"enquanto verdadeiro:",
				"    pare",
				"escreva 1",
			}, "\n"), Host{
				Write: func(context.Context, string) error {
					t.Fatal("command after failed loop event was executed")
					return nil
				},
				Emit: func(_ context.Context, event Event) error {
					if failed {
						afterFailure++
					}
					if event.Category == category {
						failed = true
						return cause
					}
					return nil
				},
			})
			var hostError *HostError
			if result.Cancelled || !errors.Is(result.Err, cause) || !errors.As(result.Err, &hostError) ||
				hostError.Operation != "emitir evento" || afterFailure != 0 {
				t.Fatalf("loop event failure result=%#v HostError=%#v later=%d", result, hostError, afterFailure)
			}
		})
	}
}

func TestInterpreterLoopEventCancellationPreservesIndependentCause(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cause := errors.New("falha independente no evento de laço")
	failed := false
	writes := 0
	result := Run(ctx, "enquanto verdadeiro:\n    escreva 1", Host{
		Write: func(context.Context, string) error {
			writes++
			return nil
		},
		Emit: func(_ context.Context, event Event) error {
			if event.Category != EventLoopIteration {
				return nil
			}
			failed = true
			cancel()
			return cause
		},
	})

	var hostError *HostError
	if !failed || !result.Cancelled || !errors.Is(result.Err, context.Canceled) ||
		!errors.Is(result.Err, cause) || !errors.As(result.Err, &hostError) ||
		hostError.Operation != "emitir evento" || writes != 0 {
		t.Fatalf("loop event cancellation result=%#v HostError=%#v writes=%d", result, hostError, writes)
	}
}

func TestInterpreterCancelsInfiniteWhileDeterministically(t *testing.T) {
	t.Run("iteration event", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		iterations := 0
		writes := 0
		var events []Event
		result := Run(ctx, "enquanto verdadeiro:\n    escreva 1", Host{
			Write: func(context.Context, string) error {
				writes++
				return nil
			},
			Emit: func(_ context.Context, event Event) error {
				events = append(events, event)
				if event.Category == EventLoopIteration {
					iterations++
					if iterations == 3 {
						cancel()
					}
				}
				return nil
			},
		})
		if !result.Cancelled || !errors.Is(result.Err, context.Canceled) || writes != 2 || iterations != 3 {
			t.Fatalf("event cancellation result=%#v writes=%d iterations=%d", result, writes, iterations)
		}
		if len(eventsOfCategory(events, EventLoopExit)) != 0 || len(eventsOfCategory(events, EventCancelled)) != 1 {
			t.Fatalf("events after loop cancellation = %#v", events)
		}
	})

	t.Run("Write without Emit", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		writes := 0
		result := Run(ctx, "enquanto verdadeiro:\n    escreva 1", Host{
			Write: func(context.Context, string) error {
				writes++
				if writes == 3 {
					cancel()
				}
				return nil
			},
		})
		if !result.Cancelled || !errors.Is(result.Err, context.Canceled) || writes != 3 {
			t.Fatalf("Write cancellation result=%#v writes=%d", result, writes)
		}
	})
}

func TestInterpreterWhileRestoresEnvironmentAfterCancellation(t *testing.T) {
	program := parseAndAnalyzeForExecution(t, strings.Join([]string{
		"var contador = 0",
		"enquanto verdadeiro:",
		"    contador = contador + 1",
		"    escreva contador",
	}, "\n"))
	ctx, cancel := context.WithCancel(context.Background())
	root := NewEnvironment(nil)
	runner := &interpreter{
		ctx: ctx,
		host: Host{Write: func(context.Context, string) error {
			cancel()
			return nil
		}},
		environment: root,
	}

	outcome := runner.executeStatements(program.Statements)
	if !errors.Is(outcome.err, context.Canceled) || runner.environment != root {
		t.Fatalf("cancelled while outcome=%#v environment=%p root=%p", outcome, runner.environment, root)
	}
	counter, exists := root.resolve("contador", "contador")
	if !exists || counter.Value.Number != 1 {
		t.Fatalf("completed outer update was lost: counter=%#v exists=%v", counter, exists)
	}
}

func TestInterpreterWhileRestoresEnvironmentAfterBreak(t *testing.T) {
	program := parseAndAnalyzeForExecution(t, strings.Join([]string{
		"var contador = 0",
		"enquanto verdadeiro:",
		"    var local = 1",
		"    contador = contador + 1",
		"    pare",
	}, "\n"))
	root := NewEnvironment(nil)
	runner := &interpreter{
		ctx:         context.Background(),
		host:        newMemoryExecutionHost().callbacks(),
		environment: root,
	}

	outcome := runner.executeStatements(program.Statements)
	if outcome.err != nil || outcome.flow != statementFlowNext || runner.environment != root {
		t.Fatalf("break outcome=%#v environment=%p root=%p", outcome, runner.environment, root)
	}
	if _, exists := root.resolve("local", "local"); exists {
		t.Fatal("iteration-local variable escaped after pare")
	}
	counter, exists := root.resolve("contador", "contador")
	if !exists || counter.Value.Number != 1 {
		t.Fatalf("completed outer update was lost after pare: counter=%#v exists=%v", counter, exists)
	}
}

func TestInterpreterLoopEventsPreserveOrder(t *testing.T) {
	host := newMemoryExecutionHost()
	result := Run(context.Background(), "enquanto falso:\n    escreva 1", host.callbacks())
	requireSuccessfulExecution(t, result)
	want := []EventCategory{
		EventExecutionStarted,
		EventLoopCondition,
		EventLoopExit,
		EventExecutionFinished,
	}
	if got := eventCategories(host.events); !reflect.DeepEqual(got, want) {
		t.Fatalf("false while event order = %#v, want %#v", got, want)
	}
	if len(eventsOfCategory(host.events, EventLoopIteration)) != 0 {
		t.Fatalf("false condition started an iteration: %#v", host.events)
	}
}
