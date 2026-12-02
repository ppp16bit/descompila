package language

import (
	"context"
	"errors"
	"testing"
)

func TestInterpreterNestedReadFailurePreservesUpdateAndUnwindsLoops(t *testing.T) {
	program := parseAndAnalyzeForExecution(t, "var valor = 1\nrepita:\n    var local = falso\n    enquanto verdadeiro:\n        se verdadeiro:\n            leia valor\n            escreva 1 / 0\nenquanto local\nescreva 99")
	root := NewEnvironment(nil)
	host := &readExecutionHost{inputs: []string{"9"}}
	runner := &interpreter{
		ctx:         context.Background(),
		host:        host.callbacks(),
		environment: root,
	}

	outcome := runner.executeStatements(program.Statements)
	var failure *runtimeFailure
	if !errors.As(outcome.err, &failure) || runner.environment != root || len(runner.loops) != 0 {
		t.Fatalf("nested failure outcome=%#v environment=%p root=%p loops=%#v", outcome, runner.environment, root, runner.loops)
	}
	value, exists := root.resolve("valor", "valor")
	if !exists || value.Value.Number != 9 || host.output() != "" || host.readCalls != 1 {
		t.Fatalf("nested effects: value=%#v exists=%v output=%q reads=%d", value, exists, host.output(), host.readCalls)
	}
	if len(eventsOfCategory(host.events, EventLoopExit)) != 0 {
		t.Fatalf("nested error emitted normal loop exit: %#v", host.events)
	}
	if _, exists := root.resolve("local", "local"); exists {
		t.Fatal("repeat local escaped after nested error")
	}
}

func TestInterpreterRepeatConditionCancellationPreservesCauseAndUnwinds(t *testing.T) {
	program := parseAndAnalyzeForExecution(t, "var valor = 0\nrepita:\n    var local = 2\n    valor = 1\nenquanto local > 0\nescreva 99")
	ctx, cancel := context.WithCancel(context.Background())
	cause := errors.New("falha independente na condição final")
	root := NewEnvironment(nil)
	callsAfterFailure := 0
	failed := false
	runner := &interpreter{
		ctx:         ctx,
		environment: root,
		host: Host{Emit: func(_ context.Context, event Event) error {
			if failed {
				callsAfterFailure++
			}
			if event.Category == EventBinaryOperation {
				failed = true
				cancel()
				return cause
			}
			return nil
		}},
	}

	outcome := runner.executeStatements(program.Statements)
	result := runner.finishFailure(ExecutionResult{Started: true}, outcome.err)
	var hostError *HostError
	if !result.Cancelled || !errors.Is(result.Err, context.Canceled) || !errors.Is(result.Err, cause) ||
		!errors.As(result.Err, &hostError) || hostError.Operation != "emitir evento" {
		t.Fatalf("condition cancellation result=%#v HostError=%#v", result, hostError)
	}
	if runner.environment != root || len(runner.loops) != 0 || callsAfterFailure != 0 {
		t.Fatalf("condition cancellation state: environment=%p root=%p loops=%#v later=%d", runner.environment, root, runner.loops, callsAfterFailure)
	}
	value, exists := root.resolve("valor", "valor")
	if !exists || value.Value.Number != 1 {
		t.Fatalf("completed assignment was lost: value=%#v exists=%v", value, exists)
	}
}

func TestInterpreterCombinesReadInterpolationSkippedBranchAndInnerBreak(t *testing.T) {
	host := &readExecutionHost{inputs: []string{"7"}}
	result := Run(context.Background(), "var valor = 0\nrepita:\n    var continuar = falso\n    enquanto verdadeiro:\n        leia valor\n        se valor > 0:\n            pare\n        senao se 1 / 0 == 0:\n            escreva 99\n    escreva \"$valor $continuar\"\nenquanto continuar\nescreva valor", host.callbacks())
	requireSuccessfulExecution(t, result)
	if host.readCalls != 1 || host.output() != "7 falso\n7\n" {
		t.Fatalf("integrated effects: reads=%d output=%q", host.readCalls, host.output())
	}
	exits := eventsOfCategory(host.events, EventLoopExit)
	if len(exits) != 2 || exits[0].LoopExit == nil || exits[0].LoopExit.Loop != LoopKindWhile ||
		exits[0].LoopExit.Reason != LoopExitBreak || exits[1].LoopExit == nil ||
		exits[1].LoopExit.Loop != LoopKindRepeat || exits[1].LoopExit.Reason != LoopExitConditionFalse {
		t.Fatalf("integrated loop exits = %#v", exits)
	}
}
