package language

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestInterpreterExecutesInclusiveForIntervals(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{name: "increasing", source: "para i em 1..3:\n    escreva i", want: "1\n2\n3\n"},
		{name: "decreasing", source: "para i em 3..1:\n    escreva i", want: "3\n2\n1\n"},
		{name: "equal bounds", source: "para i em 2..2:\n    escreva i", want: "2\n"},
		{name: "negative through zero", source: "para i em -2..2:\n    escreva i", want: "-2\n-1\n0\n1\n2\n"},
		{name: "integral decimal", source: "para i em 10.0..10.0:\n    escreva i", want: "10\n"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			host := newMemoryExecutionHost()
			result := Run(context.Background(), test.source, host.callbacks())
			requireSuccessfulExecution(t, result)
			if got := host.output(); got != test.want {
				t.Fatalf("for output = %q, want %q", got, test.want)
			}
		})
	}
}

func TestInterpreterForRejectsFractionalBounds(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
		line   int
		column int
	}{
		{name: "start", source: "para i em 2.5..3:\n    escreva i", line: 1, column: 11},
		{name: "end", source: "para i em 1..2.5:\n    escreva i", line: 1, column: 14},
	} {
		t.Run(test.name, func(t *testing.T) {
			host := newMemoryExecutionHost()
			result := Run(context.Background(), test.source, host.callbacks())
			requireRuntimeDiagnosticContaining(t, result, "precisa ser um número inteiro")
			if result.RuntimeDiagnostics[0].Line != test.line || result.RuntimeDiagnostics[0].Column != test.column {
				t.Fatalf("fractional diagnostic = %#v", result.RuntimeDiagnostics[0])
			}
			if host.output() != "" || len(eventsOfCategory(host.events, EventForRange)) != 0 ||
				len(eventsOfCategory(host.events, EventLoopIteration)) != 0 {
				t.Fatalf("fractional interval effects: output=%q events=%#v", host.output(), host.events)
			}
		})
	}
}

func TestInterpreterForEvaluatesBoundsOnceFromLeftToRight(t *testing.T) {
	host := newMemoryExecutionHost()
	result := Run(context.Background(), strings.Join([]string{
		"var inicio = 1",
		"var fim = 3",
		"para i em inicio + 0..fim * 1:",
		"    inicio = 100",
		"    fim = 0",
		"    escreva i",
	}, "\n"), host.callbacks())
	requireSuccessfulExecution(t, result)
	if got := host.output(); got != "1\n2\n3\n" {
		t.Fatalf("captured bounds output = %q", got)
	}
	operations := eventsOfCategory(host.events, EventBinaryOperation)
	if len(operations) != 2 || operations[0].Operation.Operator != "+" || operations[1].Operation.Operator != "*" {
		t.Fatalf("bound evaluation operations = %#v", operations)
	}
	ranges := eventsOfCategory(host.events, EventForRange)
	if len(ranges) != 1 || ranges[0].ForRange == nil ||
		ranges[0].ForRange.Start.Number != 1 || ranges[0].ForRange.End.Number != 3 {
		t.Fatalf("captured range event = %#v", ranges)
	}
}

func TestInterpreterForStartFailureSkipsEnd(t *testing.T) {
	host := newMemoryExecutionHost()
	result := Run(context.Background(), "para i em 1 / 0..2 + 3:\n    escreva i", host.callbacks())
	requireRuntimeDiagnosticContaining(t, result, "dividir um número por zero")
	if len(eventsOfCategory(host.events, EventBinaryOperation)) != 0 ||
		len(eventsOfCategory(host.events, EventForRange)) != 0 ||
		len(eventsOfCategory(host.events, EventLoopIteration)) != 0 {
		t.Fatalf("end was evaluated after start failure: %#v", host.events)
	}
}

