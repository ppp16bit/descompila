package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

type Service struct {
	store        Store
	now          func() time.Time
	passwordWork chan struct{}
}

func NewService(store Store) *Service {
	return &Service{store: store, now: time.Now, passwordWork: make(chan struct{}, 2)}
}

func (s *Service) Register(ctx context.Context, name, password string, role Role) (User, error) {
	name, key, err := normalizeName(name)
	if err != nil {
		return User{}, err
	}
	if !validPassword(password) {
		return User{}, ErrPassword
	}
	if role != RoleStudent && role != RoleTeacher {
		return User{}, ErrRole
	}
	if err := s.acquire(ctx); err != nil {
		return User{}, err
	}
	defer s.release()
	encoded, err := hashPassword(password)
	if err != nil {
		return User{}, fmt.Errorf("proteger credencial: %w", err)
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return User{}, fmt.Errorf("gerar usuário: %w", err)
	}
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	user := User{
		ID:   fmt.Sprintf("%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:]),
		Name: name, Role: role, CreatedAt: s.now().UTC(),
	}
	if err := s.store.CreateUser(ctx, NewUser{User: user, NameKey: key, PasswordHash: encoded}); err != nil {
		return User{}, err
	}
	return user, nil
}

// Login issues a new random token and revokes the browser's previous session
// atomically with its insertion. The token is delivered only to the HTTP cookie.
func (s *Service) Login(ctx context.Context, name, password, previousToken string) (Session, string, error) {
	_, key, err := normalizeName(name)
	if err != nil || !validPassword(password) {
		return Session{}, "", ErrCredentials
	}
	if err := s.acquire(ctx); err != nil {
		return Session{}, "", err
	}
	defer s.release()
	credentials, err := s.store.FindCredentials(ctx, key)
	missing := errors.Is(err, ErrCredentials)
	if err != nil && !missing {
		return Session{}, "", err
	}
	encoded := credentials.PasswordHash
	if missing {
		encoded = dummyPasswordHash
	}
	matched, err := verifyPassword(password, encoded)
	if err != nil {
		return Session{}, "", err
	}
	if missing || !matched {
		return Session{}, "", ErrCredentials
	}
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return Session{}, "", fmt.Errorf("gerar sessão: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(random[:])
	now := s.now().UTC().Truncate(time.Second)
	session := Session{User: credentials.User, ExpiresAt: now.Add(SessionLifetime)}
	if err := s.store.CreateSession(ctx, NewSession{
		UserID: credentials.User.ID, TokenHash: tokenHash(token), PreviousHash: tokenHash(previousToken),
		CreatedAt: now, ExpiresAt: session.ExpiresAt,
	}); err != nil {
		return Session{}, "", err
	}
	return session, token, nil
}

func (s *Service) Current(ctx context.Context, token string) (Session, error) {
	if hash := tokenHash(token); hash != "" {
		return s.store.FindSession(ctx, hash, s.now().UTC())
	}
	return Session{}, ErrSession
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if hash := tokenHash(token); hash != "" {
		return s.store.RevokeSession(ctx, hash)
	}
	return nil
}

func normalizeName(name string) (string, string, error) {
	if !utf8.ValidString(name) || len(name) > 4096 {
		return "", "", ErrName
	}
	name = norm.NFC.String(strings.TrimSpace(name))
	if name == "" || utf8.RuneCountInString(name) > 100 || strings.ContainsFunc(name, unicode.IsControl) {
		return "", "", ErrName
	}
	return name, cases.Fold().String(name), nil
}

func validPassword(password string) bool {
	if !utf8.ValidString(password) || len(password) > 4*MaxPasswordCharacters {
		return false
	}
	length := utf8.RuneCountInString(password)
	return length >= MinPasswordCharacters && length <= MaxPasswordCharacters
}

func tokenHash(token string) string {
	if len(token) != 43 {
		return ""
	}
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(decoded) != 32 || base64.RawURLEncoding.EncodeToString(decoded) != token {
		return ""
	}
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

func (s *Service) acquire(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case s.passwordWork <- struct{}{}:
		return nil
	default:
		return ErrBusy
	}
}

func (s *Service) release() { <-s.passwordWork }
