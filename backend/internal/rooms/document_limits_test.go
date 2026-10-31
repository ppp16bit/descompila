package rooms

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/reearth/ygo/crdt"
	"github.com/reearth/ygo/encoding"
	ysync "github.com/reearth/ygo/sync"
)

func TestUpdatesBeyondTwoMiBRemainWithinStateAndMessageLimits(t *testing.T) {
	d := NewDocument()
	defer d.Close()
	a, _ := d.Add("a", "Ana", "#0672c8", 10)
	b, _ := d.Add("b", "Bia", "#bd2763", 20)
	peers := []*Peer{a, b}
	replicas := []*crdt.Doc{syncReplica(t, d, a), syncReplica(t, d, b)}
	total, maxState, maxMessage := 0, 0, 0
	continued := false
	for i := 0; i < 72; i++ {
		writer, reader := i%2, (i+1)%2
		sv, err := crdt.DecodeStateVectorV1(crdt.EncodeStateVectorV1(replicas[writer]))
		if err != nil {
			t.Fatal(err)
		}
		text := replicas[writer].GetText("source")
		want := fmt.Sprintf("versão %d: á a\u0301 😀\n", i) + strings.Repeat("x", 32<<10)
		length := text.Len()
		replicas[writer].Transact(func(tx *crdt.Transaction) {
			text.Delete(tx, 0, length)
			text.Insert(tx, 0, want, nil)
		})
		// Actual incremental updates from edits, not duplicate full snapshots.
		update := crdt.EncodeStateAsUpdateV1(replicas[writer], sv)
		message := frame(0, ysync.EncodeUpdate(update), false)
		maxMessage = max(maxMessage, len(message))
		if len(message) > MaxMessageBytes {
			t.Fatalf("message %d exceeds transport quota: %d", i, len(message))
		}
		if err := d.Receive(peers[writer], message); err != nil {
			t.Fatalf("edit %d refused after %d accepted bytes: %v", i, total, err)
		}
		if total > 2<<20 {
			continued = true
		}
		total += len(update)
		select {
		case forwarded := <-peers[reader].Out:
			if len(forwarded) > MaxMessageBytes {
				t.Fatal("forwarded message exceeds transport quota")
			}
			dec := encoding.NewDecoder(forwarded)
			tag, err := dec.ReadVarUint()
			if err != nil || tag != 0 {
				t.Fatal("missing forwarded sync update")
			}
			if _, err := ysync.ApplySyncMessage(replicas[reader], dec.RemainingBytes(), nil); err != nil {
				t.Fatal(err)
			}
		default:
			t.Fatal("update not delivered to other client")
		}
		stateSize := len(crdt.EncodeStateAsUpdateV1(d.doc, nil))
		maxState = max(maxState, stateSize)
		if stateSize >= MaxStateBytes {
			t.Fatalf("encoded state %d reached quota: %d", i, stateSize)
		}
		source, err := d.Source()
		if err != nil || source != want || replicas[reader].GetText("source").ToString() != want {
			t.Fatalf("clients and server diverged at edit %d: %v", i, err)
		}
	}
	if total <= 2<<20 || !continued {
		t.Fatal("test did not accept further edits after crossing 2 MiB")
	}
	t.Logf("accepted %d update bytes; maximum state %d, maximum message %d", total, maxState, maxMessage)
}

func syncReplica(t *testing.T, d *Document, p *Peer) *crdt.Doc {
	t.Helper()
	// Add queues the server's vector and awareness. Consume them before
	// explicitly requesting the complete accepted state as a new client would.
	for len(p.Out) > 0 {
		<-p.Out
	}
	replica := crdt.New()
	t.Cleanup(replica.Destroy)
	replica.GetText("source")
	if err := d.Receive(p, frame(0, ysync.EncodeSyncStep1(replica), false)); err != nil {
		t.Fatal(err)
	}
	select {
	case message := <-p.Out:
		if len(message) > MaxMessageBytes {
			t.Fatalf("sync envelope too large: %d", len(message))
		}
		dec := encoding.NewDecoder(message)
		tag, err := dec.ReadVarUint()
		if err != nil || tag != 0 {
			t.Fatal("expected sync message")
		}
		if _, err := ysync.ApplySyncMessage(replica, dec.RemainingBytes(), nil); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("missing full state reply")
	}
	return replica
}

