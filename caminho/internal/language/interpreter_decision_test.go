package language

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestInterpreterSelectsDecisionBranches(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   string
	}{
		{
			name: "se verdadeiro",
			source: strings.Join([]string{
				"se verdadeiro:",
				`    escreva "se"`,
				`escreva "fim"`,
			}, "\n"),
			want: "se\nfim\n",
		},
		{
			name: "se falso sem senao",
			source: strings.Join([]string{
				"se falso:",
				`    escreva "ignorado"`,
				`escreva "fim"`,
			}, "\n"),
			want: "fim\n",
		},
		{
			name: "senao",
			source: strings.Join([]string{
				"se falso:",
				`    escreva "ignorado"`,
				"senao:",
				`    escreva "senao"`,
			}, "\n"),
			want: "senao\n",
		},
		{
			name: "varios senao se",
			source: strings.Join([]string{
				"se falso:",
				`    escreva "se"`,
				"senao se falso:",
				`    escreva "primeiro"`,
				"senao se verdadeiro:",
				`    escreva "segundo"`,
				"senao:",
				`    escreva "senao"`,
			}, "\n"),
			want: "segundo\n",
		},
		{
			name: "somente primeiro ramo verdadeiro",
			source: strings.Join([]string{
				"se verdadeiro:",
				`    escreva "primeiro"`,
				"senao se 1 / 0 == 0:",
				`    escreva "segundo"`,
				"senao:",
				"    escreva 1 / 0",
			}, "\n"),
			want: "primeiro\n",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			host := newMemoryExecutionHost()
			result := Run(context.Background(), test.source, host.callbacks())
			requireSuccessfulExecution(t, result)
			if got := host.output(); got != test.want {
				t.Fatalf("output = %q, want %q", got, test.want)
			}
		})
	}
}

func TestInterpreterDoesNotEvaluateUnselectedDecisionBranches(t *testing.T) {
	host := &readExecutionHost{inputs: []string{"99"}}
	result := Run(context.Background(), strings.Join([]string{
		"var entrada: numero",
		"se verdadeiro:",
		`    escreva "escolhido"`,
		"senao se 1 / 0 == 0:",
		"    leia entrada",
		"senao:",
		"    escreva 1 / 0",
		`escreva "fim"`,
	}, "\n"), host.callbacks())

	requireSuccessfulExecution(t, result)
	if got := host.output(); got != "escolhido\nfim\n" || host.readCalls != 0 {
		t.Fatalf("unselected branch effects: output=%q readCalls=%d", got, host.readCalls)
	}
	for _, event := range eventsOfCategory(host.events, EventBinaryOperation) {
		if event.Operation != nil && event.Operation.Operator == "/" {
			t.Fatalf("unselected division was evaluated: %#v", event)
		}
	}
	if got := len(eventsOfCategory(host.events, EventDecisionCondition)); got != 1 {
		t.Fatalf("evaluated condition count = %d, want 1", got)
	}
}

func TestInterpreterExecutesNestedDecisionsAndUpdatesOuterVariables(t *testing.T) {
	host := &readExecutionHost{inputs: []string{"2"}}
	result := Run(context.Background(), strings.Join([]string{
		"var total = 1",
		"var entrada = 0",
		"se verdadeiro:",
		"    total = 3",
		"    leia entrada",
		"    se entrada == 2:",
		"        total = total + entrada",
		"    senao:",
		"        total = 100",
		"escreva total",
		"escreva entrada",
	}, "\n"), host.callbacks())

	requireSuccessfulExecution(t, result)
	if got := host.output(); got != "5\n2\n" || host.readCalls != 1 {
		t.Fatalf("nested decision result: output=%q reads=%d", got, host.readCalls)
	}
}

func TestInterpreterDiscardsDecisionBlockVariables(t *testing.T) {
	program := parseAndAnalyzeForExecution(t, strings.Join([]string{
		"se verdadeiro:",
		"    var local = 10",
	}, "\n"))
	outer := NewEnvironment(nil)
	runner := &interpreter{
		ctx:         context.Background(),
		host:        newMemoryExecutionHost().callbacks(),
		environment: outer,
	}

	if outcome := runner.executeStatement(program.Statements[0]); outcome.err != nil || outcome.flow != statementFlowNext {
		t.Fatalf("execute decision: %#v", outcome)
	}
	if runner.environment != outer {
		t.Fatal("current environment was not restored after block")
	}
	if _, exists := outer.resolve("local", "local"); exists {
		t.Fatal("block-local variable escaped into the outer environment")
	}
}

