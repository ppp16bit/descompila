package rooms

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"sync"

	"github.com/reearth/ygo/awareness"
	"github.com/reearth/ygo/crdt"
	"github.com/reearth/ygo/encoding"
	ysync "github.com/reearth/ygo/sync"
)

const (
	MaxRooms        = 8
	MaxConnections  = 16
	MaxParticipants = 8
	// MaxStateBytes bounds the full V1 snapshot, including pending data and
	// tombstones, not just visible text. Its sync envelope must also fit below.
	MaxStateBytes   = 64 << 10
	MaxMessageBytes = 256 << 10
	SendQueue       = 16
	MaxClientIDs    = 256
)

var ErrProtocol = errors.New("invalid collaborative message")

// Document serializes the ygo public APIs; no callback calls back into Manager.
// The wire format is y-websocket, using the library's sync/awareness codecs.
type Document struct {
	mu            sync.Mutex
	doc           *crdt.Doc
	aw            *awareness.Awareness
	peers         map[*Peer]bool
	owners        map[uint64]string
	closed        bool
	boardRevision uint64
	boardVersion  uint64
}

type Peer struct {
	Out           chan []byte
	Done          chan struct{}
	once          sync.Once
	ClientID      uint64
	ParticipantID string
	Name          string
	Color         string
	anonymous     bool
	BoardReady    chan struct{}
	board         *boardPresence
}

func (p *Peer) Stop() { p.once.Do(func() { close(p.Done) }) }
func (p *Peer) stopped() bool {
	select {
	case <-p.Done:
		return true
	default:
		return false
	}
}
func (p *Peer) enqueue(b []byte) {
	if len(b) > MaxMessageBytes {
		p.Stop()
		return
	}
	if p.stopped() {
		return
	}
	select {
	case p.Out <- b:
	default:
		p.Stop()
	}
}

func NewDocument() *Document {
	doc := crdt.New(crdt.WithMaxPendingItems(4096))
	doc.GetText("source")
	aw := awareness.New(0)
	aw.SetMaxClients(MaxClientIDs + 1)
	aw.SetMaxBytes(16 << 10)
	return &Document{doc: doc, aw: aw, peers: make(map[*Peer]bool), owners: make(map[uint64]string)}
}

func (d *Document) Add(id, name, color string, clientID uint64) (*Peer, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || len(d.peers) >= MaxParticipants {
		return nil, ErrUnavailable
	}
	if clientID != 0 {
		if owner, ok := d.owners[clientID]; ok && owner != id {
			return nil, ErrCredential
		}
		if _, ok := d.owners[clientID]; !ok && len(d.owners) >= MaxClientIDs {
			return nil, ErrLimit
		}
		for p := range d.peers {
			if p.ClientID == clientID {
				return nil, ErrCredential
			}
		}
		d.owners[clientID] = id
	}
	p := &Peer{Out: make(chan []byte, SendQueue), Done: make(chan struct{}), ClientID: clientID, ParticipantID: id, Name: name, Color: color, anonymous: clientID == 0, BoardReady: make(chan struct{}, 1)}
	d.peers[p] = true
	p.enqueue(frame(0, ysync.EncodeSyncStep1(d.doc), false))
	p.enqueue(frame(1, d.aw.EncodeUpdate(nil), true))
	return p, nil
}

func frame(tag uint64, b []byte, wrapped bool) []byte {
	e := encoding.NewEncoder()
	e.WriteVarUint(tag)
	if wrapped {
		e.WriteVarBytes(b)
	} else {
		e.WriteRaw(b)
	}
	return e.Bytes()
}
func (d *Document) broadcast(b []byte, except *Peer) {
	for p := range d.peers {
		if p != except {
			p.enqueue(b)
		}
	}
}

