package rooms

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/time/rate"
)

var (
	ErrNotFound    = errors.New("room not found")
	ErrCredential  = errors.New("invalid participation credential")
	ErrLimit       = errors.New("room quota exceeded")
	ErrUnavailable = errors.New("room unavailable")
	ErrName        = errors.New("invalid participant name")
	ErrAccount     = errors.New("participation belongs to a different account")
)

const EmptyTTL = 15 * time.Minute
const ResumeTTL = 5 * time.Minute

type Identity struct {
	RoomID     string
	AccessCode string
	InstanceID string
}

type Membership struct {
	RoomID        string
	InstanceID    string
	ParticipantID string
	ResumeToken   string
	Name          string
	Color         string
	UserID        string
}

type Participant struct {
	ID           string
	Name         string
	Color        string
	Connected    bool
	ConnectionID string
	UserID       string
}

type Snapshot struct {
	Identity
	Record       Record
	Participants []Participant
	Source       string
}
type member struct {
	id, name, color string
	userID          string
	token           [32]byte
	disconnectedAt  time.Time
	current         *Connection
	messageRate     *rate.Limiter
	messageWaits    int
}

type room struct {
	identity        Identity
	record          Record
	lastSource      string
	doc             *Document
	members         map[string]*member
	emptyAt         time.Time
	inputs          []string
	inputsRevision  uint64
	execution       *roomExecution
	messagesChanged chan struct{}
}

type Connection struct {
	ID            string
	RoomID        string
	ParticipantID string
	Peer          *Peer
	Document      *Document
}

type Manager struct {
	mu               sync.Mutex
	rooms            map[string]*room
	codes            map[string]string
	now              func() time.Time
	stopped          bool
	stop             chan struct{}
	done             chan struct{}
	sockets          sync.WaitGroup
	connections      int
	workers          sync.WaitGroup
	activeExecutions int
	executionTimeout time.Duration
	history          HistoryStore
	messages         MessageStore
	messageWaits     int
	storageErr       error
}

func NewManager() *Manager {
	return NewManagerWithHistory(nil)
}

func NewManagerWithHistory(history HistoryStore) *Manager {
	m := newManager(time.Now)
	m.history = history
	m.messages, _ = history.(MessageStore)
	go func() {
		defer close(m.done)
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				m.sweep()
			case <-m.stop:
				return
			}
		}
	}()
	return m
}

func newManager(now func() time.Time) *Manager {
	return &Manager{rooms: map[string]*room{}, codes: map[string]string{}, now: now, stop: make(chan struct{}), done: make(chan struct{}), executionTimeout: 2 * time.Second}
}

