package language

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestInterpreterExecutesRepeat(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "false first condition still runs body",
			source: strings.Join([]string{
				"var contador = 0",
				"repita:",
				"    contador = contador + 1",
				"    escreva contador",
				"enquanto falso",
				`escreva "Fim"`,
			}, "\n"),
			want: "1\nFim\n",
		},
		{
			name: "several iterations reevaluate external value",
			source: strings.Join([]string{
				"var contador = 0",
				"repita:",
				"    contador = contador + 1",
				"    escreva contador",
				"enquanto contador < 3",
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
				t.Fatalf("repeat output = %q, want %q", got, test.want)
			}
		})
	}
}

func TestInterpreterRepeatMatchesSemanticScope(t *testing.T) {
	t.Run("body local is visible to final condition", func(t *testing.T) {
		host := newMemoryExecutionHost()
		result := Run(context.Background(), strings.Join([]string{
			"repita:",
			"    var continuar = falso",
			`    escreva "corpo: $continuar"`,
			"enquanto continuar",
			`escreva "fim"`,
		}, "\n"), host.callbacks())
		requireSuccessfulExecution(t, result)
		if got := host.output(); got != "corpo: falso\nfim\n" {
			t.Fatalf("repeat local condition output = %q", got)
		}
	})

	t.Run("body local does not escape loop", func(t *testing.T) {
		callbackCalls := 0
		result := Run(context.Background(), strings.Join([]string{
			"repita:",
			"    var local = falso",
			"enquanto local",
			"escreva local",
		}, "\n"), Host{
			Write: func(context.Context, string) error {
				callbackCalls++
				return nil
			},
			Emit: func(context.Context, Event) error {
				callbackCalls++
				return nil
			},
		})
		if len(result.SemanticDiagnostics) != 1 ||
			!strings.Contains(result.SemanticDiagnostics[0].Message, `variável "local" não foi declarada`) ||
			result.Started || callbackCalls != 0 {
			t.Fatalf("repeat escaped-local result=%#v callbacks=%d", result, callbackCalls)
		}
	})
}

func TestInterpreterRepeatInitializesExternalBeforeConditionAndFollowingUse(t *testing.T) {
	host := newMemoryExecutionHost()
	result := Run(context.Background(), strings.Join([]string{
		"var valor: numero",
		"repita:",
		"    valor = 10",
		"enquanto valor < 0",
		"escreva valor",
	}, "\n"), host.callbacks())
	requireSuccessfulExecution(t, result)
	if got := host.output(); got != "10\n" {
		t.Fatalf("initialized repeat value output = %q", got)
	}
}

func TestInterpreterRepeatRecreatesIterationScopeAndDiscardsLocals(t *testing.T) {
	program := parseAndAnalyzeForExecution(t, strings.Join([]string{
		"var contador = 0",
		"repita:",
		"    var local = contador < 2",
		"    escreva local",
		"    contador = contador + 1",
		"enquanto local",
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
		t.Fatalf("repeat outcome = %#v", outcome)
	}
	if got := host.output(); got != "verdadeiro\nverdadeiro\nfalso\n" {
		t.Fatalf("iteration-local output = %q", got)
	}
	if runner.environment != root {
		t.Fatal("current environment was not restored after repita")
	}
	if _, exists := root.resolve("local", "local"); exists {
		t.Fatal("repeat-local variable escaped into the outer environment")
	}
	counter, exists := root.resolve("contador", "contador")
	if !exists || counter.Value.Number != 3 {
		t.Fatalf("outer counter = %#v, exists=%v", counter, exists)
	}
}

func TestInterpreterBreakStopsRepeatBeforeFinalCondition(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "direct",
			source: strings.Join([]string{
				"repita:",
				`    escreva "antes"`,
				"    pare",
				`    escreva "ignorado"`,
				"enquanto 1 / 0 == 0",
				`escreva "depois"`,
			}, "\n"),
			want: "antes\ndepois\n",
		},
		{
			name: "inside nested decisions",
			source: strings.Join([]string{
				"repita:",
				"    se verdadeiro:",
				"        se verdadeiro:",
				"            pare",
				`        escreva "ignorado"`,
				"enquanto verdadeiro",
				`escreva "depois"`,
			}, "\n"),
			want: "depois\n",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			host := newMemoryExecutionHost()
			result := Run(context.Background(), test.source, host.callbacks())
			requireSuccessfulExecution(t, result)
			if got := host.output(); got != test.want {
				t.Fatalf("repeat pare output = %q, want %q", got, test.want)
			}
			if len(eventsOfCategory(host.events, EventLoopBreak)) != 1 ||
				len(eventsOfCategory(host.events, EventLoopCondition)) != 0 {
				t.Fatalf("repeat pare events = %#v", host.events)
			}
		})
	}
}

