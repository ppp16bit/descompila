package rooms

import (
	"errors"
	"sort"
)

const (
	MaxVoiceParticipants = 4
	maxVoiceSockets      = 2 * MaxConnections
	voiceQueueSize       = 64
)

var ErrVoiceFull = errors.New("voice call is full")

type VoiceParticipant struct {
	PeerID        string `json:"peerId"`
	ParticipantID string `json:"participantId"`
	Name          string `json:"name"`
	Color         string `json:"color"`
	MicrophoneOn  bool   `json:"microphoneOn"`
	AudioOn       *bool  `json:"audioOn,omitempty"`
	PhotoRevision uint64 `json:"photoRevision,omitempty"`
}

type VoiceCandidate struct {
	Candidate        string  `json:"candidate"`
	SDPMid           *string `json:"sdpMid,omitempty"`
	SDPMLineIndex    *uint16 `json:"sdpMLineIndex,omitempty"`
	UsernameFragment *string `json:"usernameFragment,omitempty"`
}

type VoiceSignal struct {
	Type      string          `json:"type"`
	SDP       string          `json:"sdp,omitempty"`
	Candidate *VoiceCandidate `json:"candidate,omitempty"`
}

type VoiceEvent struct {
	Type         string             `json:"type"`
	Participants []VoiceParticipant `json:"participants,omitempty"`
	From         string             `json:"from,omitempty"`
	Signal       *VoiceSignal       `json:"signal,omitempty"`
}

type VoicePeer struct {
	info          VoiceParticipant
	roomID        string
	events        chan VoiceEvent
	done          chan struct{}
	slow          bool // Set before closing done, then immutable.
	photo         []byte
	photoRevision uint64
}

func (p *VoicePeer) ID() string                { return p.info.PeerID }
func (p *VoicePeer) Done() <-chan struct{}     { return p.done }
func (p *VoicePeer) Events() <-chan VoiceEvent { return p.events }
func (p *VoicePeer) Slow() bool                { return p.slow } // Call after Done.

func (m *Manager) JoinVoice(id, token, userID string) (*VoicePeer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	r, member, err := m.openAccountMemberLocked(id, token, userID)
	if err != nil {
		return nil, err
	}
	previous := r.voice[member.id]
	if previous == nil && len(r.voice) >= MaxVoiceParticipants {
		return nil, ErrVoiceFull
	}
	if m.voiceSockets >= maxVoiceSockets {
		return nil, ErrLimit
	}
	peerID, err := randomID(16)
	if err != nil {
		return nil, err
	}
	peer := &VoicePeer{
		info:   VoiceParticipant{PeerID: peerID, ParticipantID: member.id, Name: member.name, Color: member.color},
		roomID: id, events: make(chan VoiceEvent, voiceQueueSize), done: make(chan struct{}),
	}
	if r.voice == nil {
		r.voice = make(map[string]*VoicePeer)
	}
	if previous != nil {
		dropVoicePeer(r, previous, false)
	}
	r.voice[member.id] = peer
	m.sockets.Add(1)
	m.voiceSockets++
	publishVoiceRoster(r)
	return peer, nil
}

// ReleaseVoice pairs with JoinVoice after socket I/O has stopped.
func (m *Manager) ReleaseVoice(peer *VoicePeer) {
	defer m.sockets.Done()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.voiceSockets--
	if r := m.rooms[peer.roomID]; r != nil && r.voice[peer.info.ParticipantID] == peer {
		dropVoicePeer(r, peer, false)
		publishVoiceRoster(r)
	}
}

func (m *Manager) SetVoiceMicrophone(peer *VoicePeer, enabled bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.rooms[peer.roomID]
	if r != nil && r.voice[peer.info.ParticipantID] == peer && peer.info.MicrophoneOn != enabled {
		peer.info.MicrophoneOn = enabled
		publishVoiceRoster(r)
	}
}

func (m *Manager) SetVoiceAudio(peer *VoicePeer, enabled bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.rooms[peer.roomID]
	if r != nil && r.voice[peer.info.ParticipantID] == peer &&
		(peer.info.AudioOn == nil || *peer.info.AudioOn != enabled) {
		peer.info.AudioOn = &enabled
		publishVoiceRoster(r)
	}
}

func (m *Manager) RelayVoice(peer *VoicePeer, to string, signal VoiceSignal) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.rooms[peer.roomID]
	if r == nil || r.voice[peer.info.ParticipantID] != peer || to == peer.ID() {
		return
	}
	for _, target := range r.voice {
		if target.ID() == to {
			event := VoiceEvent{Type: "signal", From: peer.ID(), Signal: &signal}
			if !enqueueVoice(target, event) {
				dropVoicePeer(r, target, true)
				publishVoiceRoster(r)
			}
			return
		}
	}
	// A peer may have left between creating and sending an ICE candidate.
}

func enqueueVoice(peer *VoicePeer, event VoiceEvent) bool {
	select {
	case peer.events <- event:
		return true
	default:
		return false
	}
}

func dropVoicePeer(r *room, peer *VoicePeer, slow bool) {
	delete(r.voice, peer.info.ParticipantID)
	peer.photo = nil
	peer.slow = slow
	close(peer.done)
}

func closeVoiceCall(r *room) {
	for _, peer := range r.voice {
		dropVoicePeer(r, peer, false)
	}
}

func publishVoiceRoster(r *room) {
	for len(r.voice) > 0 {
		participants := make([]VoiceParticipant, 0, len(r.voice))
		for _, peer := range r.voice {
			participants = append(participants, peer.info)
		}
		sort.Slice(participants, func(i, j int) bool { return participants[i].PeerID < participants[j].PeerID })
		dropped := false
		for _, peer := range r.voice {
			if !enqueueVoice(peer, VoiceEvent{Type: "roster", Participants: participants}) {
				dropVoicePeer(r, peer, true)
				dropped = true
			}
		}
		if !dropped {
			return
		}
	}
}