func TestInterpreterAllowsSameLocalNameInIndependentBlocks(t *testing.T) {
	host := newMemoryExecutionHost()
	result := Run(context.Background(), strings.Join([]string{
		"se verdadeiro:",
		"    var local = 1",
		"    escreva local",
		"se verdadeiro:",
		"    var local = 2",
		"    escreva local",
	}, "\n"), host.callbacks())
	requireSuccessfulExecution(t, result)
	if got := host.output(); got != "1\n2\n" {
		t.Fatalf("sibling block output = %q", got)
	}
}

func TestInterpreterUsesVariableInitializedByEveryDecisionBranch(t *testing.T) {
	for _, input := range []string{"verdadeiro", "falso"} {
		t.Run(input, func(t *testing.T) {
			host := &readExecutionHost{inputs: []string{input}}
			result := Run(context.Background(), strings.Join([]string{
				"var condicao: logico",
				"leia condicao",
				"var valor: numero",
				"se condicao:",
				"    valor = 10",
				"senao:",
				"    valor = 20",
				"escreva valor",
			}, "\n"), host.callbacks())
			requireSuccessfulExecution(t, result)
			want := "10\n"
			if input == "falso" {
				want = "20\n"
			}
			if got := host.output(); got != want {
				t.Fatalf("output = %q, want %q", got, want)
			}
		})
	}
}

func TestInterpreterStopsOnErrorInSelectedDecisionPath(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{
			name: "condition",
			source: strings.Join([]string{
				`escreva "antes"`,
				"se 1 / 0 == 0:",
				`    escreva "ramo"`,
				`escreva "depois"`,
			}, "\n"),
		},
		{
			name: "selected block",
			source: strings.Join([]string{
				`escreva "antes"`,
				"se verdadeiro:",
				"    escreva 1 / 0",
				`escreva "depois"`,
			}, "\n"),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			host := newMemoryExecutionHost()
			result := Run(context.Background(), test.source, host.callbacks())
			requireRuntimeDiagnosticContaining(t, result, "dividir um número por zero")
			if got := host.output(); got != "antes\n" {
				t.Fatalf("output before/after failure = %q", got)
			}
		})
	}
}

func TestInterpreterDecisionEventsFollowEvaluationOrder(t *testing.T) {
	host := newMemoryExecutionHost()
	result := Run(context.Background(), strings.Join([]string{
		"se falso:",
		`    escreva "se"`,
		"senao se 1 < 2:",
		`    escreva "senao se"`,
		"senao:",
		`    escreva "senao"`,
	}, "\n"), host.callbacks())
	requireSuccessfulExecution(t, result)

	wantCategories := []EventCategory{
		EventExecutionStarted,
		EventDecisionCondition,
		EventBinaryOperation,
		EventDecisionCondition,
		EventDecisionBranch,
		EventOutput,
		EventExecutionFinished,
	}
	if got := eventCategories(host.events); !reflect.DeepEqual(got, wantCategories) {
		t.Fatalf("decision event order = %#v, want %#v", got, wantCategories)
	}
	conditions := eventsOfCategory(host.events, EventDecisionCondition)
	if conditions[0].Condition == nil || conditions[0].Condition.Branch != DecisionBranchIf ||
		conditions[0].Condition.Result || conditions[0].Condition.ElseIfIndex != 0 {
		t.Fatalf("if condition event = %#v", conditions[0])
	}
	if conditions[1].Condition == nil || conditions[1].Condition.Branch != DecisionBranchElseIf ||
		!conditions[1].Condition.Result || conditions[1].Condition.ElseIfIndex != 1 {
		t.Fatalf("else-if condition event = %#v", conditions[1])
	}
	selection := eventsOfCategory(host.events, EventDecisionBranch)
	if len(selection) != 1 || selection[0].Decision == nil ||
		selection[0].Decision.Branch != DecisionBranchElseIf || selection[0].Decision.ElseIfIndex != 1 ||
		selection[0].Decision.DecisionPosition != (SourcePosition{Line: 1, Column: 1}) {
		t.Fatalf("decision selection event = %#v", selection)
	}
}

