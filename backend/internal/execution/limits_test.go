package execution

import (
	"context"
	"errors"
	"strings"
	"testing"

	caminho "github.com/ppp16bit/descompila/caminho"
)

func TestOutputLimitCombinedWithCallbackErrorAndCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	collector := newExecutionCollector(func(event caminho.Event) (any, error) { return event.Category, nil })
	cause := errors.New("callback failed independently")
	text := strings.Repeat("a", MaxOutputBytes-1)
	result := caminho.Run(ctx, "escreva \""+text+"\"\n", caminho.Host{
		Write: func(_ context.Context, chunk string) error {
			err := collector.write(chunk)
			if err != nil {
				cancel()
				return errors.Join(err, cause)
			}
			return nil
		},
		Emit: func(_ context.Context, event caminho.Event) error { return collector.emit(event) },
	})
	var hostError *caminho.HostError
	if !result.Cancelled || !errors.Is(result.Err, context.Canceled) || !errors.Is(result.Err, errOutputLimit) || !errors.Is(result.Err, cause) || !errors.As(result.Err, &hostError) || hostError.Operation != "produzir saída" {
		t.Fatalf("lost joined callback causes: %+v", result)
	}
	if collector.output.Len() != MaxOutputBytes || ClassifyError(result) != ErrorOutputLimit {
		t.Fatalf("accepted output=%d error=%+v", collector.output.Len(), ClassifyError(result))
	}
}

func TestTraceCountLimitPreservesOutput(t *testing.T) {
	service := NewService(func(event caminho.Event) (any, error) { return event.Category, nil })
	result := service.Execute(t.Context(), "para i em 1..2500:\n    var x = i\nescreva 7", nil)
	if !result.Language.Succeeded() || result.Output != "7\n" || len(result.Events) != MaxEvents || !result.TraceTruncated {
		t.Fatalf("trace cap affected execution: success=%v output=%q events=%d truncated=%v", result.Language.Succeeded(), result.Output, len(result.Events), result.TraceTruncated)
	}
}

func TestTraceStopsAfterFirstOmittedEvent(t *testing.T) {
	collector := newExecutionCollector(func(event caminho.Event) (any, error) { return event.Category, nil })
	for _, event := range []caminho.Event{
		{Category: caminho.EventExecutionStarted},
		{Category: caminho.EventCategory(strings.Repeat("x", MaxSingleEventBytes))},
		{Category: caminho.EventExecutionFinished},
	} {
		if err := collector.emit(event); err != nil {
			t.Fatal(err)
		}
	}
	if len(collector.events) != 1 || !collector.traceTruncated {
		t.Fatalf("events=%v truncated=%v", collector.events, collector.traceTruncated)
	}
}

func TestTraceCumulativeLimitIncludesArrayFraming(t *testing.T) {
	mapped := strings.Repeat("x", MaxSingleEventBytes-3)
	collector := newExecutionCollector(func(caminho.Event) (any, error) { return mapped, nil })
	for range MaxEventBytes / MaxSingleEventBytes {
		if err := collector.emit(caminho.Event{}); err != nil {
			t.Fatal(err)
		}
	}
	if len(collector.events) != MaxEventBytes/MaxSingleEventBytes-1 || !collector.traceTruncated {
		t.Fatalf("expected the comma and brackets to count: events=%d truncated=%v", len(collector.events), collector.traceTruncated)
	}
}

func TestOversizedFunctionArgumentsAreDroppedBeforeMapping(t *testing.T) {
	service := NewService(func(event caminho.Event) (any, error) {
		if event.Category == caminho.EventFunctionCall {
			t.Fatal("oversized repeated argument reached the mapper")
		}
		return event.Category, nil
	})
	large := strings.Repeat("x", MaxSingleEventBytes/2)
	source := "funcao soma(texto: a, texto: b, texto: c) como numero:\n    retorne 3\nvar palavra = \"" + large + "\"\nescreva soma(palavra, palavra, palavra)"
	result := service.Execute(t.Context(), source, nil)
	if !result.Language.Succeeded() || result.Output != "3\n" || !result.TraceTruncated {
		t.Fatalf("output=%q success=%v truncated=%v", result.Output, result.Language.Succeeded(), result.TraceTruncated)
	}
}

func TestIndependentCallbackErrorPreservesAcceptedEffects(t *testing.T) {
	cause := errors.New("transport failed")
	collector := newExecutionCollector(func(event caminho.Event) (any, error) { return event, nil })
	writes := 0
	result := caminho.Run(context.Background(), "escreva 1\nescreva 2\n", caminho.Host{
		Write: func(_ context.Context, chunk string) error {
			writes++
			if err := collector.write(chunk); err != nil {
				return err
			}
			if writes == 2 {
				return cause
			}
			return nil
		},
		Emit: func(_ context.Context, event caminho.Event) error { return collector.emit(event) },
	})
	if result.Cancelled || !errors.Is(result.Err, cause) || ClassifyError(result) != ErrorExecution || collector.output.String() != "1\n2\n" {
		t.Fatalf("result=%+v output=%q", result, collector.output.String())
	}
	outputs := 0
	for _, event := range collector.events {
		if event.(caminho.Event).Category == caminho.EventOutput {
			outputs++
		}
	}
	if outputs != 1 {
		t.Fatalf("accepted output events=%d", outputs)
	}
}

func TestActiveCancellationInInfiniteLoop(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := 0
	result := caminho.Run(ctx, "enquanto verdadeiro:\n    var x = 1\n", caminho.Host{
		Emit: func(_ context.Context, _ caminho.Event) error {
			events++
			if events == 10 {
				cancel()
			}
			return nil
		},
	})
	if !result.Cancelled || !errors.Is(result.Err, context.Canceled) || events < 10 || ClassifyError(result) != ErrorCancelled {
		t.Fatalf("cancellation: events=%d result=%+v", events, result)
	}
}
