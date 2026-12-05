package httpapi_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func eventData(t *testing.T, raw json.RawMessage) map[string]any {
	t.Helper()
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if data == nil {
		t.Fatal("event payload is missing")
	}
	for key := range data {
		if key != strings.ToLower(key[:1])+key[1:] {
			t.Fatalf("internal Go field leaked: %s", key)
		}
	}
	return data
}

func TestCollectionChoiceAndFunctionEventContract(t *testing.T) {
	program := `funcao dobro(numero: n) como numero:
    retorne n * 2
var grade[1][2]: numero
grade[0][1] = 3
enquanto verdadeiro:
    escolha grade[0][1]:
        caso 3:
            escreva dobro(3)
            pare`
	status, result := source(t, program, nil)
	if status != 200 || !result.Succeeded || result.Output != "6\n" {
		t.Fatalf("status=%d result=%+v", status, result)
	}
	three := map[string]any{"type": "numero", "value": float64(3)}
	cell := map[string]any{"name": "grade", "indices": []any{float64(0), float64(1)}, "value": three}
	want := map[string]map[string]any{
		"element_write":   cell,
		"element_read":    cell,
		"choice":          {"branch": "caso", "selector": three},
		"function_call":   {"name": "dobro", "arguments": []any{map[string]any{"name": "n", "canonicalName": "n", "value": three}}},
		"function_return": {"name": "dobro", "result": map[string]any{"type": "numero", "value": float64(6)}},
		"loop_break":      {"loop": "enquanto", "loopLine": float64(5), "iteration": float64(1)},
	}
	var functionScope float64
	for _, e := range result.Events {
		expected, ok := want[e.Category]
		if !ok {
			continue
		}
		got := eventData(t, e.Data)
		switch e.Category {
		case "function_call":
			functionScope, _ = got["scope"].(float64)
			if functionScope <= 0 || len(e.ScopePath) < 2 || e.ScopePath[len(e.ScopePath)-1] == int(functionScope) {
				t.Fatalf("function call must keep caller scope and identify the callee: %+v", e)
			}
			expected["scope"] = functionScope
		case "function_return":
			if !reflect.DeepEqual(e.ScopePath, []int{int(functionScope)}) || functionScope <= 0 {
				t.Fatalf("return must retain the isolated callee scope: %+v", e)
			}
			expected["scope"] = functionScope
		}
		if !reflect.DeepEqual(got, expected) {
			t.Fatalf("%s: got %v, want %v", e.Category, got, expected)
		}
		delete(want, e.Category)
	}
	if len(want) != 0 {
		t.Fatalf("missing events: %v", want)
	}
}

func TestCollectionInputRetainsCellAndOldValue(t *testing.T) {
	const program = "var Nótas[1]: numero = {4}\nleia No\u0301tas[0]\nescreva Nótas[0]"
	status, result := sourceInputs(t, program, []string{"7"}, nil)
	if status != 200 || !result.Succeeded || result.Output != "7\n" {
		t.Fatalf("status=%d result=%+v", status, result)
	}
	foundOldValue := false
	for _, e := range result.Events {
		switch e.Category {
		case "read_requested", "read_completed", "element_write":
			data := eventData(t, e.Data)
			if !reflect.DeepEqual(data["indices"], []any{float64(0)}) || e.CanonicalName != "Nótas" || len(e.ScopePath) != 1 || e.BindingScope != e.ScopePath[0] {
				t.Fatalf("missing readable cell/binding identity: scope=%v canonical=%q data=%v", e.ScopePath, e.CanonicalName, data)
			}
			if previous, ok := data["previousValue"].(map[string]any); ok {
				foundOldValue = e.Category == "element_write" && previous["value"] == float64(4)
			}
		}
	}
	if !foundOldValue {
		t.Fatal("the event did not preserve the previous cell value")
	}
}

