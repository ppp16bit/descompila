package language

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestInterpreterReadsPrimitiveValues(t *testing.T) {
	host := &readExecutionHost{inputs: []string{"12", "  Ana  ", "verdadeiro"}}
	result := Run(context.Background(), strings.Join([]string{
		"var idade: numero",
		"leia idade",
		"var nome: texto",
		"leia nome",
		"var aprovado: logico",
		"leia aprovado",
		`escreva "Idade: $idade"`,
		"escreva nome",
		"escreva aprovado",
	}, "\n"), host.callbacks())

	requireSuccessfulExecution(t, result)
	if got := host.output(); got != "Idade: 12\n  Ana  \nverdadeiro\n" {
		t.Fatalf("read output = %q", got)
	}
	wantTypes := []TypeName{TypeNumber, TypeText, TypeLogical}
	if len(host.requests) != len(wantTypes) {
		t.Fatalf("request count = %d, want %d", len(host.requests), len(wantTypes))
	}
	for index, wantType := range wantTypes {
		if host.requests[index].Type != wantType {
			t.Fatalf("request %d type = %s, want %s", index, host.requests[index].Type, wantType)
		}
	}
}

func TestInterpreterAcceptsDocumentedInputFormats(t *testing.T) {
	numbers := []struct {
		input, output string
	}{
		{"12", "12\n"},
		{"-12", "-12\n"},
		{"+12", "12\n"},
		{"12.5", "12.5\n"},
		{"-0.5", "-0.5\n"},
		{" \t+12.5 \t", "12.5\n"},
	}
	for _, test := range numbers {
		t.Run("numero "+test.input, func(t *testing.T) {
			host := &readExecutionHost{inputs: []string{test.input}}
			result := Run(context.Background(), "var valor: numero\nleia valor\nescreva valor", host.callbacks())
			requireSuccessfulExecution(t, result)
			if host.output() != test.output {
				t.Fatalf("input %q output = %q, want %q", test.input, host.output(), test.output)
			}
		})
	}

	logicals := []struct {
		input, output string
	}{
		{"verdadeiro", "verdadeiro\n"},
		{" falso ", "falso\n"},
	}
	for _, test := range logicals {
		t.Run("logico "+test.input, func(t *testing.T) {
			host := &readExecutionHost{inputs: []string{test.input}}
			result := Run(context.Background(), "var valor: logico\nleia valor\nescreva valor", host.callbacks())
			requireSuccessfulExecution(t, result)
			if host.output() != test.output {
				t.Fatalf("input %q output = %q, want %q", test.input, host.output(), test.output)
			}
		})
	}
}

func TestInterpreterPreservesTextInputExactly(t *testing.T) {
	for _, input := range []string{"", "  texto com espaços  ", `$nome e ${expressao}`, `"texto"`} {
		t.Run(input, func(t *testing.T) {
			host := &readExecutionHost{inputs: []string{input}}
			result := Run(context.Background(), "var valor: texto\nleia valor\nescreva valor", host.callbacks())
			requireSuccessfulExecution(t, result)
			if host.output() != input+"\n" {
				t.Fatalf("text input %q output = %q", input, host.output())
			}
		})
	}
}

func TestInterpreterReadReplacesInitializedAndInferredValue(t *testing.T) {
	host := &readExecutionHost{inputs: []string{"20"}}
	result := Run(context.Background(), "var valor = 10\nleia valor\nescreva valor", host.callbacks())
	requireSuccessfulExecution(t, result)
	if host.output() != "20\n" {
		t.Fatalf("replacement output = %q", host.output())
	}
	reads := eventsOfCategory(host.events, EventReadCompleted)
	if len(reads) != 1 || reads[0].Read == nil {
		t.Fatalf("completed read events = %#v", reads)
	}
	data := reads[0].Read
	if data.Type != TypeNumber || data.Input != "20" || data.Value.Number != 20 ||
		!data.PreviouslyInitialized || data.PreviousValue == nil || data.PreviousValue.Number != 10 {
		t.Fatalf("completed read data = %#v", data)
	}
}

