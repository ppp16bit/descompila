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

func TestEventLimitCombinedWithCallbackErrorAndCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	collector := newExecutionCollector(func(event caminho.Event) (any, error) { return event.Category, nil })
	cause := errors.New("event callback failed independently")
	result := caminho.Run(ctx, "enquanto verdadeiro:\n    var x = 1\n", caminho.Host{
		Emit: func(_ context.Context, event caminho.Event) error {
			err := collector.emit(event)
			if err != nil {
				cancel()
				return errors.Join(err, cause)
			}
			return nil
		},
	})
	var hostError *caminho.HostError
	if !result.Cancelled || !errors.Is(result.Err, context.Canceled) || !errors.Is(result.Err, errEventLimit) || !errors.Is(result.Err, cause) || !errors.As(result.Err, &hostError) || hostError.Operation != "emitir evento" {
		t.Fatalf("lost joined event causes: %+v", result)
	}
	if len(collector.events) != MaxEvents || ClassifyError(result) != ErrorEventLimit {
		t.Fatalf("events=%d error=%+v", len(collector.events), ClassifyError(result))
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