func TestInterpreterForIteratorScopeAndCanonicalName(t *testing.T) {
	composed := "média"
	decomposed := "me\u0301dia"
	program := parseAndAnalyzeForExecution(t, strings.Join([]string{
		"var total = 0",
		"para " + composed + " em 1..3:",
		"    var local = " + decomposed,
		"    total = total + local",
		"    escreva \"$" + decomposed + "\"",
	}, "\n"))
	host := newMemoryExecutionHost()
	root := NewEnvironment(nil)
	runner := &interpreter{
		ctx:         context.Background(),
		host:        host.callbacks(),
		environment: root,
	}

	outcome := runner.executeStatements(program.Statements)
	if outcome.err != nil || outcome.flow != statementFlowNext || runner.environment != root || len(runner.loops) != 0 {
		t.Fatalf("for outcome=%#v environment=%p root=%p loops=%#v", outcome, runner.environment, root, runner.loops)
	}
	if host.output() != "1\n2\n3\n" {
		t.Fatalf("Unicode iterator output = %q", host.output())
	}
	if _, exists := root.resolve(composed, composed); exists {
		t.Fatal("for iterator escaped into the outer environment")
	}
	if _, exists := root.resolve("local", "local"); exists {
		t.Fatal("for body local escaped into the outer environment")
	}
	total, exists := root.resolve("total", "total")
	if !exists || total.Value.Number != 6 {
		t.Fatalf("outer total = %#v, exists=%v", total, exists)
	}
}

func TestInterpreterForIteratorRejectsStudentWrites(t *testing.T) {
	t.Run("semantic blocking", func(t *testing.T) {
		composed := "índice"
		decomposed := "i\u0301ndice"
		for _, operation := range []string{decomposed + " = 7", "leia " + decomposed} {
			callbackCalls := 0
			result := Run(context.Background(), strings.Join([]string{
				"para " + composed + " em 1..2:",
				"    " + operation,
			}, "\n"), Host{
				Read: func(context.Context, InputRequest) (string, error) {
					callbackCalls++
					return "1", nil
				},
				Write: func(context.Context, string) error {
					callbackCalls++
					return nil
				},
				Emit: func(context.Context, Event) error {
					callbackCalls++
					return nil
				},
			})
			if len(result.SemanticDiagnostics) != 1 || result.Started || callbackCalls != 0 ||
				!strings.Contains(result.SemanticDiagnostics[0].Message, "controlado pelo laço para") {
				t.Fatalf("iterator write result=%#v callbacks=%d", result, callbackCalls)
			}
		}
	})

	t.Run("runtime protection", func(t *testing.T) {
		tokens, lexical := Lex("para i em 1..2:\n    i = 7")
		if len(lexical) != 0 {
			t.Fatalf("lexical diagnostics = %#v", lexical)
		}
		program, syntactic := Parse(tokens)
		if len(syntactic) != 0 || program == nil || !program.Valid {
			t.Fatalf("parse result program=%#v diagnostics=%#v", program, syntactic)
		}
		root := NewEnvironment(nil)
		runner := &interpreter{ctx: context.Background(), environment: root}
		outcome := runner.executeStatements(program.Statements)
		var failure *runtimeFailure
		if !errors.As(outcome.err, &failure) || !strings.Contains(failure.diagnostic.Message, "controlado pelo laço para") {
			t.Fatalf("runtime iterator protection outcome=%#v", outcome)
		}
		if runner.environment != root || len(runner.loops) != 0 {
			t.Fatalf("runtime protection did not restore state: environment=%p root=%p loops=%#v", runner.environment, root, runner.loops)
		}
	})
}

