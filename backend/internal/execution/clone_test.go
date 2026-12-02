package execution

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	caminho "github.com/ppp16bit/descompila/caminho"
)

func TestCloneResultPreservesNilEmptyAndErrorIdentity(t *testing.T) {
	if value, err := CloneResult(nil); value != nil || err != nil {
		t.Fatal(value, err)
	}
	for _, events := range [][]any{nil, {}} {
		source := Result{Events: events, Language: caminho.ExecutionResult{RuntimeDiagnostics: []caminho.Diagnostic{}}}
		cloned, err := CloneResult(&source)
		if err != nil || !reflect.DeepEqual(source, *cloned) {
			t.Fatal("nil/empty contract changed", err)
		}
	}
	cause := &caminho.HostError{Operation: "read", Err: context.Canceled}
	source := Result{Language: caminho.ExecutionResult{Err: cause, Cancelled: true}}
	cloned, err := CloneResult(&source)
	var host *caminho.HostError
	if err != nil || cloned.Language.Err != cause || !errors.Is(cloned.Language.Err, context.Canceled) || !errors.As(cloned.Language.Err, &host) || host != cause {
		t.Fatal("error identity changed")
	}
}

func TestCloneEventValuesPreserveTypesAndDetachCollections(t *testing.T) {
	values := []any{nil, true, "text", float64(1), float32(2), int(3), int8(4), int16(5), int32(6), int64(7), uint(8), uint8(9), uint16(10), uint32(11), uint64(12), json.Number("13"), caminho.EventOutput, struct{}{},
		[]any(nil), []any{}, map[string]any(nil), map[string]any{}, []string(nil), []string{}, []byte(nil), []byte{}, json.RawMessage(nil), json.RawMessage(`{"ok":true}`), map[string]string(nil), map[string]string{"key": "value"}}
	for _, source := range values {
		cloned, err := CloneEventValue(source)
		if err != nil || !reflect.DeepEqual(source, cloned) {
			t.Fatalf("%T changed: %+v %v", source, cloned, err)
		}
	}
	source := map[string]any{"rows": []any{map[string]any{"names": []string{"a"}, "bytes": []byte{1}, "raw": json.RawMessage(`[]`), "map": map[string]string{"x": "original"}}}}
	cloned, err := CloneEventValue(source)
	if err != nil {
		t.Fatal(err)
	}
	row := cloned.(map[string]any)["rows"].([]any)[0].(map[string]any)
	row["names"].([]string)[0] = "changed"
	row["bytes"].([]byte)[0] = 9
	row["raw"].(json.RawMessage)[0] = 'x'
	row["map"].(map[string]string)["x"] = "changed"
	original := source["rows"].([]any)[0].(map[string]any)
	if original["names"].([]string)[0] != "a" || original["bytes"].([]byte)[0] != 1 || string(original["raw"].(json.RawMessage)) != "[]" || original["map"].(map[string]string)["x"] != "original" {
		t.Fatal("nested data shared")
	}
}

func TestCloneRejectsUnsupportedAndCyclicEventsWithoutSharing(t *testing.T) {
	pointer := &struct{ Values []string }{[]string{"mutable"}}
	source := Result{Output: "partial\n", Events: []any{"safe", pointer, "later"}, Language: caminho.ExecutionResult{RuntimeDiagnostics: []caminho.Diagnostic{{Message: "original"}}}}
	cloned, err := CloneResult(&source)
	if !errors.Is(err, errEventCopy) || cloned.Output != "partial\n" || !reflect.DeepEqual(cloned.Events, []any{"safe"}) {
		t.Fatal("unsupported data shared or partial result lost", err)
	}
	cloned.Language.RuntimeDiagnostics[0].Message = "changed"
	if source.Language.RuntimeDiagnostics[0].Message != "original" {
		t.Fatal("error path shared diagnostics")
	}
	cycle := map[string]any{}
	cycle["self"] = cycle
	if _, err := CloneEventValue(cycle); !errors.Is(err, errEventCopy) {
		t.Fatal("cyclic event not rejected", err)
	}
}

func TestCloneDetachesRuntimeGuidance(t *testing.T) {
	source := Result{Language: caminho.ExecutionResult{RuntimeDiagnostics: []caminho.Diagnostic{{
		Message: "Falha", Hint: &caminho.DiagnosticHint{Code: "division_by_zero", Message: "Revise a divisão"},
	}}}}
	copy, err := CloneResult(&source)
	if err != nil || copy.Language.RuntimeDiagnostics[0].Hint == source.Language.RuntimeDiagnostics[0].Hint {
		t.Fatalf("runtime guidance was shared: %v", err)
	}
	copy.Language.RuntimeDiagnostics[0].Hint.Message = "alterado"
	if source.Language.RuntimeDiagnostics[0].Hint.Message != "Revise a divisão" {
		t.Fatal("runtime guidance was mutated")
	}
}

func TestCloneDetachesDecisionObservations(t *testing.T) {
	source := Result{Decisions: []DecisionObservation{{Line: 3, Column: 1, Result: true}}}
	copy, err := CloneResult(&source)
	if err != nil {
		t.Fatal(err)
	}
	copy.Decisions[0].Result = false
	if !source.Decisions[0].Result {
		t.Fatal("decision observations were shared")
	}
}
