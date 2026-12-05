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

	"github.com/ppp16bit/descompila/backend/internal/execution"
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
	InVoice      bool
	ConnectionID string
	UserID       string
	IsCreator    bool
}

type RoomState struct {
	Identity
	Record             Record
	Participants       []Participant
	Attachments        []Attachment
	AttachmentCapacity AttachmentCapacity
}

type WorkspaceSnapshot struct {
	Room      RoomState
	Inputs    Inputs
	Execution *ExecutionStatus
}
type member struct {
	id, name, color string
	userID          string
	token           [32]byte
	session         [32]byte
	disconnectedAt  time.Time
	current         *Connection
	messageRate     *rate.Limiter
	messageWaits    int
}

type room struct {
	identity        Identity
	record          Record
	guestCreatorID  string
	doc             *Document
	members         map[string]*member
	emptyAt         time.Time
	inputs          []string
	inputsRevision  uint64
	execution       *roomExecution
	pastExecutions  []RoomExecution
	messages        []Message
	messageIDs      map[messageKey]int
	messageBytes    int
	messagesChanged chan struct{}
	board           Board
	attachments     []attachmentEntry
	attachmentBytes int
	voice           map[string]*VoicePeer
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
	voiceSockets     int
	attachmentBytes  int
	workers          sync.WaitGroup
	activeExecutions int
	executionBudget  *execution.Budget
	executionTimeout time.Duration
	messageWaits     int
}

func NewManager() *Manager {
	return NewManagerWithExecutionBudget(execution.NewBudget(execution.MaxConcurrentRuns))
}

func NewManagerWithExecutionBudget(budget *execution.Budget) *Manager {
	m := newManager(time.Now)
	m.executionBudget = budget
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
	return &Manager{rooms: map[string]*room{}, codes: map[string]string{}, now: now, stop: make(chan struct{}), done: make(chan struct{}), executionTimeout: execution.RunTimeout}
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
	identity, _, err := m.createRoom(ctx, ownerID, options, nil)
	return identity, err
}

func (m *Manager) CreateJoinedRoom(ctx context.Context, ownerID string, options CreateOptions, name, sessionToken string, checkSession func() error) (Identity, Membership, error) {
	name, err := participantName(name)
	if err != nil {
		return Identity{}, Membership{}, err
	}
	return m.createRoom(ctx, ownerID, options, &roomAdmission{name, sessionToken, checkSession})
}

type roomAdmission struct {
	name, sessionToken string
	checkSession       func() error
}

func (m *Manager) createRoom(ctx context.Context, ownerID string, options CreateOptions, creator *roomAdmission) (Identity, Membership, error) {
	title, err := validateTitle(options.Title)
	if err != nil {
		return Identity{}, Membership{}, err
	}
	record := Record{Title: title, OwnerUserID: ownerID, State: "open"}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	if m.stopped {
		return Identity{}, Membership{}, ErrUnavailable
	}
	if err := ctx.Err(); err != nil {
		return Identity{}, Membership{}, err
	}
	if len(m.rooms) >= MaxRooms {
		return Identity{}, Membership{}, ErrLimit
	}
	for tries := 0; tries < 32; tries++ {
		id, err := randomID(16)
		if err != nil {
			return Identity{}, Membership{}, err
		}
		code, err := randomID(6)
		if err != nil {
			return Identity{}, Membership{}, err
		}
		instance, err := randomID(16)
		if err != nil {
			return Identity{}, Membership{}, err
		}
		code = strings.ToUpper(code)
		if m.rooms[id] != nil || m.codes[code] != "" {
			continue
		}
		identity := Identity{id, code, instance}
		record.ID, record.InstanceID, record.CreatedAt = id, instance, m.now().UTC()
		created := &room{identity: identity, record: record, doc: NewDocument(), members: map[string]*member{}, emptyAt: m.now(), messagesChanged: make(chan struct{})}
		var membership Membership
		if creator != nil {
			membership, err = m.joinLocked(created, creator.name, ownerID, creator.sessionToken, creator.checkSession)
			if err != nil {
				created.doc.Close()
				return Identity{}, Membership{}, err
			}
			if ownerID == "" {
				created.guestCreatorID = membership.ParticipantID
			}
		}
		m.rooms[id] = created
		m.codes[code] = id
		return identity, membership, nil
	}
	return Identity{}, Membership{}, ErrUnavailable
}

func (m *Manager) Join(code, name string) (Membership, error) {
	return m.join(code, name, "", "", nil)
}

// JoinAccount receives an identity established by server infrastructure. Guest
// memberships never acquire an account by a matching display name.
func (m *Manager) JoinAccount(code, userID, name, sessionToken string, checkSession func() error) (Membership, error) {
	if userID == "" {
		return Membership{}, ErrAccount
	}
	return m.join(code, name, userID, sessionToken, checkSession)
}

func participantName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 100 {
		return "", ErrName
	}
	return name, nil
}