func TestInterpreterForSemanticCollisionsBlockExecution(t *testing.T) {
	composed := "média"
	decomposed := "me\u0301dia"
	callbackCalls := 0
	result := Run(context.Background(), strings.Join([]string{
		"var " + composed + " = 10",
		"para " + decomposed + " em 1..2:",
		"    escreva " + decomposed,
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
	if len(result.SemanticDiagnostics) != 1 || result.Started || callbackCalls != 0 ||
		!strings.Contains(result.SemanticDiagnostics[0].Message, "escopo visível") {
		t.Fatalf("canonical collision result=%#v callbacks=%d", result, callbackCalls)
	}
}

func TestInterpreterBreakStopsForAndFollowingCommandsContinue(t *testing.T) {
	host := newMemoryExecutionHost()
	result := Run(context.Background(), strings.Join([]string{
		"para i em 1..3:",
		"    se i == 2:",
		"        pare",
		"    escreva i",
		`escreva "fim"`,
	}, "\n"), host.callbacks())
	requireSuccessfulExecution(t, result)
	if host.output() != "1\nfim\n" {
		t.Fatalf("for pare output = %q", host.output())
	}
	iterations := eventsOfCategory(host.events, EventLoopIteration)
	breaks := eventsOfCategory(host.events, EventLoopBreak)
	exits := eventsOfCategory(host.events, EventLoopExit)
	if len(iterations) != 2 || len(breaks) != 1 || breaks[0].LoopBreak == nil ||
		breaks[0].LoopBreak.Loop != LoopKindFor || breaks[0].LoopBreak.Iteration != 2 ||
		len(exits) != 1 || exits[0].LoopExit == nil || exits[0].LoopExit.Reason != LoopExitBreak {
		t.Fatalf("for pare events = %#v", host.events)
	}
}

func TestInterpreterNestedForWhileAndRepeatConsumeNearestBreak(t *testing.T) {
	host := newMemoryExecutionHost()
	result := Run(context.Background(), strings.Join([]string{
		"para i em 1..2:",
		"    enquanto verdadeiro:",
		"        pare",
		"    repita:",
		"        pare",
		"    enquanto falso",
		"    escreva i",
	}, "\n"), host.callbacks())
	requireSuccessfulExecution(t, result)
	if host.output() != "1\n2\n" {
		t.Fatalf("nested loops output = %q", host.output())
	}
	breaks := eventsOfCategory(host.events, EventLoopBreak)
	if len(breaks) != 4 {
		t.Fatalf("nested break events = %#v", breaks)
	}
	for index, event := range breaks {
		want := LoopKindWhile
		if index%2 == 1 {
			want = LoopKindRepeat
		}
		if event.LoopBreak == nil || event.LoopBreak.Loop != want {
			t.Fatalf("nested break %d = %#v, want %s", index, event, want)
		}
	}
	forExits := 0
	for _, event := range eventsOfCategory(host.events, EventLoopExit) {
		if event.LoopExit != nil && event.LoopExit.Loop == LoopKindFor {
			forExits++
			if event.LoopExit.Reason != LoopExitRangeComplete {
				t.Fatalf("outer for exit = %#v", event)
			}
		}
	}
	if forExits != 1 {
		t.Fatalf("for exit count = %d", forExits)
	}
}

func TestInterpreterInnerForBreakDoesNotStopOuterWhile(t *testing.T) {
	host := newMemoryExecutionHost()
	result := Run(context.Background(), strings.Join([]string{
		"var contador = 0",
		"enquanto contador < 2:",
		"    para i em 1..3:",
		"        contador = contador + 1",
		"        pare",
		"    escreva contador",
	}, "\n"), host.callbacks())
	requireSuccessfulExecution(t, result)
	if host.output() != "1\n2\n" {
		t.Fatalf("inner for output = %q", host.output())
	}
}

func TestInterpreterForPreservesOuterUpdatesAndRestoresAfterError(t *testing.T) {
	program := parseAndAnalyzeForExecution(t, strings.Join([]string{
		"var total = 0",
		"para i em 1..3:",
		"    total = total + i",
		"    escreva 1 / 0",
	}, "\n"))
	root := NewEnvironment(nil)
	host := newMemoryExecutionHost()
	runner := &interpreter{ctx: context.Background(), host: host.callbacks(), environment: root}
	outcome := runner.executeStatements(program.Statements)
	var failure *runtimeFailure
	if !errors.As(outcome.err, &failure) || !strings.Contains(failure.diagnostic.Message, "dividir um número por zero") {
		t.Fatalf("for error outcome = %#v", outcome)
	}
	total, exists := root.resolve("total", "total")
	if !exists || total.Value.Number != 1 || runner.environment != root || len(runner.loops) != 0 {
		t.Fatalf("state after for error: total=%#v exists=%v environment=%p root=%p loops=%#v", total, exists, runner.environment, root, runner.loops)
	}
	if len(eventsOfCategory(host.events, EventLoopExit)) != 0 {
		t.Fatalf("for emitted normal exit after error: %#v", host.events)
	}
}

func TestInterpreterForEventsDescribeRangeIterationsAndExit(t *testing.T) {
	host := newMemoryExecutionHost()
	result := Run(context.Background(), "para i em 2..3:\n    escreva i", host.callbacks())
	requireSuccessfulExecution(t, result)

	ranges := eventsOfCategory(host.events, EventForRange)
	if len(ranges) != 1 || ranges[0].Position != (SourcePosition{Line: 1, Column: 1}) || ranges[0].ForRange == nil {
		t.Fatalf("for range events = %#v", ranges)
	}
	rangeData := ranges[0].ForRange
	if rangeData.Loop != LoopKindFor || rangeData.IteratorName != "i" || rangeData.IteratorCanonical != "i" ||
		rangeData.StartPosition != (SourcePosition{Line: 1, Column: 11}) ||
		rangeData.EndPosition != (SourcePosition{Line: 1, Column: 14}) ||
		rangeData.Start.Number != 2 || rangeData.End.Number != 3 || rangeData.Step.Number != 1 ||
		rangeData.Direction != ForDirectionIncreasing {
		t.Fatalf("for range data = %#v", rangeData)
	}

	iterations := eventsOfCategory(host.events, EventLoopIteration)
	if len(iterations) != 2 {
		t.Fatalf("for iterations = %#v", iterations)
	}
	for index, event := range iterations {
		if event.Position != (SourcePosition{Line: 1, Column: 1}) || event.LoopIteration == nil ||
			event.LoopIteration.Loop != LoopKindFor || event.LoopIteration.Iteration != index+1 ||
			event.LoopIteration.Iterator == nil || event.LoopIteration.Iterator.Name != "i" ||
			event.LoopIteration.Iterator.Value.Number != float64(index+2) {
			t.Fatalf("for iteration %d = %#v", index, event)
		}
	}
	if iterations[0].LoopIteration.Iterator.Value.Number != 2 {
		t.Fatal("first iterator snapshot changed after later advancement")
	}

	exits := eventsOfCategory(host.events, EventLoopExit)
	if len(exits) != 1 || exits[0].LoopExit == nil || exits[0].LoopExit.Loop != LoopKindFor ||
		exits[0].LoopExit.Reason != LoopExitRangeComplete || exits[0].LoopExit.Iterations != 2 ||
		exits[0].LoopExit.ConditionEvaluations != 0 {
		t.Fatalf("for exit = %#v", exits)
	}
	if len(eventsOfCategory(host.events, EventLoopCondition)) != 0 {
		t.Fatalf("for invented condition events: %#v", host.events)
	}

	want := []EventCategory{
		EventExecutionStarted,
		EventForRange,
		EventLoopIteration,
		EventOutput,
		EventLoopIteration,
		EventOutput,
		EventLoopExit,
		EventExecutionFinished,
	}
	if got := eventCategories(host.events); !reflect.DeepEqual(got, want) {
		t.Fatalf("for event order = %#v, want %#v", got, want)
	}

	t.Run("decreasing range", func(t *testing.T) {
		host := newMemoryExecutionHost()
		result := Run(context.Background(), "para i em 2..1:\n    escreva i", host.callbacks())
		requireSuccessfulExecution(t, result)
		ranges := eventsOfCategory(host.events, EventForRange)
		if len(ranges) != 1 || ranges[0].ForRange == nil ||
			ranges[0].ForRange.Direction != ForDirectionDecreasing || ranges[0].ForRange.Step.Number != -1 {
			t.Fatalf("decreasing range event = %#v", ranges)
		}
	})
}

func TestInterpreterForEventFailuresStopBeforeFollowingEffects(t *testing.T) {
	for _, category := range []EventCategory{EventForRange, EventLoopIteration, EventLoopExit} {
		t.Run(string(category), func(t *testing.T) {
			cause := errors.New("falha no evento de para")
			failed := false
			laterCallbacks := 0
			writes := 0
			result := Run(context.Background(), "para i em 1..1:\n    escreva i\nescreva 99", Host{
				Write: func(context.Context, string) error {
					if failed {
						laterCallbacks++
					}
					writes++
					return nil
				},
				Emit: func(_ context.Context, event Event) error {
					if failed {
						laterCallbacks++
					}
					if event.Category == category {
						failed = true
						return cause
					}
					return nil
				},
			})
			var hostError *HostError
			if !errors.Is(result.Err, cause) || !errors.As(result.Err, &hostError) ||
				hostError.Operation != "emitir evento" || laterCallbacks != 0 {
				t.Fatalf("for event failure result=%#v host=%#v later=%d", result, hostError, laterCallbacks)
			}
			wantWrites := 0
			if category == EventLoopExit {
				wantWrites = 1
			}
			if writes != wantWrites {
				t.Fatalf("writes before %s failure = %d, want %d", category, writes, wantWrites)
			}
		})
	}
}

func TestInterpreterForEventCancellationPreservesIndependentCause(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cause := errors.New("falha independente no evento de intervalo")
	writes := 0
	result := Run(ctx, "para i em 1..2:\n    escreva i", Host{
		Write: func(context.Context, string) error {
			writes++
			return nil
		},
		Emit: func(_ context.Context, event Event) error {
			if event.Category == EventForRange {
				cancel()
				return cause
			}
			return nil
		},
	})
	var hostError *HostError
	if !result.Cancelled || !errors.Is(result.Err, context.Canceled) || !errors.Is(result.Err, cause) ||
		!errors.As(result.Err, &hostError) || hostError.Operation != "emitir evento" || writes != 0 {
		t.Fatalf("for event cancellation result=%#v host=%#v writes=%d", result, hostError, writes)
	}
}

func TestInterpreterExecutesForWithoutEventCallback(t *testing.T) {
	var output string
	result := Run(context.Background(), "para i em 1..2:\n    escreva i", Host{
		Write: func(_ context.Context, text string) error {
			output += text
			return nil
		},
	})
	requireSuccessfulExecution(t, result)
	if output != "1\n2\n" {
		t.Fatalf("for output without Emit = %q", output)
	}
}

func TestInterpreterCancelsForWithoutEventCallback(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	writes := 0
	result := Run(ctx, "para i em 1..10:\n    escreva i", Host{
		Write: func(context.Context, string) error {
			writes++
			if writes == 3 {
				cancel()
			}
			return nil
		},
	})
	if !result.Cancelled || !errors.Is(result.Err, context.Canceled) || writes != 3 {
		t.Fatalf("for cancellation result=%#v writes=%d", result, writes)
	}
}

func TestInterpreterForRestoresEnvironmentAfterBreakAndCancellation(t *testing.T) {
	t.Run("break", func(t *testing.T) {
		program := parseAndAnalyzeForExecution(t, strings.Join([]string{
			"var total = 0",
			"para i em 1..3:",
			"    total = total + i",
			"    pare",
		}, "\n"))
		root := NewEnvironment(nil)
		runner := &interpreter{ctx: context.Background(), host: newMemoryExecutionHost().callbacks(), environment: root}
		outcome := runner.executeStatements(program.Statements)
		if outcome.err != nil || outcome.flow != statementFlowNext || runner.environment != root || len(runner.loops) != 0 {
			t.Fatalf("for break outcome=%#v environment=%p root=%p loops=%#v", outcome, runner.environment, root, runner.loops)
		}
		total, exists := root.resolve("total", "total")
		if !exists || total.Value.Number != 1 {
			t.Fatalf("completed update lost after for pare: total=%#v exists=%v", total, exists)
		}
		if _, exists := root.resolve("i", "i"); exists {
			t.Fatal("iterator escaped after for pare")
		}
	})

	t.Run("cancellation", func(t *testing.T) {
		program := parseAndAnalyzeForExecution(t, strings.Join([]string{
			"var total = 0",
			"para i em 1..3:",
			"    total = total + i",
			"    escreva i",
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
		if !errors.Is(outcome.err, context.Canceled) || runner.environment != root || len(runner.loops) != 0 {
			t.Fatalf("for cancellation outcome=%#v environment=%p root=%p loops=%#v", outcome, runner.environment, root, runner.loops)
		}
		total, exists := root.resolve("total", "total")
		if !exists || total.Value.Number != 1 {
			t.Fatalf("completed update lost after for cancellation: total=%#v exists=%v", total, exists)
		}
		if _, exists := root.resolve("i", "i"); exists {
			t.Fatal("iterator escaped after for cancellation")
		}
	})
}

func TestInterpreterForHandlesFloat64PrecisionLimits(t *testing.T) {
	t.Run("large equal bounds need no advancement", func(t *testing.T) {
		host := newMemoryExecutionHost()
		result := Run(context.Background(), "para i em 9007199254740992..9007199254740992:\n    escreva i", host.callbacks())
		requireSuccessfulExecution(t, result)
		if host.output() != "9007199254740992\n" {
			t.Fatalf("large equal output = %q", host.output())
		}
	})

	t.Run("no progress", func(t *testing.T) {
		host := newMemoryExecutionHost()
		result := Run(context.Background(), "para i em 9007199254740992..9007199254740994:\n    escreva i", host.callbacks())
		requireRuntimeDiagnosticContaining(t, result, "não pode avançar uma unidade")
		if host.output() != "9007199254740992\n" || len(eventsOfCategory(host.events, EventLoopExit)) != 0 {
			t.Fatalf("no-progress effects: output=%q events=%#v", host.output(), host.events)
		}
	})

	t.Run("incorrect unit advancement", func(t *testing.T) {
		host := newMemoryExecutionHost()
		result := Run(context.Background(), "para i em 9007199254740994..9007199254740996:\n    escreva i", host.callbacks())
		requireRuntimeDiagnosticContaining(t, result, "representar exatamente o avanço de uma unidade")
		if host.output() != "9007199254740994\n" || len(eventsOfCategory(host.events, EventLoopExit)) != 0 {
			t.Fatalf("incorrect-progress effects: output=%q events=%#v", host.output(), host.events)
		}
	})
}