func TestInterpreterNestedWhileAndRepeatConsumeNearestBreak(t *testing.T) {
	t.Run("repeat consumes break inside while", func(t *testing.T) {
		host := newMemoryExecutionHost()
		result := Run(context.Background(), strings.Join([]string{
			"var contador = 0",
			"enquanto contador < 2:",
			"    repita:",
			"        contador = contador + 1",
			"        pare",
			"    enquanto 1 / 0 == 0",
			"    escreva contador",
		}, "\n"), host.callbacks())
		requireSuccessfulExecution(t, result)
		if got := host.output(); got != "1\n2\n" {
			t.Fatalf("nested while/repeat output = %q", got)
		}
		breaks := eventsOfCategory(host.events, EventLoopBreak)
		if len(breaks) != 2 {
			t.Fatalf("repeat break events = %#v", breaks)
		}
		for _, event := range breaks {
			if event.LoopBreak == nil || event.LoopBreak.Loop != LoopKindRepeat ||
				event.LoopBreak.LoopPosition != (SourcePosition{Line: 3, Column: 5}) {
				t.Fatalf("pare targeted wrong nested loop: %#v", event)
			}
		}
	})

	t.Run("inner while does not stop outer repeat", func(t *testing.T) {
		host := newMemoryExecutionHost()
		result := Run(context.Background(), strings.Join([]string{
			"var contador = 0",
			"repita:",
			"    enquanto verdadeiro:",
			"        pare",
			"    contador = contador + 1",
			"enquanto contador < 2",
			"escreva contador",
		}, "\n"), host.callbacks())
		requireSuccessfulExecution(t, result)
		if got := host.output(); got != "2\n" {
			t.Fatalf("inner while output = %q", got)
		}
	})
}

func TestInterpreterRepeatStopsOnBodyOrConditionError(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{
			name: "body",
			source: strings.Join([]string{
				"var valor = 0",
				"repita:",
				"    valor = valor + 1",
				"    escreva 1 / 0",
				"enquanto verdadeiro",
			}, "\n"),
		},
		{
			name: "condition",
			source: strings.Join([]string{
				"var valor = 0",
				"repita:",
				"    valor = valor + 1",
				"enquanto 1 / 0 == 0",
			}, "\n"),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program := parseAndAnalyzeForExecution(t, test.source)
			root := NewEnvironment(nil)
			runner := &interpreter{
				ctx:         context.Background(),
				host:        newMemoryExecutionHost().callbacks(),
				environment: root,
			}
			outcome := runner.executeStatements(program.Statements)
			var runtime *runtimeFailure
			if !errors.As(outcome.err, &runtime) ||
				!strings.Contains(runtime.diagnostic.Message, "dividir um número por zero") {
				t.Fatalf("repeat failure outcome = %#v", outcome)
			}
			value, exists := root.resolve("valor", "valor")
			if !exists || value.Value.Number != 1 || runner.environment != root {
				t.Fatalf("outer state after repeat error: value=%#v exists=%v", value, exists)
			}
		})
	}
}

