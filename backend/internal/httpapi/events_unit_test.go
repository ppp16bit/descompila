package httpapi

import (
	"encoding/json"
	"strings"
	"testing"

	caminho "github.com/ppp16bit/descompila/caminho"
)

func TestReadEventProjectionAndUnknownCategory(t *testing.T) {
	read := mapEvent(caminho.Event{
		Category: caminho.EventReadCompleted,
		Position: caminho.SourcePosition{Line: 3, Column: 6},
		Read: &caminho.ReadEventData{
			Name: "idade", CanonicalName: "idade", Type: caminho.TypeNumber,
			Input: " 42 ", Value: caminho.Value{Type: caminho.TypeNumber, Number: 42},
		},
	})
	encoded, err := json.Marshal(read)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "Input") || strings.Contains(string(encoded), "CanonicalName") || strings.Contains(string(encoded), "PreviousValue") {
		t.Fatalf("internal fields leaked: %s", encoded)
	}
	var payload struct {
		Category string      `json:"category"`
		Position positionDTO `json:"position"`
		Data     readData    `json:"data"`
	}
	if err := json.Unmarshal(encoded, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Category != "read_completed" || payload.Position.Line != 3 || payload.Position.Column != 6 || payload.Data.Name != "idade" || payload.Data.Value.Type != caminho.TypeNumber || payload.Data.Value.Value != float64(42) {
		t.Fatalf("projection=%+v", payload)
	}

	future := mapEvent(caminho.Event{Category: "future_event", Position: caminho.SourcePosition{Line: 9, Column: 2}})
	encoded, err = json.Marshal(future)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != `{"category":"future_event","position":{"line":9,"column":2}}` {
		t.Fatalf("unknown event=%s", encoded)
	}
}