func randomID(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (m *Manager) Create() (Identity, error) {
	return m.CreateRoom(context.Background(), "", CreateOptions{})
}

func (m *Manager) CreateRoom(ctx context.Context, ownerID string, options CreateOptions) (Identity, error) {
	title, err := validateTitle(options.Title)
	if err != nil {
		return Identity{}, err
	}
	record := Record{Title: title, OwnerUserID: ownerID, State: "open"}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	if m.stopped {
		return Identity{}, ErrUnavailable
	}
	if m.storageErr != nil {
		return Identity{}, ErrStorage
	}
	if len(m.rooms) >= MaxRooms {
		return Identity{}, ErrLimit
	}
	for tries := 0; tries < 32; tries++ {
		id, err := randomID(16)
		if err != nil {
			return Identity{}, err
		}
		code, err := randomID(6)
		if err != nil {
			return Identity{}, err
		}
		instance, err := randomID(16)
		if err != nil {
			return Identity{}, err
		}
		code = strings.ToUpper(code)
		if m.rooms[id] != nil || m.codes[code] != "" {
			continue
		}
		identity := Identity{id, code, instance}
		record.ID, record.InstanceID, record.CreatedAt = id, instance, m.now().UTC()
		if m.history != nil {
			if err := m.history.CreateRoom(ctx, record); err != nil {
				return Identity{}, errors.Join(ErrStorage, err)
			}
		}
		m.rooms[id] = &room{identity: identity, record: record, doc: NewDocument(), members: map[string]*member{}, emptyAt: m.now(), messagesChanged: make(chan struct{})}
		m.codes[code] = id
		return identity, nil
	}
	return Identity{}, ErrUnavailable
}

func (m *Manager) Join(code, name string) (Membership, error) {
	return m.join(code, name, "")
}

// JoinAccount receives an identity established by server infrastructure. Guest
// memberships never acquire an account by a matching display name.
func (m *Manager) JoinAccount(code, userID, name string) (Membership, error) {
	if userID == "" {
		return Membership{}, ErrAccount
	}
	return m.join(code, name, userID)
}

func (m *Manager) join(code, name, userID string) (Membership, error) {
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 100 {
		return Membership{}, ErrName
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	if m.stopped {
		return Membership{}, ErrUnavailable
	}
	r := m.rooms[m.codes[strings.ToUpper(strings.TrimSpace(code))]]
	if r == nil {
		return Membership{}, ErrNotFound
	}
	if r.record.State != "open" {
		return Membership{}, ErrClosed
	}
	if len(r.members) >= MaxParticipants {
		return Membership{}, ErrLimit
	}
	id, err := randomID(16)
	if err != nil {
		return Membership{}, err
	}
	token, err := randomID(32)
	if err != nil {
		return Membership{}, err
	}
	// A repeated random identity never overwrites an existing participation.
	if r.members[id] != nil {
		return Membership{}, ErrUnavailable
	}
	colors := []string{"#0672c8", "#bd2763", "#267a42", "#8054ae", "#ae5b00", "#007b7b", "#784d37", "#555555"}
	color := colors[0]
	for _, candidate := range colors {
		used := false
		for _, existing := range r.members {
			if existing.color == candidate {
				used = true
				break
			}
		}
		if !used {
			color = candidate
			break
		}
	}
	r.members[id] = &member{id: id, name: name, color: color, userID: userID, token: sha256.Sum256([]byte(token)), disconnectedAt: m.now()}
	if !r.emptyAt.IsZero() {
		r.emptyAt = m.now()
	}
	return Membership{RoomID: r.identity.RoomID, InstanceID: r.identity.InstanceID, ParticipantID: id,
		ResumeToken: token, Name: name, Color: color, UserID: userID}, nil
}

// CheckAccount validates the immutable account binding, in addition to the
// participation token. A guest remains a guest even when the caller signs in.
func (m *Manager) CheckAccount(id, token, userID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	_, member, err := m.credentialLocked(id, token)
	if err != nil {
		return false, err
	}
	if member.userID != "" && member.userID != userID {
		return false, ErrAccount
	}
	return member.userID != "", nil
}

func (m *Manager) authorizedLocked(id, token string) (*room, *member, error) {
	r, member, err := m.credentialLocked(id, token)
	if err != nil {
		return nil, nil, err
	}
	if r.record.State != "open" {
		return nil, nil, ErrClosed
	}
	return r, member, nil
}

func (m *Manager) credentialLocked(id, token string) (*room, *member, error) {
	if m.stopped {
		return nil, nil, ErrUnavailable
	}
	r := m.rooms[id]
	if r == nil {
		return nil, nil, ErrNotFound
	}
	hash := sha256.Sum256([]byte(token))
	for _, p := range r.members {
		if subtle.ConstantTimeCompare(p.token[:], hash[:]) == 1 {
			return r, p, nil
		}
	}
	return nil, nil, ErrCredential
}

func (m *Manager) Get(id, token string) (Snapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	r, _, err := m.credentialLocked(id, token)
	if err != nil {
		return Snapshot{}, err
	}
	participants := make([]Participant, 0, len(r.members))
	for _, p := range r.members {
		connection := ""
		connected := p.current != nil && !p.current.Peer.stopped()
		if connected {
			connection = p.current.ID
		}
		participants = append(participants, Participant{ID: p.id, Name: p.name, Color: p.color,
			Connected: connected, ConnectionID: connection, UserID: p.userID})
	}
	source := r.lastSource
	if r.record.State == "open" {
		source, err = r.doc.Source()
	}
	return Snapshot{Identity: r.identity, Record: copyRecord(r.record), Participants: participants, Source: source}, err
}

func (m *Manager) Connect(id, token string, clientID uint64) (*Connection, error) {
	if clientID == 0 || clientID > 1<<53-1 {
		return nil, ErrCredential
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	r, p, err := m.authorizedLocked(id, token)
	if err != nil {
		return nil, err
	}
	if m.connections >= MaxConnections {
		return nil, ErrLimit
	}
	connectionID, err := randomID(16)
	if err != nil {
		return nil, err
	}
	if p.current != nil {
		r.doc.Remove(p.current.Peer)
	}
	peer, err := r.doc.Add(p.id, p.name, p.color, clientID)
	if err != nil {
		return nil, err
	}
	c := &Connection{connectionID, id, p.id, peer, r.doc}
	p.current = c
	p.disconnectedAt = time.Time{}
	r.emptyAt = time.Time{}
	m.sockets.Add(1)
	m.connections++
	return c, nil
}

// Release must be called exactly once for each successful Connect, after its
// reader and writer have stopped. A late release never clears a newer socket.
func (m *Manager) Release(c *Connection) {
	defer m.sockets.Done()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.connections--
	c.Document.Remove(c.Peer)
	r := m.rooms[c.RoomID]
	if r == nil {
		return
	}
	p := r.members[c.ParticipantID]
	if p == nil || p.current != c {
		return
	}
	p.current = nil
	p.disconnectedAt = m.now()
	m.markEmpty(r)
}

func (m *Manager) markEmpty(r *room) {
	for _, p := range r.members {
		if p.current != nil {
			return
		}
	}
	if r.emptyAt.IsZero() {
		r.emptyAt = m.now()
	}
}

func (m *Manager) Leave(id, token string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	r, p, err := m.credentialLocked(id, token)
	if err != nil {
		return err
	}
	if p.current != nil {
		r.doc.Remove(p.current.Peer)
	}
	delete(r.members, p.id)
	notifyMessagesLocked(r)
	m.markEmpty(r)
	return nil
}

func (m *Manager) sweep() { m.mu.Lock(); defer m.mu.Unlock(); m.sweepLocked(m.now()) }

func (m *Manager) sweepLocked(now time.Time) {
	for id, r := range m.rooms {
		if !r.emptyAt.IsZero() && now.Sub(r.emptyAt) >= EmptyTTL {
			if r.record.State == "open" {
				m.persistEndLocked(r, "expired", "room_expired", now)
			}
			cancelExecution(r, "room_expired")
			r.doc.Close()
			delete(m.codes, r.identity.AccessCode)
			delete(m.rooms, id)
			continue
		}
		disconnected := 0
		for id, p := range r.members {
			if p.current == nil {
				disconnected++
				if now.Sub(p.disconnectedAt) >= ResumeTTL {
					delete(r.members, id)
				}
			}
		}
		// Total memberships are capped too; never accumulate unbounded offline IDs.
		if disconnected > MaxDisconnected {
			panic("disconnected membership invariant")
		}
	}
}

func (m *Manager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped {
		return
	}
	m.stopped = true
	close(m.stop)
	for _, r := range m.rooms {
		if r.record.State == "open" {
			m.persistEndLocked(r, "interrupted", "server_shutdown", m.now().UTC())
		}
		cancelExecution(r, "server_shutdown")
		r.doc.Close()
	}
}

func (m *Manager) Shutdown(ctx context.Context) error {
	m.Stop()
	select {
	case <-m.done:
	case <-ctx.Done():
		return ctx.Err()
	}
	finished := make(chan struct{})
	go func() { m.sockets.Wait(); m.workers.Wait(); close(finished) }()
	select {
	case <-finished:
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.storageErr
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Shutdown/expiry must still stop sockets and workers if storage fails. The
// error is retained for Shutdown; startup recovery handles unfinished records.
func (m *Manager) persistEndLocked(r *room, state, reason string, at time.Time) {
	if m.history != nil {
		ctx, cancel := storageContext()
		err := m.history.EndRoom(ctx, r.record.ID, state, reason, at)
		cancel()
		if err != nil {
			m.storageErr = errors.Join(m.storageErr, ErrStorage, err)
		}
	}
	m.endRoomLocked(r, state, reason, at)
}

// CheckLiveAccess is used before every socket message and on the periodic idle
// check. Database authorization happens before acquiring the document lock.
func (m *Manager) CheckLiveAccess(id, token string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	_, _, err := m.authorizedLocked(id, token)
	return err
}