func (m *Manager) join(code, name, userID, sessionToken string, checkSession func() error) (Membership, error) {
	name, err := participantName(name)
	if err != nil {
		return Membership{}, err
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
	return m.joinLocked(r, name, userID, sessionToken, checkSession)
}

func (m *Manager) joinLocked(r *room, name, userID, sessionToken string, checkSession func() error) (Membership, error) {
	var previous *member
	if userID != "" {
		for _, existing := range r.members {
			if existing.userID == userID {
				previous = existing
				break
			}
		}
	}
	if previous == nil && len(r.members) >= MaxParticipants {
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
	// Serialize admission with LeaveSession so a revoked session cannot
	// replace a valid member or reappear after logout.
	if checkSession != nil {
		if err := checkSession(); err != nil {
			return Membership{}, err
		}
	}
	color := nextColor(r)
	if previous != nil {
		color = previous.color
		removeMember(r, previous)
	}
	entry := &member{id: id, name: name, color: color, userID: userID, token: sha256.Sum256([]byte(token)), disconnectedAt: m.now()}
	if sessionToken != "" {
		entry.session = sha256.Sum256([]byte(sessionToken))
	}
	r.members[id] = entry
	if !r.emptyAt.IsZero() {
		r.emptyAt = m.now()
	}
	return Membership{RoomID: r.identity.RoomID, InstanceID: r.identity.InstanceID, ParticipantID: id,
		ResumeToken: token, Name: name, Color: color, UserID: userID}, nil
}

func nextColor(r *room) string {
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
	return color
}

// CheckAccount validates the immutable account binding, in addition to the
// participation token. A guest remains a guest even when the caller signs in.
func (m *Manager) CheckAccount(id, token, userID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	_, member, err := m.accountMemberLocked(id, token, userID)
	if err != nil {
		return false, err
	}
	return member.userID != "", nil
}

func (m *Manager) accountMemberLocked(id, token, userID string) (*room, *member, error) {
	r, p, err := m.credentialLocked(id, token)
	if err != nil {
		return nil, nil, err
	}
	if p.userID != "" && p.userID != userID {
		return nil, nil, ErrAccount
	}
	return r, p, nil
}

func (m *Manager) openAccountMemberLocked(id, token, userID string) (*room, *member, error) {
	r, p, err := m.accountMemberLocked(id, token, userID)
	if err != nil {
		return nil, nil, err
	}
	if r.record.State != "open" {
		return nil, nil, ErrClosed
	}
	return r, p, nil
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

func (m *Manager) GetWorkspace(id, token, userID string) (WorkspaceSnapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweepLocked(m.now())
	r, actor, err := m.accountMemberLocked(id, token, userID)
	if err != nil {
		return WorkspaceSnapshot{}, err
	}
	return WorkspaceSnapshot{
		Room: r.stateFor(actor), Inputs: Inputs{r.inputsRevision, copyInputs(r.inputs)},
		Execution: r.currentExecution(),
	}, nil
}

func (r *room) stateFor(actor *member) RoomState {
	participants := make([]Participant, 0, len(r.members))
	for _, p := range r.members {
		connection := ""
		connected := p.current != nil && !p.current.Peer.stopped()
		if connected {
			connection = p.current.ID
		}
		participants = append(participants, Participant{ID: p.id, Name: p.name, Color: p.color,
			Connected: connected, InVoice: r.voice[p.id] != nil, ConnectionID: connection,
			UserID: p.userID, IsCreator: isRoomCreator(r, p)})
	}
	state := RoomState{
		Identity: r.identity, Record: copyRecord(r.record), Participants: participants,
		Attachments: roomAttachments(r, actor),
	}
	if r.record.State == "open" {
		state.AttachmentCapacity = r.attachmentCapacity()
	}
	return state
}

func isRoomCreator(r *room, p *member) bool {
	return p.id == r.guestCreatorID || (p.userID != "" && p.userID == r.record.OwnerUserID)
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
	m.leaveLocked(r, p)
	return nil
}

// LeaveSession retires only memberships created by the session that ended.
func (m *Manager) LeaveSession(token string) {
	if token == "" {
		return
	}
	hash := sha256.Sum256([]byte(token))
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rooms {
		for _, p := range r.members {
			if p.session == hash {
				m.leaveLocked(r, p)
				break
			}
		}
	}
}

func removeMember(r *room, p *member) {
	if peer := r.voice[p.id]; peer != nil {
		dropVoicePeer(r, peer, false)
		publishVoiceRoster(r)
	}
	if p.current != nil {
		r.doc.Remove(p.current.Peer)
	}
	delete(r.members, p.id)
	notifyMessagesLocked(r)
}

func (m *Manager) leaveLocked(r *room, p *member) {
	removeMember(r, p)
	if len(r.members) == 0 {
		m.discardLocked(r, "room_empty")
		return
	}
	m.markEmpty(r)
}

func (m *Manager) discardLocked(r *room, reason string) {
	m.releaseRoomAttachments(r)
	closeVoiceCall(r)
	notifyMessagesLocked(r)
	cancelExecution(r, reason)
	r.doc.Close()
	delete(m.codes, r.identity.AccessCode)
	delete(m.rooms, r.identity.RoomID)
}

func (m *Manager) sweep() { m.mu.Lock(); defer m.mu.Unlock(); m.sweepLocked(m.now()) }

func (m *Manager) sweepLocked(now time.Time) {
	for _, r := range m.rooms {
		if !r.emptyAt.IsZero() && now.Sub(r.emptyAt) >= EmptyTTL {
			m.discardLocked(r, "room_expired")
			continue
		}
		for _, p := range r.members {
			if p.current == nil && now.Sub(p.disconnectedAt) >= ResumeTTL {
				m.leaveLocked(r, p)
			}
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
		m.discardLocked(r, "server_shutdown")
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
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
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
