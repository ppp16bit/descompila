package execution

import (
	"context"
	"errors"
	"testing"

	caminho "github.com/ppp16bit/descompila/caminho"
)

func TestInputExhaustionPreservesErrorIdentity(t *testing.T) {
	provider := newInputProvider([]string{"10"})
	result := caminho.Run(context.Background(), "var a: numero\nvar b: numero\nleia a\nleia b\n", caminho.Host{
		Read: func(ctx context.Context, _ caminho.InputRequest) (string, error) { return provider.read(ctx) },
	})
	var hostError *caminho.HostError
	if result.Succeeded() || result.Cancelled || !errors.Is(result.Err, errInputExhausted) || !errors.As(result.Err, &hostError) || hostError.Operation != "obter entrada com Read" {
		t.Fatalf("result=%+v hostError=%+v", result, hostError)
	}
	if provider.consumedCount() != 1 || provider.remainingCount() != 0 || ClassifyError(result) != ErrorInputExhausted {
		t.Fatalf("consumed=%d remaining=%d error=%+v", provider.consumedCount(), provider.remainingCount(), ClassifyError(result))
	}
}

func TestInputProviderChecksCancellationBeforeConsumption(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	provider := newInputProvider([]string{"não consumida"})
	_, err := provider.read(ctx)
	if !errors.Is(err, context.Canceled) || provider.consumedCount() != 0 || provider.remainingCount() != 1 {
		t.Fatalf("err=%v consumed=%d remaining=%d", err, provider.consumedCount(), provider.remainingCount())
	}
}