func TestInterpreterReadEventsDescribeRequestAndResult(t *testing.T) {
	host := &readExecutionHost{inputs: []string{"12.5"}}
	result := Run(context.Background(), "var idade: numero\nleia idade\nescreva idade", host.callbacks())
	requireSuccessfulExecution(t, result)

	wantOrder := []EventCategory{
		EventExecutionStarted,
		EventDeclaration,
		EventReadRequested,
		EventReadCompleted,
		EventOutput,
		EventExecutionFinished,
	}
	if got := eventCategories(host.events); !reflect.DeepEqual(got, wantOrder) {
		t.Fatalf("read event order = %#v, want %#v", got, wantOrder)
	}
	requestEvent := host.events[2]
	if requestEvent.Position != (SourcePosition{Line: 2, Column: 6}) || requestEvent.ReadRequest == nil ||
		requestEvent.ReadRequest.Name != "idade" || requestEvent.ReadRequest.Type != TypeNumber {
		t.Fatalf("read request event = %#v", requestEvent)
	}
	completed := host.events[3]
	if completed.Position != requestEvent.Position || completed.Read == nil ||
		completed.Read.Input != "12.5" || completed.Read.Value.Number != 12.5 ||
		completed.Read.PreviouslyInitialized || completed.Read.PreviousValue != nil {
		t.Fatalf("completed read event = %#v", completed)
	}
	if len(host.requests) != 1 || host.requests[0].Name != "idade" ||
		host.requests[0].Type != TypeNumber || host.requests[0].Position != requestEvent.Position {
		t.Fatalf("InputRequest = %#v", host.requests)
	}
}

func TestInterpreterRejectsInvalidInputFormats(t *testing.T) {
	tests := []struct {
		name, typeName, input, message string
	}{
		{"empty number", "numero", "", "era esperado um número"},
		{"decimal comma", "numero", "12,5", "era esperado um número"},
		{"internal space", "numero", "1 2", "era esperado um número"},
		{"scientific notation", "numero", "1e3", "era esperado um número"},
		{"hexadecimal", "numero", "0x10", "era esperado um número"},
		{"underscore", "numero", "1_000", "era esperado um número"},
		{"missing integer digits", "numero", ".5", "era esperado um número"},
		{"missing decimal digits", "numero", "5.", "era esperado um número"},
		{"NaN", "numero", "NaN", "era esperado um número"},
		{"infinity", "numero", "Inf", "era esperado um número"},
		{"English true", "logico", "true", "verdadeiro"},
		{"numeric logical", "logico", "1", "verdadeiro"},
		{"capitalized logical", "logico", "Verdadeiro", "verdadeiro"},
		{"empty logical", "logico", "", "verdadeiro"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			host := &readExecutionHost{inputs: []string{test.input}}
			result := Run(context.Background(), "var valor: "+test.typeName+"\nleia valor\nescreva 99", host.callbacks())
			requireRuntimeDiagnosticContaining(t, result, test.message)
			if diagnostic := result.RuntimeDiagnostics[0]; diagnostic.Line != 2 || diagnostic.Column != 6 {
				t.Fatalf("invalid input position = %d:%d, want 2:6", diagnostic.Line, diagnostic.Column)
			}
			if host.readCalls != 1 || host.output() != "" || len(eventsOfCategory(host.events, EventReadCompleted)) != 0 {
				t.Fatalf("invalid input effects: host=%#v", host)
			}
		})
	}
}

func TestInterpreterRejectsNumericInputOutsideFloat64(t *testing.T) {
	host := &readExecutionHost{inputs: []string{strings.Repeat("9", 400)}}
	result := Run(context.Background(), "var valor: numero\nleia valor", host.callbacks())
	requireRuntimeDiagnosticContaining(t, result, "fora do intervalo finito")
	if len(eventsOfCategory(host.events, EventReadCompleted)) != 0 {
		t.Fatalf("overflow emitted completed read: %#v", host.events)
	}
}

func TestInterpreterReadResolvesCanonicalUnicodeName(t *testing.T) {
	composed := "média"
	decomposed := "me\u0301dia"
	host := &readExecutionHost{inputs: []string{"15"}}
	result := Run(context.Background(), strings.Join([]string{
		"var " + composed + ": numero",
		"leia " + decomposed,
		"escreva " + composed,
	}, "\n"), host.callbacks())
	requireSuccessfulExecution(t, result)
	if host.output() != "15\n" || len(host.requests) != 1 ||
		host.requests[0].Name != composed || host.requests[0].CanonicalName != composed {
		t.Fatalf("Unicode read: output=%q requests=%#v", host.output(), host.requests)
	}
}

