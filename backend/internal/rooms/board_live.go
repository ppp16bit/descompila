package rooms

import (
	"bytes"
	"encoding/json"
)

// A board-only message on the existing room socket. Yjs uses tags 0–3.
const boardMessage = 4

type boardDraft struct {
	ID      uint64       `json:"id"`
	Tool    string       `json:"tool"`
	Target  uint64       `json:"target,omitempty"`
	Base    uint64       `json:"base"`
	Color   string       `json:"color,omitempty"`
	Points  []BoardPoint `json:"points"`
	Offset  int          `json:"offset"`
	Settled uint64       `json:"settled,omitempty"`
}

type boardCommand struct {
	Watch  *bool           `json:"watch"`
	Cursor json.RawMessage `json:"cursor"`
	Draft  json.RawMessage `json:"draft"`
	Settle *struct {
		ID       uint64 `json:"id"`
		Revision uint64 `json:"revision"`
	} `json:"settle"`
}

type boardEvent struct {
	Revision *uint64     `json:"revision,omitempty"`
	ClientID uint64      `json:"clientId,omitempty"`
	Name     string      `json:"name,omitempty"`
	Color    string      `json:"color,omitempty"`
	Cursor   *BoardPoint `json:"cursor,omitempty"`
	Draft    *boardDraft `json:"draft,omitempty"`
}

type boardPresence struct {
	cursor     *BoardPoint
	draft      *boardDraft
	version    uint64
	draftStart uint64
	revision   *uint64
	seen       map[uint64]boardSeen
}

type boardSeen struct {
	version, draftStart uint64
	points              int
}

// Board updates are transient. Wake each viewer once even when several updates
// arrive while its socket is writing, without filling the editor's send queue.
func (d *Document) notifyBoard() {
	for p := range d.peers {
		if p.board != nil {
			select {
			case p.BoardReady <- struct{}{}:
			default:
			}
		}
	}
}

func (d *Document) boardChanged(revision uint64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.boardRevision = revision
	d.notifyBoard()
}

// Caller holds d.mu. The cursor and draft can change independently.
func (d *Document) receiveBoard(p *Peer, raw []byte) error {
	var command boardCommand
	if p.anonymous || json.Unmarshal(raw, &command) != nil {
		return ErrProtocol
	}
	if command.Watch != nil {
		if *command.Watch {
			p.board = &boardPresence{seen: make(map[uint64]boardSeen)}
		} else {
			p.board = nil
		}
		d.notifyBoard()
		return nil
	}
	state := p.board
	if state == nil {
		return nil
	}
	changed := false
	if command.Cursor != nil {
		var cursor *BoardPoint
		if json.Unmarshal(command.Cursor, &cursor) == nil && (cursor == nil || validBoardPoint(*cursor)) {
			state.cursor = cursor
			changed = true
		}
	}
	if command.Draft != nil {
		if bytes.Equal(command.Draft, []byte("null")) {
			state.draft = nil
			changed = true
		} else if draft := readBoardDraft(command.Draft, d.boardRevision); draft != nil {
			if draft.Offset == 0 {
				state.draftStart = d.boardVersion + 1
				state.draft = draft
				changed = true
			} else if current := state.draft; current != nil && current.ID == draft.ID && current.Tool == draft.Tool &&
				len(current.Points) == draft.Offset && draft.Offset+len(draft.Points) <= maxDrawingItems && current.Settled == 0 {
				current.Points = append(current.Points, draft.Points...)
				changed = true
			}
		}
	}
	if settle := command.Settle; settle != nil && state.draft != nil && state.draft.ID == settle.ID &&
		settle.Revision > state.draft.Base && settle.Revision <= d.boardRevision {
		state.draft.Settled = settle.Revision
		changed = true
	}
	if changed {
		d.boardVersion++
		state.version = d.boardVersion
		d.notifyBoard()
	}
	return nil
}

func readBoardDraft(raw []byte, revision uint64) *boardDraft {
	var draft boardDraft
	if json.Unmarshal(raw, &draft) != nil || draft.ID == 0 || draft.ID > maxBoardID || draft.Base > revision ||
		draft.Settled != 0 || draft.Offset < 0 || draft.Offset > maxDrawingItems ||
		len(draft.Points) == 0 || len(draft.Points) > maxDrawingItems || !validBoardColor(draft.Color) {
		return nil
	}
	switch draft.Tool {
	case "pencil", "eraser":
	case "pointer", "arrow", "rectangle", "ellipse", "triangle", "diamond", "line":
		if draft.Offset != 0 || len(draft.Points) != 2 || (draft.Tool == "pointer" && (draft.Target == 0 || draft.Target > maxBoardID)) {
			return nil
		}
	default:
		return nil
	}
	for _, point := range draft.Points {
		if !validBoardPoint(point) {
			return nil
		}
	}
	return &draft
}

// BoardFrames returns the latest cursor and only the points the viewer hasn't
// received. A new viewer gets the beginning of any stroke still in progress.
func (d *Document) BoardFrames(viewer *Peer) [][]byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	state := viewer.board
	if d.closed || !d.peers[viewer] || viewer.stopped() || state == nil {
		return nil
	}
	var frames [][]byte
	include := func(event boardEvent) {
		payload, err := json.Marshal(event)
		if err == nil && len(payload) < MaxMessageBytes {
			frames = append(frames, frame(boardMessage, payload, false))
		}
	}
	if state.revision == nil || *state.revision != d.boardRevision {
		revision := d.boardRevision
		state.revision = &revision
		include(boardEvent{Revision: &revision})
	}
	current := make(map[uint64]boardSeen, len(state.seen))
	for peer := range d.peers {
		presence := peer.board
		if peer == viewer || peer.stopped() || presence == nil || (presence.cursor == nil && presence.draft == nil) {
			continue
		}
		seen := state.seen[peer.ClientID]
		latest := boardSeen{version: presence.version, draftStart: presence.draftStart}
		var draft *boardDraft
		if presence.draft != nil {
			value := *presence.draft
			latest.points = len(value.Points)
			if latest.draftStart == seen.draftStart && seen.points <= latest.points {
				value.Offset = seen.points
				value.Points = value.Points[seen.points:]
			}
			draft = &value
		}
		current[peer.ClientID] = latest
		if seen.version != latest.version {
			include(boardEvent{ClientID: peer.ClientID, Name: peer.Name, Color: peer.Color, Cursor: presence.cursor, Draft: draft})
		}
	}
	for id := range state.seen {
		if _, ok := current[id]; !ok {
			include(boardEvent{ClientID: id})
		}
	}
	state.seen = current
	return frames
}
