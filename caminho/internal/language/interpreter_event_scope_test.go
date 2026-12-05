package language

import (
	"reflect"
	"slices"
	"testing"
)

func TestEventsIdentifyBindingsAcrossBlocksAndCalls(t *testing.T) {
	source := `funcao soma(numero: total) como numero:
    total = total + 1
    retorne total
var total = 0
para indice em 1..2:
    var parcela = soma(indice)
    total = total + parcela
escreva total`
	host := newMemoryExecutionHost()
	requireSuccessfulExecution(t, Run(t.Context(), source, host.callbacks()))
	if got := host.output(); got != "5\n" {
		t.Fatalf("output = %q, want 5", got)
	}

	root := host.events[0].ScopePath
	declarations := eventsOfCategory(host.events, EventDeclaration)
	iterations := eventsOfCategory(host.events, EventLoopIteration)
	calls := eventsOfCategory(host.events, EventFunctionCall)
	returns := eventsOfCategory(host.events, EventFunctionReturn)
	assignments := eventsOfCategory(host.events, EventAssignment)
	if len(root) != 1 || root[0] <= 0 || len(declarations) != 3 || len(iterations) != 2 ||
		len(calls) != 2 || len(returns) != 2 || len(assignments) != 4 {
		t.Fatalf("unexpected trace: %+v", host.events)
	}
	if declarations[0].BindingScope != root[0] || declarations[0].CanonicalName != "total" {
		t.Fatalf("root binding: %+v", declarations[0])
	}

	iteratorScope := iterations[0].BindingScope
	if iteratorScope <= 0 || iteratorScope == root[0] {
		t.Fatalf("invalid iterator scope: %d", iteratorScope)
	}
	seen := map[int]bool{root[0]: true, iteratorScope: true}
	for k, call := range calls {
		block := declarations[k+1]
		callee := call.Function.Scope
		if block.BindingScope <= 0 || callee <= 0 || block.BindingScope == callee ||
			seen[block.BindingScope] || seen[callee] {
			t.Fatalf("scopes reused in iteration %d: block=%d, callee=%d", k+1, block.BindingScope, callee)
		}
		seen[block.BindingScope], seen[callee] = true, true
		wantBlock := []int{root[0], iteratorScope, block.BindingScope}
		wantCallee := []int{callee}

		iteration := iterations[k]
		if iteration.BindingScope != iteratorScope || iteration.CanonicalName != "indice" ||
			!slices.Equal(iteration.ScopePath, wantBlock[:2]) {
			t.Fatalf("iterator binding in iteration %d: %+v", k+1, iteration)
		}

		if !slices.Equal(call.ScopePath, wantBlock) || !slices.Equal(block.ScopePath, wantBlock) ||
			call.Function.Arguments[0].CanonicalName != "total" {
			t.Fatalf("caller path or parameter in iteration %d: %+v, %+v", k+1, call, call.Function)
		}
		ret := returns[k]
		local := assignments[k*2]
		global := assignments[k*2+1]
		if ret.Function.Scope != callee || !slices.Equal(ret.ScopePath, wantCallee) ||
			local.BindingScope != callee || !slices.Equal(local.ScopePath, wantCallee) ||
			global.BindingScope != root[0] || !slices.Equal(global.ScopePath, wantBlock) ||
			local.CanonicalName != global.CanonicalName {
			t.Fatalf("wrong scope for return or assignment in iteration %d: %+v, %+v, %+v", k+1, ret, local, global)
		}
	}

	again := newMemoryExecutionHost()
	requireSuccessfulExecution(t, Run(t.Context(), source, again.callbacks()))
	if !reflect.DeepEqual(host.events, again.events) {
		t.Fatal("scope IDs and events differ between identical runs")
	}
}

func TestCollectionEventsPreservePreviousValuesAndIndexedInput(t *testing.T) {
	source := `var vetor[1]: numero = {8}
var grade[1][2]: texto = {{"a", "b"}}
vetor[0] = 0
vetor[0] = 9
leia grade[0][1]
escreva vetor[0], grade[0][1]`
	host := &readExecutionHost{inputs: []string{"novo"}}
	requireSuccessfulExecution(t, Run(t.Context(), source, host.callbacks()))

	writes := eventsOfCategory(host.events, EventElementWrite)
	reads := eventsOfCategory(host.events, EventElementRead)
	requests := eventsOfCategory(host.events, EventReadRequested)
	inputs := eventsOfCategory(host.events, EventReadCompleted)
	if len(writes) != 6 || len(reads) != 2 || len(requests) != 1 || len(inputs) != 1 {
		t.Fatalf("unexpected trace: %+v", host.events)
	}
	for _, write := range writes[:3] {
		if write.Element.PreviousValue != nil {
			t.Fatalf("initialization should have no previous value: %+v", write.Element)
		}
	}
	wantPrevious := []Value{numberValue(8), numberValue(0), textValue("b")}
	for k, write := range writes[3:] {
		if old := write.Element.PreviousValue; old == nil || *old != wantPrevious[k] {
			t.Fatalf("write %d previous value = %v, want %v", k+4, old, wantPrevious[k])
		}
		if write.BindingScope != write.ScopePath[0] {
			t.Fatalf("write %d has invalid scope: %+v", k+4, write)
		}
	}
	if writes[0].Element.Value != numberValue(8) || !slices.Equal(writes[0].Element.Indices, []int64{0}) ||
		reads[1].CanonicalName != "grade" || reads[1].Element.Value != textValue("novo") ||
		!slices.Equal(writes[5].Element.Indices, []int64{0, 1}) ||
		!slices.Equal(requests[0].ReadRequest.Indices, []int64{0, 1}) ||
		!slices.Equal(inputs[0].Read.Indices, []int64{0, 1}) ||
		inputs[0].Read.PreviousValue == nil || *inputs[0].Read.PreviousValue != textValue("b") {
		t.Fatal("indexed input and collection snapshots did not match the program")
	}

	withoutTrace := &readExecutionHost{inputs: []string{"novo"}}
	callbacks := withoutTrace.callbacks()
	callbacks.Emit = nil
	requireSuccessfulExecution(t, Run(t.Context(), source, callbacks))
	if host.output() != "9 novo\n" || withoutTrace.output() != host.output() ||
		host.readCalls != 1 || withoutTrace.readCalls != host.readCalls || len(withoutTrace.events) != 0 {
		t.Fatal("tracing changed input or output")
	}
}

func TestTerminalFailureKeepsInnermostScope(t *testing.T) {
	source := `var v[1]: numero = {10}
se verdadeiro:
    var indice = 1
    escreva v[indice]`
	host := newMemoryExecutionHost()
	result := Run(t.Context(), source, host.callbacks())
	errors := eventsOfCategory(host.events, EventRuntimeError)
	declarations := eventsOfCategory(host.events, EventDeclaration)
	if len(result.RuntimeDiagnostics) != 1 || len(errors) != 1 || len(declarations) != 2 {
		t.Fatalf("unexpected diagnostics or events: %+v, %+v", result, host.events)
	}
	if len(errors[0].ScopePath) != 2 || !slices.Equal(errors[0].ScopePath, declarations[1].ScopePath) {
		t.Fatalf("failure path = %v, want %v", errors[0].ScopePath, declarations[1].ScopePath)
	}
}