func TestInterpreterReadRequiresCallbackAndPreservesExternalErrors(t *testing.T) {
	t.Run("missing Read", func(t *testing.T) {
		host := newMemoryExecutionHost()
		result := Run(context.Background(), "var valor: numero\nleia valor", host.callbacks())
		if !errors.Is(result.Err, ErrReadCallbackMissing) || result.Cancelled {
			t.Fatalf("missing Read result = %#v", result)
		}
		var hostError *HostError
		if !errors.As(result.Err, &hostError) || hostError.Operation != readOperation ||
			hostError.Position != (SourcePosition{Line: 2, Column: 6}) {
			t.Fatalf("missing Read HostError = %#v", hostError)
		}
	})

	t.Run("Read error", func(t *testing.T) {
		cause := errors.New("entrada indisponível")
		readCalls := 0
		result := Run(context.Background(), "var valor: numero\nleia valor", Host{
			Read: func(context.Context, InputRequest) (string, error) {
				readCalls++
				return "", cause
			},
		})
		if !errors.Is(result.Err, cause) || result.Cancelled || readCalls != 1 {
			t.Fatalf("Read error result = %#v calls=%d", result, readCalls)
		}
		var hostError *HostError
		if !errors.As(result.Err, &hostError) || hostError.Operation != readOperation {
			t.Fatalf("Read HostError = %#v", hostError)
		}
	})
}

func TestInterpreterReadCancellation(t *testing.T) {
	t.Run("before execution", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		readCalls := 0
		result := Run(ctx, "var valor: numero\nleia valor", Host{
			Read: func(context.Context, InputRequest) (string, error) {
				readCalls++
				return "12", nil
			},
		})
		if !result.Cancelled || !errors.Is(result.Err, context.Canceled) || readCalls != 0 {
			t.Fatalf("pre-cancelled Read result=%#v calls=%d", result, readCalls)
		}
	})

	t.Run("Read cancels and returns nil", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		host := &readExecutionHost{inputs: []string{"12"}}
		callbacks := host.callbacks()
		callbacks.Read = func(_ context.Context, request InputRequest) (string, error) {
			host.readCalls++
			host.requests = append(host.requests, request)
			cancel()
			return "12", nil
		}
		result := Run(ctx, "var valor: numero\nleia valor\nescreva valor", callbacks)
		if !result.Cancelled || !errors.Is(result.Err, context.Canceled) || result.Succeeded() {
			t.Fatalf("Read cancellation result = %#v", result)
		}
		if host.readCalls != 1 || host.output() != "" || len(eventsOfCategory(host.events, EventReadCompleted)) != 0 {
			t.Fatalf("Read cancellation effects = %#v", host)
		}
	})

	t.Run("Read cancels with independent error", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cause := errors.New("falha externa de entrada")
		result := Run(ctx, "var valor: numero\nleia valor", Host{
			Read: func(context.Context, InputRequest) (string, error) {
				cancel()
				return "", cause
			},
		})
		if !result.Cancelled || !errors.Is(result.Err, context.Canceled) || !errors.Is(result.Err, cause) {
			t.Fatalf("combined Read cancellation = %#v", result)
		}
		var hostError *HostError
		if !errors.As(result.Err, &hostError) || hostError.Operation != readOperation {
			t.Fatalf("combined Read HostError = %#v", hostError)
		}
	})
}

func TestInterpreterReadRequestEventCanStopBeforeCallback(t *testing.T) {
	t.Run("event failure", func(t *testing.T) {
		cause := errors.New("eventos indisponíveis")
		readCalls := 0
		emitCalls := 0
		result := Run(context.Background(), "var valor: numero\nleia valor", Host{
			Read: func(context.Context, InputRequest) (string, error) {
				readCalls++
				return "12", nil
			},
			Emit: func(_ context.Context, event Event) error {
				emitCalls++
				if event.Category == EventReadRequested {
					return cause
				}
				return nil
			},
		})
		if !errors.Is(result.Err, cause) || result.Cancelled || readCalls != 0 || emitCalls != 3 {
			t.Fatalf("request event failure result=%#v reads=%d emits=%d", result, readCalls, emitCalls)
		}
	})

	t.Run("event cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		readCalls := 0
		var categories []EventCategory
		result := Run(ctx, "var valor: numero\nleia valor", Host{
			Read: func(context.Context, InputRequest) (string, error) {
				readCalls++
				return "12", nil
			},
			Emit: func(_ context.Context, event Event) error {
				categories = append(categories, event.Category)
				if event.Category == EventReadRequested {
					cancel()
				}
				return nil
			},
		})
		if !result.Cancelled || !errors.Is(result.Err, context.Canceled) || readCalls != 0 {
			t.Fatalf("request event cancellation result=%#v reads=%d", result, readCalls)
		}
		want := []EventCategory{EventExecutionStarted, EventDeclaration, EventReadRequested, EventCancelled}
		if !reflect.DeepEqual(categories, want) {
			t.Fatalf("request cancellation events = %#v, want %#v", categories, want)
		}
	})
}