func TestInterpreterDecisionEventsRepresentElseAndNoSelection(t *testing.T) {
	tests := []struct {
		name   string
		source string
		branch DecisionBranch
	}{
		{
			name: "else",
			source: strings.Join([]string{
				"se falso:",
				`    escreva "se"`,
				"senao:",
				`    escreva "senao"`,
			}, "\n"),
			branch: DecisionBranchElse,
		},
		{
			name: "none",
			source: strings.Join([]string{
				"se falso:",
				`    escreva "se"`,
			}, "\n"),
			branch: DecisionBranchNone,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			host := newMemoryExecutionHost()
			result := Run(context.Background(), test.source, host.callbacks())
			requireSuccessfulExecution(t, result)
			conditions := eventsOfCategory(host.events, EventDecisionCondition)
			selections := eventsOfCategory(host.events, EventDecisionBranch)
			if len(conditions) != 1 || len(selections) != 1 || selections[0].Decision == nil ||
				selections[0].Decision.Branch != test.branch {
				t.Fatalf("condition/selection events = %#v", host.events)
			}
		})
	}
}

func TestInterpreterDecisionBranchEventsUseKeywordPositions(t *testing.T) {
	tests := []struct {
		name     string
		source   string
		branch   DecisionBranch
		position SourcePosition
	}{
		{
			name:     "se",
			source:   "se verdadeiro:\n    escreva 1",
			branch:   DecisionBranchIf,
			position: SourcePosition{Line: 1, Column: 1},
		},
		{
			name: "senao se",
			source: strings.Join([]string{
				"se falso:",
				"    escreva 1",
				"senao se verdadeiro:",
				"    escreva 2",
			}, "\n"),
			branch:   DecisionBranchElseIf,
			position: SourcePosition{Line: 3, Column: 1},
		},
		{
			name: "senao depois de linhas ignoradas",
			source: strings.Join([]string{
				"se falso:",
				"    escreva 1",
				"",
				"# comentário antes da alternativa",
				"senao:",
				"    escreva 2",
			}, "\n"),
			branch:   DecisionBranchElse,
			position: SourcePosition{Line: 5, Column: 1},
		},
		{
			name:     "nenhum ramo usa a posicao do se",
			source:   "se falso:\n    escreva 1",
			branch:   DecisionBranchNone,
			position: SourcePosition{Line: 1, Column: 1},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			host := newMemoryExecutionHost()
			result := Run(context.Background(), test.source, host.callbacks())
			requireSuccessfulExecution(t, result)
			selections := eventsOfCategory(host.events, EventDecisionBranch)
			if len(selections) != 1 || selections[0].Decision == nil ||
				selections[0].Decision.Branch != test.branch || selections[0].Position != test.position {
				t.Fatalf("decision branch event = %#v, want branch %q at %#v", selections, test.branch, test.position)
			}
		})
	}
}

func TestInterpreterNestedDecisionBranchEventsUseKeywordPositions(t *testing.T) {
	source := strings.Join([]string{
		"se verdadeiro:",
		"    se falso:",
		"        escreva 1",
		"    # comentário antes da alternativa interna",
		"",
		"    senao:",
		"        escreva 2",
	}, "\n")
	host := newMemoryExecutionHost()
	result := Run(context.Background(), source, host.callbacks())
	requireSuccessfulExecution(t, result)

	selections := eventsOfCategory(host.events, EventDecisionBranch)
	if len(selections) != 2 ||
		selections[0].Decision == nil || selections[0].Decision.Branch != DecisionBranchIf ||
		selections[0].Position != (SourcePosition{Line: 1, Column: 1}) ||
		selections[1].Decision == nil || selections[1].Decision.Branch != DecisionBranchElse ||
		selections[1].Position != (SourcePosition{Line: 6, Column: 5}) {
		t.Fatalf("nested decision selections = %#v", selections)
	}
}