func TestInterpreterRepeatEventsDescribePostTestOrder(t *testing.T) {
	host := newMemoryExecutionHost()
	result := Run(context.Background(), strings.Join([]string{
		"var contador = 0",
		"repita:",
		"    contador = contador + 1",
		"enquanto contador < 2",
	}, "\n"), host.callbacks())
	requireSuccessfulExecution(t, result)

	iterations := eventsOfCategory(host.events, EventLoopIteration)
	conditions := eventsOfCategory(host.events, EventLoopCondition)
	exits := eventsOfCategory(host.events, EventLoopExit)
	if len(iterations) != 2 || len(conditions) != 2 || len(exits) != 1 {
		t.Fatalf("repeat loop events = %#v", host.events)
	}
	for index := range iterations {
		if iterations[index].Position != (SourcePosition{Line: 2, Column: 1}) ||
			iterations[index].LoopIteration == nil ||
			iterations[index].LoopIteration.Loop != LoopKindRepeat ||
			iterations[index].LoopIteration.Iteration != index+1 {
			t.Fatalf("repeat iteration %d = %#v", index, iterations[index])
		}
		if conditions[index].Position != (SourcePosition{Line: 4, Column: 10}) ||
			conditions[index].LoopCondition == nil ||
			conditions[index].LoopCondition.Loop != LoopKindRepeat ||
			conditions[index].LoopCondition.ConditionEvaluation != index+1 ||
			conditions[index].LoopCondition.Result != (index == 0) {
			t.Fatalf("repeat condition %d = %#v", index, conditions[index])
		}
	}
	if exits[0].Position != (SourcePosition{Line: 2, Column: 1}) || exits[0].LoopExit == nil ||
		exits[0].LoopExit.Loop != LoopKindRepeat || exits[0].LoopExit.Reason != LoopExitConditionFalse ||
		exits[0].LoopExit.Iterations != 2 || exits[0].LoopExit.ConditionEvaluations != 2 {
		t.Fatalf("repeat exit = %#v", exits[0])
	}

	wantLoopOrder := []EventCategory{
		EventLoopIteration,
		EventLoopCondition,
		EventLoopIteration,
		EventLoopCondition,
		EventLoopExit,
	}
	var gotLoopOrder []EventCategory
	for _, event := range host.events {
		switch event.Category {
		case EventLoopIteration, EventLoopCondition, EventLoopBreak, EventLoopExit:
			gotLoopOrder = append(gotLoopOrder, event.Category)
		}
	}
	if !reflect.DeepEqual(gotLoopOrder, wantLoopOrder) {
		t.Fatalf("repeat event order = %#v, want %#v", gotLoopOrder, wantLoopOrder)
	}
}

func TestInterpreterRepeatBreakEventHasNoConditionEvent(t *testing.T) {
	host := newMemoryExecutionHost()
	result := Run(context.Background(), "repita:\n    pare\nenquanto verdadeiro", host.callbacks())
	requireSuccessfulExecution(t, result)

	breaks := eventsOfCategory(host.events, EventLoopBreak)
	exits := eventsOfCategory(host.events, EventLoopExit)
	if len(breaks) != 1 || breaks[0].Position != (SourcePosition{Line: 2, Column: 5}) ||
		breaks[0].LoopBreak == nil || breaks[0].LoopBreak.Loop != LoopKindRepeat ||
		breaks[0].LoopBreak.LoopPosition != (SourcePosition{Line: 1, Column: 1}) ||
		breaks[0].LoopBreak.Iteration != 1 {
		t.Fatalf("repeat break = %#v", breaks)
	}
	if len(exits) != 1 || exits[0].LoopExit == nil || exits[0].LoopExit.Reason != LoopExitBreak ||
		exits[0].LoopExit.Iterations != 1 || exits[0].LoopExit.ConditionEvaluations != 0 {
		t.Fatalf("repeat break exit = %#v", exits)
	}
	if len(eventsOfCategory(host.events, EventLoopCondition)) != 0 {
		t.Fatalf("repeat condition was evaluated after pare: %#v", host.events)
	}
}

func TestInterpreterRepeatEventFailuresAndCancellationStopExecution(t *testing.T) {
	t.Run("callback failure", func(t *testing.T) {
		cause := errors.New("falha no evento de repita")
		failed := false
		laterCalls := 0
		result := Run(context.Background(), "repita:\n    escreva 1\nenquanto falso\nescreva 2", Host{
			Write: func(context.Context, string) error {
				if failed {
					laterCalls++
				}
				return nil
			},
			Emit: func(_ context.Context, event Event) error {
				if failed {
					laterCalls++
				}
				if event.Category == EventLoopCondition {
					failed = true
					return cause
				}
				return nil
			},
		})
		var hostError *HostError
		if !errors.Is(result.Err, cause) || !errors.As(result.Err, &hostError) ||
			hostError.Operation != "emitir evento" || laterCalls != 0 {
			t.Fatalf("repeat event failure result=%#v host=%#v later=%d", result, hostError, laterCalls)
		}
	})

	t.Run("cancellation with independent callback error", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cause := errors.New("falha independente no evento de repita")
		writes := 0
		result := Run(ctx, "repita:\n    escreva 1\nenquanto verdadeiro", Host{
			Write: func(context.Context, string) error {
				writes++
				return nil
			},
			Emit: func(_ context.Context, event Event) error {
				if event.Category == EventLoopCondition {
					cancel()
					return cause
				}
				return nil
			},
		})
		var hostError *HostError
		if !result.Cancelled || !errors.Is(result.Err, context.Canceled) ||
			!errors.Is(result.Err, cause) || !errors.As(result.Err, &hostError) ||
			hostError.Operation != "emitir evento" || writes != 1 {
			t.Fatalf("repeat cancellation result=%#v host=%#v writes=%d", result, hostError, writes)
		}
	})
}