func TestInterpreterReadPreservesEnvironmentOnFailure(t *testing.T) {
	tests := []struct {
		name    string
		initial *Value
		read    func(context.Context, InputRequest) (string, error)
	}{
		{
			name:    "conversion failure keeps initialized value",
			initial: valuePointerForTest(numberValue(10)),
			read:    func(context.Context, InputRequest) (string, error) { return "inválido", nil },
		},
		{
			name: "conversion failure keeps uninitialized state",
			read: func(context.Context, InputRequest) (string, error) { return "inválido", nil },
		},
		{
			name:    "Read failure keeps initialized value",
			initial: valuePointerForTest(numberValue(10)),
			read:    func(context.Context, InputRequest) (string, error) { return "20", errors.New("falha") },
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			runner := &interpreter{
				ctx:         context.Background(),
				host:        Host{Read: test.read},
				environment: NewEnvironment(nil),
			}
			variable, err := runner.environment.define("valor", "valor", TypeNumber, test.initial)
			if err != nil {
				t.Fatalf("define variable: %v", err)
			}
			statement := &ReadStatement{
				Name:          "valor",
				CanonicalName: "valor",
				NamePosition:  SourcePosition{Line: 1, Column: 6},
				Position:      SourcePosition{Line: 1, Column: 1},
			}
			if err := runner.executeRead(statement); err == nil {
				t.Fatal("invalid Read succeeded")
			}
			wantInitialized := test.initial != nil
			if variable.Initialized != wantInitialized {
				t.Fatalf("Initialized = %v, want %v", variable.Initialized, wantInitialized)
			}
			if wantInitialized && variable.Value.Number != 10 {
				t.Fatalf("value changed after failed Read: %#v", variable.Value)
			}
		})
	}

	t.Run("cancellation keeps initialized value", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		runner := &interpreter{
			ctx: ctx,
			host: Host{Read: func(context.Context, InputRequest) (string, error) {
				cancel()
				return "20", nil
			}},
			environment: NewEnvironment(nil),
		}
		initial := numberValue(10)
		variable, err := runner.environment.define("valor", "valor", TypeNumber, &initial)
		if err != nil {
			t.Fatalf("define variable: %v", err)
		}
		err = runner.executeRead(&ReadStatement{
			Name:          "valor",
			CanonicalName: "valor",
			NamePosition:  SourcePosition{Line: 1, Column: 6},
			Position:      SourcePosition{Line: 1, Column: 1},
		})
		if !errors.Is(err, context.Canceled) || variable.Value.Number != 10 {
			t.Fatalf("cancelled Read error=%v variable=%#v", err, variable)
		}
	})
}

func TestInterpreterReadCompletedEventFailurePreservesUpdate(t *testing.T) {
	cause := errors.New("falha no evento de leitura")
	runner := &interpreter{
		ctx: context.Background(),
		host: Host{
			Read: func(context.Context, InputRequest) (string, error) { return "20", nil },
			Emit: func(_ context.Context, event Event) error {
				if event.Category == EventReadCompleted {
					return cause
				}
				return nil
			},
		},
		environment: NewEnvironment(nil),
	}
	initial := numberValue(10)
	variable, err := runner.environment.define("valor", "valor", TypeNumber, &initial)
	if err != nil {
		t.Fatalf("define variable: %v", err)
	}
	statement := &ReadStatement{
		Name:          "valor",
		CanonicalName: "valor",
		NamePosition:  SourcePosition{Line: 1, Column: 6},
		Position:      SourcePosition{Line: 1, Column: 1},
	}
	err = runner.executeRead(statement)
	if !errors.Is(err, cause) {
		t.Fatalf("completed event error = %v", err)
	}
	if !variable.Initialized || variable.Value.Number != 20 {
		t.Fatalf("completed Read update was reverted: %#v", variable)
	}
}

