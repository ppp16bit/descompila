package rooms

import (
	"bytes"
	"errors"
	"image/png"
)

const MaxVoicePhotoBytes = 160 << 10
const maxVoicePhotoDimension = 192

var (
	ErrVoicePhotoMissing   = errors.New("voice photo not found")
	ErrVoicePhotoInvalid   = errors.New("invalid voice photo")
	ErrVoicePhotoForbidden = errors.New("voice photo access denied")
)

// voicePhotoPeerLocked restricts photo reads to people in the call and writes to the subject.
func (m *Manager) voicePhotoPeerLocked(id, token, userID, peerID string, own bool) (*room, *VoicePeer, error) {
	m.sweepLocked(m.now())
	r, actor, err := m.openAccountMemberLocked(id, token, userID)
	if err != nil {
		return nil, nil, err
	}
	me := r.voice[actor.id]
	if me == nil || (own && me.ID() != peerID) {
		return nil, nil, ErrVoicePhotoForbidden
	}
	for _, peer := range r.voice {
		if peer.ID() == peerID {
			return r, peer, nil
		}
	}
	return nil, nil, ErrVoicePhotoMissing
}

func (m *Manager) VoicePhoto(id, token, userID, peerID string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, peer, err := m.voicePhotoPeerLocked(id, token, userID, peerID, false)
	if err != nil {
		return nil, err
	}
	if len(peer.photo) == 0 {
		return nil, ErrVoicePhotoMissing
	}
	return peer.photo, nil
}

func (m *Manager) SetVoicePhoto(id, token, userID, peerID string, revision uint64, data []byte) error {
	if revision == 0 || len(data) > MaxVoicePhotoBytes {
		return ErrVoicePhotoInvalid
	}
	if len(data) != 0 {
		config, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || config.Width < 1 || config.Height < 1 ||
			config.Width > maxVoicePhotoDimension || config.Height > maxVoicePhotoDimension {
			return ErrVoicePhotoInvalid
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	r, peer, err := m.voicePhotoPeerLocked(id, token, userID, peerID, true)
	if err != nil {
		return err
	}
	// An older upload may finish after a newer selection or removal.
	if revision <= peer.photoRevision {
		return nil
	}
	peer.photoRevision = revision
	if bytes.Equal(peer.photo, data) {
		return nil
	}
	peer.photo = data
	peer.info.PhotoRevision = 0
	if len(data) > 0 {
		peer.info.PhotoRevision = revision
	}
	publishVoiceRoster(r)
	return nil
}