func TestInterpreterExecutesRepeatWithoutEventCallback(t *testing.T) {
	var output string
	result := Run(context.Background(), strings.Join([]string{
		"var contador = 0",
		"repita:",
		"    contador = contador + 1",
		"    escreva contador",
		"enquanto contador < 2",
	}, "\n"), Host{
		Write: func(_ context.Context, text string) error {
			output += text
			return nil
		},
	})
	requireSuccessfulExecution(t, result)
	if output != "1\n2\n" {
		t.Fatalf("repeat output without Emit = %q", output)
	}
}

func TestInterpreterCancelsInfiniteRepeatDeterministically(t *testing.T) {
	t.Run("iteration event", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		iterations := 0
		writes := 0
		result := Run(ctx, "repita:\n    escreva 1\nenquanto verdadeiro", Host{
			Write: func(context.Context, string) error {
				writes++
				return nil
			},
			Emit: func(_ context.Context, event Event) error {
				if event.Category == EventLoopIteration {
					iterations++
					if iterations == 3 {
						cancel()
					}
				}
				return nil
			},
		})
		if !result.Cancelled || !errors.Is(result.Err, context.Canceled) || iterations != 3 || writes != 2 {
			t.Fatalf("repeat event cancellation result=%#v iterations=%d writes=%d", result, iterations, writes)
		}
	})

	t.Run("Write without Emit", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		writes := 0
		result := Run(ctx, "repita:\n    escreva 1\nenquanto verdadeiro", Host{
			Write: func(context.Context, string) error {
				writes++
				if writes == 3 {
					cancel()
				}
				return nil
			},
		})
		if !result.Cancelled || !errors.Is(result.Err, context.Canceled) || writes != 3 {
			t.Fatalf("repeat Write cancellation result=%#v writes=%d", result, writes)
		}
	})
}

func TestInterpreterRepeatRestoresEnvironmentAfterBreakAndCancellation(t *testing.T) {
	t.Run("break", func(t *testing.T) {
		program := parseAndAnalyzeForExecution(t, strings.Join([]string{
			"var contador = 0",
			"repita:",
			"    var local = 1",
			"    contador = contador + 1",
			"    pare",
			"enquanto verdadeiro",
		}, "\n"))
		root := NewEnvironment(nil)
		runner := &interpreter{
			ctx:         context.Background(),
			host:        newMemoryExecutionHost().callbacks(),
			environment: root,
		}
		outcome := runner.executeStatements(program.Statements)
		if outcome.err != nil || outcome.flow != statementFlowNext || runner.environment != root {
			t.Fatalf("repeat break outcome=%#v environment=%p root=%p", outcome, runner.environment, root)
		}
		if _, exists := root.resolve("local", "local"); exists {
			t.Fatal("repeat local escaped after pare")
		}
		counter, exists := root.resolve("contador", "contador")
		if !exists || counter.Value.Number != 1 {
			t.Fatalf("completed update lost after repeat pare: counter=%#v exists=%v", counter, exists)
		}
	})

	t.Run("cancellation", func(t *testing.T) {
		program := parseAndAnalyzeForExecution(t, strings.Join([]string{
			"var contador = 0",
			"repita:",
			"    contador = contador + 1",
			"    escreva contador",
			"enquanto verdadeiro",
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
			t.Fatalf("cancelled repeat outcome=%#v environment=%p root=%p", outcome, runner.environment, root)
		}
		counter, exists := root.resolve("contador", "contador")
		if !exists || counter.Value.Number != 1 {
			t.Fatalf("completed update lost after repeat cancellation: counter=%#v exists=%v", counter, exists)
		}
	})
}

func TestInterpreterSemanticBlocksNonLogicalRepeatConditionBeforeCallbacks(t *testing.T) {
	callbackCalls := 0
	result := Run(context.Background(), "repita:\n    escreva 1\nenquanto 1", Host{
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
		t.Fatalf("non-logical repeat result=%#v callbacks=%d", result, callbackCalls)
	}
}