func TestInterpreterReadStopsFollowingCommandsAndWorksWithoutEmit(t *testing.T) {
	t.Run("failure stops later commands", func(t *testing.T) {
		host := &readExecutionHost{inputs: []string{"inválido", "20"}}
		result := Run(context.Background(), strings.Join([]string{
			"var primeiro: numero",
			"var segundo: numero",
			"leia primeiro",
			"leia segundo",
			"escreva 99",
		}, "\n"), host.callbacks())
		requireRuntimeDiagnosticContaining(t, result, "entrada recebida")
		if host.readCalls != 1 || host.output() != "" {
			t.Fatalf("callbacks after failed Read: reads=%d output=%q", host.readCalls, host.output())
		}
	})

	t.Run("Emit is optional", func(t *testing.T) {
		readCalls := 0
		var output string
		result := Run(context.Background(), "var valor: numero\nleia valor\nescreva valor", Host{
			Read: func(_ context.Context, request InputRequest) (string, error) {
				readCalls++
				if request.Name != "valor" || request.Type != TypeNumber {
					t.Fatalf("request = %#v", request)
				}
				return "12", nil
			},
			Write: func(_ context.Context, text string) error {
				output += text
				return nil
			},
		})
		requireSuccessfulExecution(t, result)
		if readCalls != 1 || output != "12\n" {
			t.Fatalf("Read without Emit: calls=%d output=%q", readCalls, output)
		}
	})

	t.Run("Read does not write a prompt", func(t *testing.T) {
		result := Run(context.Background(), "var valor: texto\nleia valor", Host{
			Read: func(context.Context, InputRequest) (string, error) {
				return "conteúdo", nil
			},
		})
		requireSuccessfulExecution(t, result)
	})
}

func TestInterpreterReadProtectsForIteratorAndHonorsSemanticBlocking(t *testing.T) {
	t.Run("runtime iterator protection", func(t *testing.T) {
		readCalls := 0
		runner := &interpreter{
			ctx: context.Background(),
			host: Host{Read: func(context.Context, InputRequest) (string, error) {
				readCalls++
				return "12", nil
			}},
			environment: NewEnvironment(nil),
		}
		initial := numberValue(1)
		variable, err := runner.environment.define("i", "i", TypeNumber, &initial)
		if err != nil {
			t.Fatalf("define iterator: %v", err)
		}
		variable.ForIterator = true
		err = runner.executeRead(&ReadStatement{
			Name:          "i",
			CanonicalName: "i",
			NamePosition:  SourcePosition{Line: 1, Column: 6},
			Position:      SourcePosition{Line: 1, Column: 1},
		})
		var failure *runtimeFailure
		if !errors.As(err, &failure) || !strings.Contains(failure.diagnostic.Message, "controlado pelo laço para") || readCalls != 0 {
			t.Fatalf("iterator Read error=%v calls=%d", err, readCalls)
		}
		if variable.Value.Number != 1 {
			t.Fatalf("iterator changed: %#v", variable)
		}
	})

	t.Run("semantic error prevents Read", func(t *testing.T) {
		readCalls := 0
		result := Run(context.Background(), "leia ausente", Host{
			Read: func(context.Context, InputRequest) (string, error) {
				readCalls++
				return "12", nil
			},
		})
		if len(result.SemanticDiagnostics) == 0 || result.Started || readCalls != 0 {
			t.Fatalf("semantic blocking result=%#v calls=%d", result, readCalls)
		}
	})
}

type readExecutionHost struct {
	inputs    []string
	requests  []InputRequest
	readCalls int
	writes    []string
	events    []Event
}

func (h *readExecutionHost) callbacks() Host {
	return Host{
		Read: func(_ context.Context, request InputRequest) (string, error) {
			h.requests = append(h.requests, request)
			index := h.readCalls
			h.readCalls++
			if index >= len(h.inputs) {
				return "", errors.New("o teste não forneceu entrada suficiente")
			}
			return h.inputs[index], nil
		},
		Write: func(_ context.Context, text string) error {
			h.writes = append(h.writes, text)
			return nil
		},
		Emit: func(_ context.Context, event Event) error {
			h.events = append(h.events, event)
			return nil
		},
	}
}

func (h *readExecutionHost) output() string {
	return strings.Join(h.writes, "")
}

func valuePointerForTest(value Value) *Value {
	return &value
}
