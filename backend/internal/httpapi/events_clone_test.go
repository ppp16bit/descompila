package httpapi

import (
	"context"
	"encoding/json"
	"reflect"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/ppp16bit/descompila/backend/internal/execution"
	"github.com/ppp16bit/descompila/backend/internal/rooms"
	caminho "github.com/ppp16bit/descompila/caminho"
)

func cloneEventFixture() []any {
	number := valueDTO{Type: caminho.TypeNumber, Value: float64(5)}
	previous := valueDTO{Type: caminho.TypeNumber, Value: float64(4)}
	return []any{
		eventDTO{Category: caminho.EventExecutionStarted, Position: positionDTO{1, 1}},
		eventDTO{Category: caminho.EventDeclaration, Data: declarationData{Name: "valor", Value: &number, Initialized: true}},
		eventDTO{Category: caminho.EventAssignment, Data: assignmentData{Name: "valor", PreviousValue: &previous, Value: number}},
		eventDTO{Category: caminho.EventReadRequested, ScopePath: []int{1, 2}, BindingScope: 1, Data: readRequestData{Name: "valor", Type: "numero", Indices: []int64{1}}},
		eventDTO{Category: caminho.EventReadCompleted, Data: readData{Name: "valor", Value: number, Indices: []int64{1}}},
		eventDTO{Category: caminho.EventDecisionCondition, Data: decisionConditionData{Branch: caminho.DecisionBranchIf, Result: true}},
		eventDTO{Category: caminho.EventDecisionBranch, Data: decisionBranchData{Branch: caminho.DecisionBranchIf}},
		eventDTO{Category: caminho.EventForRange, Data: forRangeData{Iterator: "i", Start: number, End: previous, Step: valueDTO{Type: caminho.TypeNumber, Value: float64(-1)}, Direction: caminho.ForDirectionDecreasing}},
		eventDTO{Category: caminho.EventLoopCondition, Data: loopConditionData{Loop: caminho.LoopKindWhile, Evaluation: 1, Result: true}},
		eventDTO{Category: caminho.EventLoopIteration, Data: loopIterationData{Loop: caminho.LoopKindFor, Iteration: 1, Iterator: &iteratorData{Name: "i", Value: number}}},
		eventDTO{Category: caminho.EventLoopBreak, Data: loopBreakData{Loop: caminho.LoopKindFor, Iteration: 1}},
		eventDTO{Category: caminho.EventLoopExit, Data: loopExitData{Loop: caminho.LoopKindFor, Reason: caminho.LoopExitBreak, Iterations: 1}},
		eventDTO{Category: caminho.EventBinaryOperation, Data: operationData{Operator: "+", Operands: []valueDTO{number, previous}, Result: valueDTO{Type: caminho.TypeNumber, Value: float64(9)}}},
		eventDTO{Category: caminho.EventShortCircuit, Data: shortCircuitData{Operator: "ou", Left: valueDTO{Type: caminho.TypeLogical, Value: true}, Result: valueDTO{Type: caminho.TypeLogical, Value: true}}},
		eventDTO{Category: caminho.EventOutput, Data: outputData{Value: valueDTO{Type: caminho.TypeText, Value: " á\n"}}},
		eventDTO{Category: caminho.EventRuntimeError, Data: failureData{Message: "falha"}},
		eventDTO{Category: "future_event", Position: positionDTO{9, 2}},
		eventDTO{Category: caminho.EventDeclaration, Data: declarationData{Name: "grade", Dimensions: []int64{2, 3}}},
		eventDTO{Category: caminho.EventElementWrite, Data: elementData{Name: "grade", Indices: []int64{1, 2}, Value: number, PreviousValue: &previous}},
		eventDTO{Category: caminho.EventFunctionCall, Data: functionData{Name: "dobro", Arguments: []argumentData{{Name: "n", Value: number}}}},
		eventDTO{Category: caminho.EventFunctionReturn, Data: functionData{Name: "dobro", Result: &number}},
		eventDTO{Category: caminho.EventChoice, Data: choiceData{Selector: number, Branch: "caso"}},
	}
}

func mutateProjectedEvents(events []any) {
	declaration := events[1].(eventDTO).Data.(declarationData)
	declaration.Value.Value = float64(999)
	assignment := events[2].(eventDTO).Data.(assignmentData)
	assignment.PreviousValue.Value = "changed"
	events[3].(eventDTO).ScopePath[1] = 99
	events[3].(eventDTO).Data.(readRequestData).Indices[0] = 99
	events[4].(eventDTO).Data.(readData).Indices[0] = 99
	iteration := events[9].(eventDTO).Data.(loopIterationData)
	iteration.Iterator.Name = "changed"
	iteration.Iterator.Value.Value = "changed"
	operation := events[12].(eventDTO).Data.(operationData)
	operation.Operands[0].Value = "changed"
	operation.Operands[1] = valueDTO{}
	events[17].(eventDTO).Data.(declarationData).Dimensions[0] = 99
	events[18].(eventDTO).Data.(elementData).Indices[0] = 99
	events[18].(eventDTO).Data.(elementData).PreviousValue.Value = "changed"
	events[19].(eventDTO).Data.(functionData).Arguments[0].Value.Value = "changed"
	events[20].(eventDTO).Data.(functionData).Result.Value = "changed"
	events[0] = eventDTO{Category: "changed"}
}