func TestNearStateLimitNewParticipantAndReconnect(t *testing.T) {
	d := NewDocument()
	defer d.Close()
	a, _ := d.Add("a", "Ana", "#0672c8", 10)
	client := crdt.New()
	defer client.Destroy()
	text := client.GetText("source")
	want := strings.Repeat("x", 63<<10) + " á a\u0301 😀 👩🏽‍💻\n"
	client.Transact(func(tx *crdt.Transaction) { text.Insert(tx, 0, want, nil) })
	if err := d.Receive(a, frame(0, ysync.EncodeUpdate(client.EncodeStateAsUpdate()), false)); err != nil {
		t.Fatal(err)
	}
	state := crdt.EncodeStateAsUpdateV1(d.doc, nil)
	if len(state) > MaxStateBytes || len(state) < MaxStateBytes-2048 {
		t.Fatalf("not near state limit: %d", len(state))
	}
	if len(fullSyncFrame(state)) != len(state)+5 {
		t.Fatal("unexpected V1 sync envelope at this size")
	}
	// Duplicate sync replies remain valid and do not change the accepted doc.
	if err := d.Receive(a, frame(0, ysync.EncodeUpdate(state), false)); err != nil {
		t.Fatalf("duplicate reply refused: %v", err)
	}
	if !bytes.Equal(state, crdt.EncodeStateAsUpdateV1(d.doc, nil)) {
		t.Fatal("duplicate reply changed accepted state")
	}
	for i := 0; i < 2; i++ {
		b, err := d.Add("b", "Bia", "#bd2763", 20)
		if err != nil {
			t.Fatal(err)
		}
		replica := syncReplica(t, d, b)
		if got := replica.GetText("source").ToString(); got != want {
			t.Fatal("new/reconnected client did not receive complete Unicode text")
		}
		d.Remove(b)
	}
}

func TestCandidateRefusalLeavesAcceptedStateIntact(t *testing.T) {
	d := NewDocument()
	defer d.Close()
	p, _ := d.Add("a", "Ana", "#0672c8", 10)
	client := crdt.New()
	defer client.Destroy()
	text := client.GetText("source")
	client.Transact(func(tx *crdt.Transaction) { text.Insert(tx, 0, "á 😀 a\u0301\n", nil) })
	if err := d.Receive(p, frame(0, ysync.EncodeUpdate(client.EncodeStateAsUpdate()), false)); err != nil {
		t.Fatal(err)
	}
	before, accepted := crdt.EncodeStateAsUpdateV1(d.doc, nil), d.doc
	client.Transact(func(tx *crdt.Transaction) { text.Insert(tx, 0, strings.Repeat("z", MaxStateBytes), nil) })
	message := frame(0, ysync.EncodeUpdate(client.EncodeStateAsUpdate()), false)
	if len(message) >= MaxMessageBytes {
		t.Fatal("test must exercise state quota, not message quota")
	}
	if err := d.Receive(p, message); !errors.Is(err, ErrLimit) {
		t.Fatalf("oversized candidate: %v", err)
	}
	if d.doc != accepted || !bytes.Equal(before, crdt.EncodeStateAsUpdateV1(d.doc, nil)) {
		t.Fatal("refusal changed accepted CRDT")
	}
	// Invalid input can integrate structs before failing in ygo. The live doc
	// must also survive that path without relying on library rollback.
	update := client.EncodeStateAsUpdate()
	if err := d.Receive(p, frame(0, ysync.EncodeUpdate(update[:len(update)-1]), false)); !errors.Is(err, ErrProtocol) {
		t.Fatalf("truncated update: %v", err)
	}
	if d.doc != accepted || !bytes.Equal(before, crdt.EncodeStateAsUpdateV1(d.doc, nil)) {
		t.Fatal("invalid candidate changed accepted CRDT")
	}
	// Recover using a fresh replica, never by importing the refused update.
	b, _ := d.Add("b", "Bia", "#bd2763", 20)
	recovered := syncReplica(t, d, b)
	value := recovered.GetText("source")
	recovered.Transact(func(tx *crdt.Transaction) { value.Delete(tx, 0, 1) })
	if err := d.Receive(b, frame(0, ysync.EncodeUpdate(recovered.EncodeStateAsUpdate()), false)); err != nil {
		t.Fatal(err)
	}
	if source, _ := d.Source(); source != " 😀 a\u0301\n" {
		t.Fatalf("recovered deletion lost Unicode: %q", source)
	}
}

func TestCandidatePreservesPendingUpdates(t *testing.T) {
	d := NewDocument()
	defer d.Close()
	p, _ := d.Add("a", "Ana", "#0672c8", 10)
	client := crdt.New()
	defer client.Destroy()
	text := client.GetText("source")
	client.Transact(func(tx *crdt.Transaction) { text.Insert(tx, 0, "a", nil) })
	base := client.EncodeStateAsUpdate()
	sv, err := crdt.DecodeStateVectorV1(crdt.EncodeStateVectorV1(client))
	if err != nil {
		t.Fatal(err)
	}
	client.Transact(func(tx *crdt.Transaction) { text.Insert(tx, 1, "😀", nil) })
	later := crdt.EncodeStateAsUpdateV1(client, sv)
	for _, update := range [][]byte{later, base} {
		if err := d.Receive(p, frame(0, ysync.EncodeUpdate(update), false)); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := d.Source(); got != "a😀" {
		t.Fatalf("candidate cloning lost pending state: %q", got)
	}
}

func TestOutboundMessageLimit(t *testing.T) {
	p := &Peer{Out: make(chan []byte, SendQueue), Done: make(chan struct{})}
	p.enqueue(make([]byte, MaxMessageBytes+1))
	if !p.stopped() || len(p.Out) != 0 {
		t.Fatal("oversized outbound message queued")
	}
}
