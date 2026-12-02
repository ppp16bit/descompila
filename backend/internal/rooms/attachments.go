package rooms

import (
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxRoomAttachments       = 32
	MaxAttachmentBytes       = 40 << 20
	maxRoomAttachmentBytes   = 160 << 20
	maxSharedAttachmentBytes = 320 << 20
)

var (
	ErrAttachmentInvalid   = errors.New("invalid room attachment")
	ErrAttachmentLimit     = errors.New("room attachment quota exceeded")
	ErrAttachmentNotFound  = errors.New("room attachment not found")
	ErrAttachmentForbidden = errors.New("room attachment removal forbidden")
	ErrAttachmentConflict  = errors.New("room attachment ID already used")
)

type Attachment struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	URL       string `json:"url,omitempty"`
	CanRemove bool   `json:"canRemove"`
}

type AttachmentCapacity struct {
	RemainingAttachments int `json:"remainingAttachments"`
	RemainingBytes       int `json:"remainingBytes"`
	MaxFileBytes         int `json:"maxFileBytes"`
}

func (r *room) attachmentCapacity() AttachmentCapacity {
	return AttachmentCapacity{
		RemainingAttachments: MaxRoomAttachments - len(r.attachments),
		RemainingBytes:       maxRoomAttachmentBytes - r.attachmentBytes,
		MaxFileBytes:         MaxAttachmentBytes,
	}
}

type AttachmentUpload struct {
	ID, Name, URL, MediaType string
	Data                     []byte
}

type attachmentEntry struct {
	info                  Attachment
	participantID, userID string
	mediaType             string
	data                  []byte
}

var attachmentExtensions = map[string]string{
	"image/png": ".png", "image/jpeg": ".jpg", "image/webp": ".webp", "image/gif": ".gif",
	"application/pdf": ".pdf",
}

func newAttachment(upload AttachmentUpload) (attachmentEntry, error) {
	if len(upload.ID) != 32 {
		return attachmentEntry{}, ErrAttachmentInvalid
	}
	if _, err := hex.DecodeString(upload.ID); err != nil {
		return attachmentEntry{}, ErrAttachmentInvalid
	}
	entry := attachmentEntry{info: Attachment{ID: upload.ID}}
	if upload.MediaType == "application/json" {
		value := strings.TrimSpace(upload.URL)
		if len(value) > 4096 || !utf8.ValidString(value) || strings.ContainsFunc(value, unicode.IsControl) {
			return attachmentEntry{}, ErrAttachmentInvalid
		}
		link, err := url.Parse(value)
		if err != nil || (link.Scheme != "http" && link.Scheme != "https") || link.Hostname() == "" || link.User != nil {
			return attachmentEntry{}, ErrAttachmentInvalid
		}
		entry.info.Kind, entry.info.Name, entry.info.URL = "link", link.Hostname(), link.String()
		return entry, nil
	}

	extension := attachmentExtensions[upload.MediaType]
	if extension == "" || len(upload.Data) == 0 || len(upload.Data) > MaxAttachmentBytes ||
		http.DetectContentType(upload.Data) != upload.MediaType {
		return attachmentEntry{}, ErrAttachmentInvalid
	}
	name := strings.TrimSpace(upload.Name)
	if name == "" || name == "." || name == ".." || !utf8.ValidString(name) || strings.ContainsAny(name, "/\\") ||
		strings.ContainsFunc(name, unicode.IsControl) {
		return attachmentEntry{}, ErrAttachmentInvalid
	}
	actualExtension := strings.ToLower(path.Ext(name))
	if actualExtension != extension && !(extension == ".jpg" && actualExtension == ".jpeg") {
		name += extension
	}
	if len(name) > 255 {
		return attachmentEntry{}, ErrAttachmentInvalid
	}
	entry.info.Kind = "image"
	if upload.MediaType == "application/pdf" {
		entry.info.Kind = "pdf"
	}
	entry.info.Name = name
	entry.mediaType, entry.data = upload.MediaType, upload.Data
	return entry, nil
}

func canRemoveAttachment(r *room, actor *member, entry attachmentEntry) bool {
	return isRoomCreator(r, actor) || entry.participantID == actor.id ||
		(actor.userID != "" && actor.userID == entry.userID)
}

func roomAttachments(r *room, actor *member) []Attachment {
	list := make([]Attachment, 0, len(r.attachments))
	for _, entry := range r.attachments {
		item := entry.info
		item.CanRemove = canRemoveAttachment(r, actor, entry)
		list = append(list, item)
	}
	return list
}

// PutAttachment takes ownership of the supplied file bytes on success.
func (m *Manager) PutAttachment(id, token, userID string, upload AttachmentUpload) error {
	entry, err := newAttachment(upload)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	r, actor, err := m.openAccountMemberLocked(id, token, userID)
	if err != nil {
		return err
	}
	for _, previous := range r.attachments {
		if previous.info.ID == upload.ID {
			// Retries with the same ID never create a second item or replace its contents.
			if previous.participantID == actor.id {
				return nil
			}
			return ErrAttachmentConflict
		}
	}
	size := len(entry.data)
	capacity := r.attachmentCapacity()
	if capacity.RemainingAttachments <= 0 || size > capacity.RemainingBytes ||
		m.attachmentBytes+size > maxSharedAttachmentBytes {
		return ErrAttachmentLimit
	}
	entry.participantID, entry.userID = actor.id, actor.userID
	r.attachments = append(r.attachments, entry)
	r.attachmentBytes += size
	m.attachmentBytes += size
	return nil
}

// AttachmentFile returns immutable bytes that remain valid if the item is removed during a download.
func (m *Manager) AttachmentFile(id, token, userID, attachmentID string) (name, mediaType string, data []byte, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	r, _, err := m.openAccountMemberLocked(id, token, userID)
	if err != nil {
		return "", "", nil, err
	}
	for _, entry := range r.attachments {
		if entry.info.ID == attachmentID && len(entry.data) > 0 {
			return entry.info.Name, entry.mediaType, entry.data, nil
		}
	}
	return "", "", nil, ErrAttachmentNotFound
}

func (m *Manager) RemoveAttachment(id, token, userID, attachmentID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	r, actor, err := m.openAccountMemberLocked(id, token, userID)
	if err != nil {
		return err
	}
	for i, entry := range r.attachments {
		if entry.info.ID != attachmentID {
			continue
		}
		if !canRemoveAttachment(r, actor, entry) {
			return ErrAttachmentForbidden
		}
		r.attachments = slices.Delete(r.attachments, i, i+1)
		r.attachmentBytes -= len(entry.data)
		m.attachmentBytes -= len(entry.data)
		break
	}
	return nil
}

func (m *Manager) releaseRoomAttachments(r *room) {
	m.attachmentBytes -= r.attachmentBytes
	r.attachmentBytes = 0
	r.attachments = nil
}