func TestProjectedEventsCloneAllPayloadsAndPreserveJSON(t *testing.T) {
	producer := execution.Result{Events: cloneEventFixture()}
	cloned, err := execution.CloneResult(&producer)
	if err != nil {
		t.Fatal(err)
	}
	// JSON is only a contract assertion, never the cloning mechanism.
	before, err := json.Marshal(producer.Events)
	if err != nil {
		t.Fatal(err)
	}
	after, err := json.Marshal(cloned.Events)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) || !reflect.DeepEqual(producer, *cloned) {
		t.Fatal("event types/order/JSON changed")
	}
	mutateProjectedEvents(cloned.Events)
	if !reflect.DeepEqual(producer.Events, cloneEventFixture()) {
		t.Fatal("projected pointers/operand slices shared")
	}
	second, err := execution.CloneResult(&producer)
	if err != nil {
		t.Fatal(err)
	}
	mutateProjectedEvents(producer.Events)
	if !reflect.DeepEqual(second.Events, cloneEventFixture()) {
		t.Fatal("producer retained projected references")
	}
}

func TestRoomOwnsProjectedResultAndConcurrentQueries(t *testing.T) {
	m := rooms.NewManager()
	defer m.Shutdown(context.Background())
	r, err := m.Create()
	if err != nil {
		t.Fatal(err)
	}
	p, err := m.Join(r.AccessCode, "Ana")
	if err != nil {
		t.Fatal(err)
	}
	producer := execution.Result{Events: cloneEventFixture()}
	status, err := m.StartExecution(r.RoomID, p.ResumeToken, "", 0, func(context.Context, string, []string) execution.Result { return producer })
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		workspace, err := m.GetWorkspace(r.RoomID, p.ResumeToken, p.UserID)
		if err != nil {
			t.Fatal(err)
		}
		if workspace.Execution != nil && workspace.Execution.State == "finished" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("publication timeout")
		}
		runtime.Gosched()
	}
	mutateProjectedEvents(producer.Events)
	var wg sync.WaitGroup
	start := make(chan struct{})
	failures := make(chan error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for j := 0; j < 50; j++ {
				value, err := m.GetExecution(r.RoomID, p.ResumeToken, status.ID)
				if err != nil {
					failures <- err
					return
				}
				if !reflect.DeepEqual(value.Result.Events, cloneEventFixture()) {
					t.Error("HTTP event DTOs not independent")
					return
				}
				mutateProjectedEvents(value.Result.Events)
			}
		}()
	}
	close(start)
	wg.Wait()
	close(failures)
	for err := range failures {
		t.Error(err)
	}
	value, err := m.GetExecution(r.RoomID, p.ResumeToken, status.ID)
	if err != nil || !reflect.DeepEqual(value.Result.Events, cloneEventFixture()) {
		t.Fatal("stored projection changed", err)
	}
}

func TestProjectedCloneHandlesNestedExtensionDataAndNilPointers(t *testing.T) {
	value := eventDTO{Category: "extension", Data: map[string]any{"values": []any{map[string]any{"text": []string{"", "Unicode 😀"}}}}}
	cloned, err := value.CloneExecutionEvent()
	if err != nil {
		t.Fatal(err)
	}
	cloned.(eventDTO).Data.(map[string]any)["values"].([]any)[0].(map[string]any)["text"].([]string)[0] = "changed"
	if value.Data.(map[string]any)["values"].([]any)[0].(map[string]any)["text"].([]string)[0] != "" {
		t.Fatal("nested extension shared")
	}
	for _, data := range []any{declarationData{}, assignmentData{}, loopIterationData{}, operationData{}, operationData{Operands: []valueDTO{}}} {
		event := eventDTO{Category: "nil_case", Data: data}
		cloned, err := event.CloneExecutionEvent()
		if err != nil || !reflect.DeepEqual(event, cloned) {
			t.Fatalf("nil/empty fields changed: %+v %v", cloned, err)
		}
	}
}

func TestSharedExecutionCopiesRealOperationAssignmentAndLoopEvents(t *testing.T) {
	m, h, r, p, _ := roomHTTP(t, nil)
	source := "var valor = 0\npara i em 2..1:\n    valor = valor + i\n    se i == 1:\n        escreva valor"
	roomCode(t, m, r, p, source)
	path := "/api/rooms/" + r.RoomID + "/executions"
	response := roomCall(h, "POST", path, p.ResumeToken, roomBody(map[string]any{"expectedSource": source, "inputsRevision": 0}))
	if response.Code != 202 {
		t.Fatal(response.Code, response.Body.String())
	}
	completed := completedRoomHTTP(t, h, response.Header().Get("Location"), p.ResumeToken)
	if !completed.Result.Succeeded || completed.Result.Output != "3\n" {
		t.Fatalf("language execution changed: %+v", completed.Result)
	}
	first, err := m.GetExecution(r.RoomID, p.ResumeToken, completed.Status.ID)
	if err != nil {
		t.Fatal(err)
	}
	before, err := json.Marshal(first.Result.Events)
	if err != nil {
		t.Fatal(err)
	}
	mutations := 0
	for _, item := range first.Result.Events {
		switch data := item.(eventDTO).Data.(type) {
		case declarationData:
			if data.Value != nil {
				data.Value.Value = "changed"
				mutations++
			}
		case assignmentData:
			if data.PreviousValue != nil {
				data.PreviousValue.Value = "changed"
				mutations++
			}
		case loopIterationData:
			if data.Iterator != nil {
				data.Iterator.Value.Value = "changed"
				mutations++
			}
		case operationData:
			if len(data.Operands) > 0 {
				data.Operands[0].Value = "changed"
				mutations++
			}
		}
	}
	if mutations < 8 {
		t.Fatalf("insufficient mutable real event coverage: %d", mutations)
	}
	second, err := m.GetExecution(r.RoomID, p.ResumeToken, completed.Status.ID)
	if err != nil {
		t.Fatal(err)
	}
	after, err := json.Marshal(second.Result.Events)
	if err != nil || string(before) != string(after) {
		t.Fatal("real projection changed after mutating query", err)
	}
}