func TestDescendingForEventContract(t *testing.T) {
	status, result := source(t, "para i em 5..1:\n    escreva i\n", nil)
	if status != 200 || !result.Succeeded || result.Output != "5\n4\n3\n2\n1\n" {
		t.Fatalf("status=%d result=%+v", status, result)
	}
	var values []float64
	var outputs []float64
	var rangeSeen, exitSeen bool
	for _, event := range result.Events {
		switch event.Category {
		case "for_range":
			data := eventData(t, event.Data)
			start := data["start"].(map[string]any)
			end := data["end"].(map[string]any)
			step := data["step"].(map[string]any)
			if data["iterator"] != "i" || data["direction"] != "decrescente" || start["value"] != float64(5) || end["value"] != float64(1) || step["value"] != float64(-1) {
				t.Fatalf("range=%v", data)
			}
			rangeSeen = true
		case "loop_iteration":
			data := eventData(t, event.Data)
			iterator := data["iterator"].(map[string]any)
			if data["loop"] != "para" || iterator["name"] != "i" || data["iteration"] != float64(len(values)+1) {
				t.Fatalf("iteration=%v", data)
			}
			values = append(values, iterator["value"].(map[string]any)["value"].(float64))
		case "output":
			data := eventData(t, event.Data)
			if data["text"] != "5\n" && data["text"] != "4\n" && data["text"] != "3\n" && data["text"] != "2\n" && data["text"] != "1\n" {
				t.Fatalf("output text=%v", data["text"])
			}
			outputs = append(outputs, data["value"].(map[string]any)["value"].(float64))
		case "loop_exit":
			data := eventData(t, event.Data)
			if data["loop"] != "para" || data["reason"] != "intervalo_concluido" || data["iterations"] != float64(5) {
				t.Fatalf("exit=%v", data)
			}
			exitSeen = true
		}
	}
	if !rangeSeen || !exitSeen || len(values) != 5 || len(outputs) != 5 {
		t.Fatalf("events missing: values=%v outputs=%v", values, outputs)
	}
	for i, want := range []float64{5, 4, 3, 2, 1} {
		if values[i] != want || outputs[i] != want {
			t.Fatalf("index %d: iterator=%v output=%v", i, values[i], outputs[i])
		}
	}
}

func TestDecisionAssignmentOperationAndFailureEvents(t *testing.T) {
	status, result := source(t, "var x = 2\nx = 3\nse x > 2:\n    escreva x\n", nil)
	if status != 200 || !result.Succeeded || result.Output != "3\n" {
		t.Fatalf("status=%d result=%+v", status, result)
	}
	found := map[string]bool{}
	for _, event := range result.Events {
		if event.Category != "declaration" && event.Category != "assignment" && event.Category != "binary_operation" && event.Category != "decision_condition" && event.Category != "decision_branch" {
			continue
		}
		data := eventData(t, event.Data)
		switch event.Category {
		case "declaration":
			found["declaration"] = data["name"] == "x" && data["initialized"] == true && data["value"].(map[string]any)["value"] == float64(2)
		case "assignment":
			found["assignment"] = data["name"] == "x" && data["previousValue"].(map[string]any)["value"] == float64(2) && data["value"].(map[string]any)["value"] == float64(3)
		case "binary_operation":
			found["binary_operation"] = data["operator"] == ">" && data["result"].(map[string]any)["value"] == true
		case "decision_condition":
			found["decision_condition"] = data["branch"] == "se" && data["result"] == true
		case "decision_branch":
			found["decision_branch"] = data["branch"] == "se"
		}
	}
	for _, category := range []string{"declaration", "assignment", "binary_operation", "decision_condition", "decision_branch"} {
		if !found[category] {
			t.Fatalf("missing or incorrect %s: %v", category, found)
		}
	}

	status, failure := source(t, "escreva 1 / 0\n", nil)
	if status != 200 || len(failure.RuntimeDiagnostics) != 1 {
		t.Fatalf("status=%d failure=%+v", status, failure)
	}
	for _, event := range failure.Events {
		if event.Category == "runtime_error" {
			data := eventData(t, event.Data)
			if data["message"] != failure.RuntimeDiagnostics[0].Message || len(data) != 1 {
				t.Fatalf("failure=%v", data)
			}
			return
		}
	}
	t.Fatal("missing runtime_error event")
}
