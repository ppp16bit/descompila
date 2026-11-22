package rooms

import (
	"encoding/json"
	"testing"
)

func TestLiveBoardCoalescesMovementAndPreservesStrokeDeltas(t *testing.T) {
	doc := NewDocument()
	defer doc.Close()
	drawer, _ := doc.Add("ana", "Ana", "#78824b", 10)
	viewer, _ := doc.Add("bia", "Bia", "#0672c8", 20)
	editor, _ := doc.Add("leo", "Leo", "#bd2763", 30)
	send := func(p *Peer, body string) {
		t.Helper()
		if err := doc.Receive(p, frame(boardMessage, []byte(body), false)); err != nil {
			t.Fatal(err)
		}
	}
	receive := func(p *Peer) []boardEvent {
		t.Helper()
		select {
		case <-p.BoardReady:
		default:
			t.Fatal("board update did not wake viewer")
		}
		var events []boardEvent
		for _, message := range doc.BoardFrames(p) {
			var event boardEvent
			if message[0] != boardMessage || json.Unmarshal(message[1:], &event) != nil {
				t.Fatalf("invalid board event %q", message)
			}
			events = append(events, event)
		}
		return events
	}
	send(drawer, `{"watch":true}`)
	send(viewer, `{"watch":true}`)
	receive(viewer)
	send(drawer, `{"cursor":{"x":12,"y":21},"draft":{"id":23,"tool":"pencil","base":0,"offset":0,"points":[{"x":12,"y":21}]}}`)
	initial := receive(viewer)
	if len(initial) != 1 || initial[0].Name != "Ana" || initial[0].Draft == nil || initial[0].Draft.Offset != 0 || len(initial[0].Draft.Points) != 1 {
		t.Fatal("first point should arrive before the stroke is committed", initial)
	}
	send(drawer, `{"cursor":{"x":13,"y":22},"draft":{"id":23,"tool":"pencil","base":0,"offset":1,"points":[{"x":13,"y":22}]}}`)
	send(drawer, `{"cursor":{"x":17,"y":25},"draft":{"id":23,"tool":"pencil","base":0,"offset":2,"points":[{"x":17,"y":25}]}}`)
	if len(viewer.BoardReady) != 1 || len(editor.BoardReady) != 0 || len(editor.Out) != 2 {
		t.Fatal("board updates should coalesce and stay out of the editor queue")
	}
	delta := receive(viewer)
	if len(delta) != 1 || delta[0].Cursor == nil || delta[0].Cursor.X != 17 || delta[0].Draft == nil || delta[0].Draft.Offset != 1 || len(delta[0].Draft.Points) != 2 {
		t.Fatal("older cursor positions should be coalesced without losing stroke points", delta)
	}
	send(editor, `{"watch":true}`)
	joining := receive(editor)
	if len(joining) != 2 || joining[1].Draft == nil || joining[1].Draft.Offset != 0 || len(joining[1].Draft.Points) != 3 {
		t.Fatal("opening the board should show the entire stroke in progress", joining)
	}
	doc.boardChanged(1)
	send(drawer, `{"settle":{"id":23,"revision":1}}`)
	settled := receive(viewer)
	if len(settled) != 2 || settled[0].Revision == nil || *settled[0].Revision != 1 || settled[1].Draft == nil || settled[1].Draft.Settled != 1 {
		t.Fatal("viewer must know when the final drawing replaces the preview", settled)
	}
	doc.Remove(drawer)
	removed := receive(viewer)
	if len(removed) != 1 || removed[0].ClientID != 10 || removed[0].Cursor != nil || removed[0].Draft != nil {
		t.Fatal("departed participant left a cursor or preview behind", removed)
	}
}
