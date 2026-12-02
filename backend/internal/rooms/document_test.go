package rooms

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/reearth/ygo/crdt"
	"github.com/reearth/ygo/encoding"
	ysync "github.com/reearth/ygo/sync"
)

func awarenessFrame(id, clock uint64, state string) []byte {
	e := encoding.NewEncoder()
	e.WriteVarUint(1)
	e.WriteVarUint(id)
	e.WriteVarUint(clock)
	e.WriteVarString(state)
	return frame(1, e.Bytes(), true)
}

func TestSoloPeerReceivesPresenceRenewal(t *testing.T) {
	d := NewDocument()
	defer d.Close()
	p, err := d.Add("a", "Ana", "#0672c8", 10)
	if err != nil {
		t.Fatal(err)
	}
	<-p.Out // Initial document sync.
	<-p.Out // Initial presence snapshot.
	for clock := uint64(1); clock <= 2; clock++ {
		if err := d.Receive(p, awarenessFrame(10, clock, `{"user":{"name":"Spoof"}}`)); err != nil {
			t.Fatal(err)
		}
		select {
		case got := <-p.Out:
			want := awarenessFrame(10, clock, `{"user":{"color":"#0672c8","colorLight":"#0672c833","name":"Ana","participantId":"a"}}`)
			if string(got) != string(want) {
				t.Fatalf("unexpected presence reply: %q", got)
			}
		default:
			t.Fatalf("solo peer received no reply for presence clock %d", clock)
		}
	}
}

func TestAwarenessOwnershipAndCanonicalNames(t *testing.T) {
	d := NewDocument()
	defer d.Close()
	a, _ := d.Add("a", "Ana", "#0672c8", 10)
	b, _ := d.Add("b", "Bia", "#bd2763", 20)
	if err := d.Receive(b, awarenessFrame(20, 1, `{"user":{"name":"Spoof"},"cursor":null,"boardCursor":{"x":120.5,"y":80,"name":"Spoof"}}`)); err != nil {
		t.Fatal(err)
	}
	if err := d.Receive(a, awarenessFrame(20, 999, `null`)); err != nil {
		t.Fatal(err)
	}
	if err := d.Receive(a, awarenessFrame(20, 999, `{"user":{"name":"Impostor"},"boardCursor":{"x":0,"y":0}}`)); err != nil {
		t.Fatal(err)
	}
	state := d.aw.GetStates()[20]
	if state.Clock != 1 || state.State == nil {
		t.Fatalf("other peer modified: %+v", state)
	}
	encoded, _ := json.Marshal(state.State)
	if string(encoded) == "" || state.State["user"].(map[string]any)["name"] != "Bia" {
		t.Fatalf("name not canonical: %s", encoded)
	}
	cursor, ok := state.State["boardCursor"].(map[string]any)
	if !ok || cursor["x"] != 120.5 || cursor["y"] != float64(80) || len(cursor) != 2 {
		t.Fatalf("board cursor not canonical: %s", encoded)
	}
	for index, cursor := range []string{`null`, `{"x":1}`, `{"x":1,"y":"2"}`, `{"x":1000001,"y":0}`} {
		if err := d.Receive(b, awarenessFrame(20, uint64(index+2), `{"boardCursor":`+cursor+`}`)); err != nil {
			t.Fatal(err)
		}
		if _, ok := d.aw.GetStates()[20].State["boardCursor"]; ok {
			t.Fatalf("invalid board cursor forwarded: %s", cursor)
		}
	}
	d.Remove(a)
	if d.aw.GetStates()[20].State == nil {
		t.Fatal("disconnect removed another presence")
	}
	d.Remove(b)
	if d.aw.GetStates()[20].State != nil {
		t.Fatal("presence not removed")
	}
}

func TestSlowPeerHasBoundedQueueAndMustResync(t *testing.T) {
	d := NewDocument()
	defer d.Close()
	a, _ := d.Add("a", "Ana", "#0672c8", 10)
	b, _ := d.Add("b", "Bia", "#bd2763", 20)
	client := crdt.New()
	defer client.Destroy()
	text := client.GetText("source")
	for i := 0; i < SendQueue+1; i++ {
		client.Transact(func(tx *crdt.Transaction) { text.Insert(tx, 0, "x", nil) })
		if err := d.Receive(a, frame(0, ysync.EncodeUpdate(client.EncodeStateAsUpdate()), false)); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-b.Done:
	default:
		t.Fatal("slow peer remained connected")
	}
	if len(b.Out) > SendQueue {
		t.Fatal("unbounded queue")
	}
	source, err := d.Source()
	if err != nil || len(source) != SendQueue+1 {
		t.Fatalf("updates discarded: %q %v", source, err)
	}
}

func TestOldCloseDoesNotRemoveNewCursorAndClientIDOwnership(t *testing.T) {
	d := NewDocument()
	defer d.Close()
	old, err := d.Add("a", "Ana", "#0672c8", 10)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Receive(old, awarenessFrame(10, 1, `{"cursor":null}`)); err != nil {
		t.Fatal(err)
	}
	d.Remove(old)
	next, err := d.Add("a", "Ana", "#0672c8", 10)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Receive(next, awarenessFrame(10, 2, `{"cursor":null}`)); err != nil {
		t.Fatal(err)
	}
	d.Remove(old)
	if d.aw.GetStates()[10].State == nil {
		t.Fatal("late removal cleared new cursor")
	}
	if _, err := d.Add("impostor", "Bia", "#bd2763", 10); !errors.Is(err, ErrCredential) {
		t.Fatalf("clientID ownership not enforced: %v", err)
	}
}
func TestEditorCursorAcceptsSelectionInSource(t *testing.T) {
	selection := parseEditorCursor([]byte(`{"anchor":{"tname":"source","item":null},"head":{"tname":"source","item":{"client":10,"clock":2}}}`))
	if selection == nil || selection.Anchor.Root != "source" || selection.Head.Item == nil {
		t.Fatal("valid selection was omitted")
	}
	if selection := parseEditorCursor([]byte(`{"anchor":{"tname":"source","item":null}}`)); selection != nil {
		t.Fatal("incomplete selection was forwarded")
	}
}