func TestInterpreterReadsAndInterpolatesInsideNestedDecisions(t *testing.T) {
	host := &readExecutionHost{inputs: []string{"Ana"}}
	result := Run(context.Background(), strings.Join([]string{
		`var nome = "antes"`,
		"se verdadeiro:",
		"    se verdadeiro:",
		"        leia nome",
		`        escreva "Olá, $nome"`,
		"escreva nome",
	}, "\n"), host.callbacks())

	requireSuccessfulExecution(t, result)
	if host.readCalls != 1 || host.output() != "Olá, Ana\nAna\n" {
		t.Fatalf("nested read effects: reads=%d output=%q", host.readCalls, host.output())
	}
}

func TestInterpreterKeepsCompletedOuterUpdateAfterSelectedBlockFailure(t *testing.T) {
	program := parseAndAnalyzeForExecution(t, strings.Join([]string{
		"var valor = 1",
		"se verdadeiro:",
		"    leia valor",
		"    escreva 1 / 0",
	}, "\n"))
	host := &readExecutionHost{inputs: []string{"9"}}
	root := NewEnvironment(nil)
	runner := &interpreter{
		ctx:         context.Background(),
		host:        host.callbacks(),
		environment: root,
	}

	outcome := runner.executeStatements(program.Statements)
	var runtime *runtimeFailure
	if !errors.As(outcome.err, &runtime) || !strings.Contains(runtime.diagnostic.Message, "dividir um número por zero") {
		t.Fatalf("selected block outcome = %#v", outcome)
	}
	variable, exists := root.resolve("valor", "valor")
	if !exists || !variable.Initialized || variable.Value.Number != 9 || runner.environment != root {
		t.Fatalf("outer state after failure: variable=%#v exists=%v environment=%p root=%p", variable, exists, runner.environment, root)
	}
	if len(eventsOfCategory(host.events, EventReadCompleted)) != 1 {
		t.Fatalf("completed read events = %#v", host.events)
	}
}

func TestInterpreterEventCancellationPreservesIndependentCause(t *testing.T) {
	tests := []struct {
		category  EventCategory
		wantReads int
	}{
		{category: EventDecisionCondition},
		{category: EventDecisionBranch},
		{category: EventReadRequested},
		{category: EventReadCompleted, wantReads: 1},
	}

	for _, test := range tests {
		t.Run(string(test.category), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cause := errors.New("falha independente do evento")
			readCalls := 0
			writeCalls := 0
			afterFailure := 0
			failed := false
			result := Run(ctx, strings.Join([]string{
				"var valor = 1",
				"se verdadeiro:",
				"    leia valor",
				"escreva valor",
			}, "\n"), Host{
				Read: func(context.Context, InputRequest) (string, error) {
					readCalls++
					return "9", nil
				},
				Write: func(context.Context, string) error {
					writeCalls++
					return nil
				},
				Emit: func(_ context.Context, event Event) error {
					if failed {
						afterFailure++
					}
					if event.Category == test.category {
						failed = true
						cancel()
						return cause
					}
					return nil
				},
			})

			var hostError *HostError
			if !result.Cancelled || !errors.Is(result.Err, context.Canceled) || !errors.Is(result.Err, cause) ||
				!errors.As(result.Err, &hostError) || hostError.Operation != "emitir evento" {
				t.Fatalf("combined cancellation result = %#v, HostError=%#v", result, hostError)
			}
			if readCalls != test.wantReads || writeCalls != 0 || afterFailure != 0 {
				t.Fatalf("effects after failed event: reads=%d writes=%d later callbacks=%d", readCalls, writeCalls, afterFailure)
			}
		})
	}
}