func (d *Document) Receive(p *Peer, b []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || !d.peers[p] || p.stopped() {
		return ErrUnavailable
	}
	if len(b) > MaxMessageBytes {
		return ErrLimit
	}
	dec := encoding.NewDecoder(b)
	tag, err := dec.ReadVarUint()
	if err != nil {
		return ErrProtocol
	}
	switch tag {
	case 0:
		payload := dec.RemainingBytes()
		kind, update, err := ysync.ReadSyncMessage(payload)
		if err != nil {
			return ErrProtocol
		}
		if kind == ysync.MsgSyncStep1 {
			if _, err := crdt.DecodeStateVectorV1(update); err != nil {
				return ErrProtocol
			}
			// Send the full accepted state, even on reconnect. For eight peers
			// this is inexpensive and gives an exact bound on the sync message.
			p.enqueue(fullSyncFrame(crdt.EncodeStateAsUpdateV1(d.doc, nil)))
			return nil
		}
		return d.acceptUpdate(p, update, payload)
	case 1:
		payload, err := dec.ReadVarBytes()
		if err != nil || dec.HasContent() {
			return ErrProtocol
		}
		return d.receiveAwareness(p, payload)
	case 3:
		p.enqueue(frame(1, d.aw.EncodeUpdate(nil), true))
	case boardMessage:
		return d.receiveBoard(p, dec.RemainingBytes())
	default:
		return ErrProtocol
	}
	return nil
}

func fullSyncFrame(state []byte) []byte {
	e := encoding.NewEncoder()
	e.WriteVarUint(ysync.MsgSyncStep2)
	e.WriteVarBytes(state)
	return frame(0, e.Bytes(), false)
}

// Caller holds d.mu. ygo does not promise rollback on failed apply. Validate
// and then promote a separate replica instead of touching the accepted doc.
func (d *Document) acceptUpdate(p *Peer, update, payload []byte) error {
	candidate := crdt.New(crdt.WithMaxPendingItems(4096))
	defer func() {
		if candidate != nil {
			candidate.Destroy()
		}
	}()
	candidate.GetText("source")
	if err := crdt.ApplyUpdateV1(candidate, crdt.EncodeStateAsUpdateV1(d.doc, nil), nil); err != nil {
		return ErrProtocol
	}
	before := crdt.EncodeStateAsUpdateV1(candidate, nil)
	if err := crdt.ApplyUpdateV1(candidate, update, p); err != nil {
		return ErrProtocol
	}
	state := crdt.EncodeStateAsUpdateV1(candidate, nil)
	if bytes.Equal(before, state) {
		// Empty/duplicate sync replies require no promotion or broadcast.
		return nil
	}
	if len(state) > MaxStateBytes || len(fullSyncFrame(state)) > MaxMessageBytes ||
		len(frame(0, ysync.EncodeSyncStep1(candidate), false)) > MaxMessageBytes {
		return ErrLimit
	}
	old := d.doc
	d.doc = candidate
	candidate = nil
	old.Destroy()
	d.broadcast(frame(0, payload, false), p)
	return nil
}