func TestInterpreterDecisionEventFailureStopsBeforeBranchEffect(t *testing.T) {
	cause := errors.New("evento de decisão indisponível")
	for _, failedCategory := range []EventCategory{EventDecisionCondition, EventDecisionBranch} {
		t.Run(string(failedCategory), func(t *testing.T) {
			var events []Event
			writeCalls := 0
			result := Run(context.Background(), "se verdadeiro:\n    escreva 1", Host{
				Write: func(context.Context, string) error {
					writeCalls++
					return nil
				},
				Emit: func(_ context.Context, event Event) error {
					events = append(events, event)
					if event.Category == failedCategory {
						return cause
					}
					return nil
				},
			})
			if !errors.Is(result.Err, cause) || result.Cancelled || writeCalls != 0 {
				t.Fatalf("event failure result=%#v writes=%d events=%#v", result, writeCalls, events)
			}
			if len(eventsOfCategory(events, EventOutput)) != 0 || len(eventsOfCategory(events, EventExecutionFinished)) != 0 {
				t.Fatalf("effects after decision event failure: %#v", events)
			}
		})
	}
}

func TestInterpreterDecisionEventCancellationStopsBeforeBranchEffect(t *testing.T) {
	for _, cancelledCategory := range []EventCategory{EventDecisionCondition, EventDecisionBranch} {
		t.Run(string(cancelledCategory), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			var events []Event
			writeCalls := 0
			result := Run(ctx, "se verdadeiro:\n    escreva 1", Host{
				Write: func(context.Context, string) error {
					writeCalls++
					return nil
				},
				Emit: func(_ context.Context, event Event) error {
					events = append(events, event)
					if event.Category == cancelledCategory {
						cancel()
					}
					return nil
				},
			})
			if !result.Cancelled || !errors.Is(result.Err, context.Canceled) || writeCalls != 0 {
				t.Fatalf("decision cancellation result=%#v writes=%d", result, writeCalls)
			}
			if len(eventsOfCategory(events, EventCancelled)) != 1 || len(eventsOfCategory(events, EventOutput)) != 0 {
				t.Fatalf("events after decision cancellation = %#v", events)
			}
		})
	}
}

func TestInterpreterExecutesDecisionsWithoutEventCallback(t *testing.T) {
	var output string
	result := Run(context.Background(), "se verdadeiro:\n    escreva 1", Host{
		Write: func(_ context.Context, text string) error {
			output += text
			return nil
		},
	})
	requireSuccessfulExecution(t, result)
	if output != "1\n" {
		t.Fatalf("output without Emit = %q", output)
	}
}

func TestInterpreterRestoresEnvironmentAfterDecisionFailure(t *testing.T) {
	program := parseAndAnalyzeForExecution(t, "se verdadeiro:\n    escreva 1 / 0")
	outer := NewEnvironment(nil)
	runner := &interpreter{
		ctx:         context.Background(),
		host:        newMemoryExecutionHost().callbacks(),
		environment: outer,
	}
	if outcome := runner.executeStatement(program.Statements[0]); outcome.err == nil {
		t.Fatal("division by zero did not fail")
	}
	if runner.environment != outer {
		t.Fatal("current environment was not restored after runtime error")
	}

	ctx, cancel := context.WithCancel(context.Background())
	program = parseAndAnalyzeForExecution(t, "se verdadeiro:\n    escreva 1")
	runner = &interpreter{
		ctx: ctx,
		host: Host{Write: func(context.Context, string) error {
			cancel()
			return nil
		}},
		environment: outer,
	}
	if outcome := runner.executeStatement(program.Statements[0]); outcome.err == nil {
		t.Fatal("cancellation during selected block did not fail")
	}
	if runner.environment != outer {
		t.Fatal("current environment was not restored after cancellation")
	}
}

func TestInterpreterSemanticConditionErrorPreventsDecisionEffects(t *testing.T) {
	writeCalls := 0
	readCalls := 0
	emitCalls := 0
	result := Run(context.Background(), strings.Join([]string{
		"se 1:",
		"    escreva 10",
	}, "\n"), Host{
		Read: func(context.Context, InputRequest) (string, error) {
			readCalls++
			return "", nil
		},
		Write: func(context.Context, string) error {
			writeCalls++
			return nil
		},
		Emit: func(context.Context, Event) error {
			emitCalls++
			return nil
		},
	})
	if len(result.SemanticDiagnostics) == 0 || result.Started || writeCalls != 0 || readCalls != 0 || emitCalls != 0 {
		t.Fatalf("non-logical condition was not blocked: result=%#v callbacks=%d/%d/%d", result, readCalls, writeCalls, emitCalls)
	}
}