func (d *Document) receiveAwareness(p *Peer, b []byte) error {
	dec := encoding.NewDecoder(b)
	n, err := dec.ReadVarUint()
	if err != nil || n > MaxClientIDs {
		return ErrProtocol
	}
	for i := uint64(0); i < n; i++ {
		id, err := dec.ReadVarUint()
		if err != nil {
			return ErrProtocol
		}
		clock, err := dec.ReadVarUint()
		if err != nil {
			return ErrProtocol
		}
		state, err := dec.ReadVarString()
		if err != nil || len(state) > 2048 {
			return ErrProtocol
		}
		if p.anonymous && p.ClientID == 0 && n == 1 && id != 0 {
			p.ParticipantID = "proof-" + strconv.FormatUint(id, 10)
			if owner, ok := d.owners[id]; ok && owner != p.ParticipantID {
				return ErrCredential
			}
			if len(d.owners) >= MaxClientIDs {
				return ErrLimit
			}
			p.ClientID = id
			d.owners[id] = p.ParticipantID
		}
		// y-websocket echoes other clients' awareness. Ignore those entries entirely:
		// they cannot remove, advance the clock or impersonate anyone else.
		if id != p.ClientID {
			continue
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal([]byte(state), &raw); err != nil {
			return ErrProtocol
		}
		var sanitized []byte
		if raw == nil {
			sanitized = []byte("null")
		} else {
			clean := map[string]any{"user": map[string]string{"name": p.Name, "color": p.Color, "colorLight": p.Color + "33", "participantId": p.ParticipantID}}
			if cursor := parseEditorCursor(raw["cursor"]); cursor != nil {
				clean["cursor"] = cursor
			}
			if boardCursor, ok := raw["boardCursor"]; ok {
				var cursor struct {
					X *float64 `json:"x"`
					Y *float64 `json:"y"`
				}
				if json.Unmarshal(boardCursor, &cursor) == nil && cursor.X != nil && cursor.Y != nil {
					point := BoardPoint{X: *cursor.X, Y: *cursor.Y}
					if validBoardPoint(point) {
						clean["boardCursor"] = point
					}
				}
			}
			sanitized, _ = json.Marshal(clean)
		}
		e := encoding.NewEncoder()
		e.WriteVarUint(1)
		e.WriteVarUint(id)
		e.WriteVarUint(clock)
		e.WriteVarString(string(sanitized))
		if err := d.aw.ApplyUpdate(e.Bytes(), p); err != nil {
			return ErrProtocol
		}
		// Echo canonical presence to the sender so an idle solo client receives
		// application messages before the y-websocket inactivity timeout.
		d.broadcast(frame(1, d.aw.EncodeUpdate([]uint64{id}), true), nil)
	}
	if dec.HasContent() {
		return ErrProtocol
	}
	return nil
}

type editorCursor struct {
	Anchor *editorPosition `json:"anchor"`
	Head   *editorPosition `json:"head"`
}

type editorPosition struct {
	Root string          `json:"tname"`
	Type json.RawMessage `json:"type"`
	Item *struct {
		Client *uint64 `json:"client"`
		Clock  *uint64 `json:"clock"`
	} `json:"item"`
	Assoc int32 `json:"assoc"`
}

func parseEditorCursor(raw json.RawMessage) *editorCursor {
	var cursor editorCursor
	if len(raw) == 0 || json.Unmarshal(raw, &cursor) != nil || !cursor.Anchor.valid() || !cursor.Head.valid() {
		return nil
	}
	return &cursor
}

func (position *editorPosition) valid() bool {
	const maxSafeInteger = (1 << 53) - 1
	if position == nil || position.Root != "source" || (len(position.Type) != 0 && string(position.Type) != "null") {
		return false
	}
	item := position.Item
	return item == nil || (item.Client != nil && item.Clock != nil && *item.Client <= maxSafeInteger && *item.Clock <= maxSafeInteger)
}

func (d *Document) Remove(p *Peer) {
	d.mu.Lock()
	defer d.mu.Unlock()
	p.Stop()
	if !d.peers[p] {
		return
	}
	delete(d.peers, p)
	if p.board != nil {
		d.notifyBoard()
	}
	if d.closed {
		return
	}
	if state, ok := d.aw.GetStates()[p.ClientID]; ok {
		e := encoding.NewEncoder()
		e.WriteVarUint(1)
		e.WriteVarUint(p.ClientID)
		e.WriteVarUint(state.Clock)
		e.WriteVarString("null")
		_ = d.aw.ApplyUpdate(e.Bytes(), nil)
		d.broadcast(frame(1, e.Bytes(), true), nil)
	}
}
func (d *Document) Source() (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return "", ErrUnavailable
	}
	return d.doc.GetText("source").ToString(), nil
}
func (d *Document) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return
	}
	d.closed = true
	for p := range d.peers {
		p.Stop()
	}
	d.aw.Destroy()
	d.doc.Destroy()
}
