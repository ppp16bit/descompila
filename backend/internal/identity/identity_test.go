package identity

import (
	"context"
	"encoding/base64"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ppp16bit/tcc-project/backend/internal/database"
)

const testPassword = "uma senha longa <3"

func newTestService(t *testing.T) (*Service, *database.SQLite, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "accounts.db")
	db, err := database.OpenSQLite(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return NewService(NewSQLite(db)), db, path
}

func mustRegister(t *testing.T, s *Service, name string, role Role) User {
	t.Helper()
	user, err := s.Register(t.Context(), name, testPassword, role)
	if err != nil {
		t.Fatal(err)
	}
	return user
}

func TestPasswordHashesHaveRandomSaltAndExactVerification(t *testing.T) {
	password := "  espaços e ❤ 日本  "
	first, err := hashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	second, err := hashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if first == second || strings.Contains(first, password) || !strings.HasPrefix(first, passwordPrefix) {
		t.Fatal("password salt or encoding is invalid")
	}
	for _, value := range []struct {
		password string
		want     bool
	}{
		{password, true}, {strings.TrimSpace(password), false}, {password + "x", false},
	} {
		got, err := verifyPassword(value.password, first)
		if err != nil || got != value.want {
			t.Fatalf("match=%v err=%v", got, err)
		}
	}
	for _, hash := range []string{"", "plaintext", "pbkdf2-sha256$999999999$bad$bad", passwordPrefix + "broken", passwordPrefix + "AA$AA"} {
		if _, err := verifyPassword(password, hash); err == nil {
			t.Fatal("corrupt hash accepted")
		}
	}
}

func TestRegistrationValidationAndCanonicalNames(t *testing.T) {
	s, db, _ := newTestService(t)
	for _, value := range []struct {
		name, password string
		role           Role
		want           error
	}{
		{"", testPassword, RoleStudent, ErrName},
		{" \t ", testPassword, RoleStudent, ErrName},
		{"Nome\nOutra linha", testPassword, RoleStudent, ErrName},
		{strings.Repeat("á", 101), testPassword, RoleStudent, ErrName},
		{"\xff", testPassword, RoleStudent, ErrName},
		{"Nome", strings.Repeat("a", MinPasswordCharacters-1), RoleStudent, ErrPassword},
		{"Nome", strings.Repeat("❤", MaxPasswordCharacters+1), RoleStudent, ErrPassword},
		{"Nome", "\xff" + testPassword, RoleStudent, ErrPassword},
		{"Nome", testPassword, "admin", ErrRole},
	} {
		if _, err := s.Register(t.Context(), value.name, value.password, value.role); !errors.Is(err, value.want) {
			t.Fatalf("expected %v, got %v", value.want, err)
		}
	}
	user := mustRegister(t, s, "  Joa\u0303o  ", RoleTeacher)
	if user.Name != "João" || user.Role != RoleTeacher || len(user.ID) != 36 || user.ID[14] != '4' {
		t.Fatalf("user=%+v", user)
	}
	if _, err := s.Register(t.Context(), "JOÃO", testPassword, RoleStudent); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("canonical duplicate err=%v", err)
	}
	_, token, err := s.Login(t.Context(), " joa\u0303o ", testPassword, "")
	if err != nil || token == "" {
		t.Fatalf("canonical login err=%v", err)
	}
	var count int
	if err := db.SQL().QueryRow("SELECT count(*) FROM users").Scan(&count); err != nil || count != 1 {
		t.Fatalf("count=%d err=%v", count, err)
	}
	if !validPassword(strings.Repeat("❤", MaxPasswordCharacters)) {
		t.Fatal("Unicode password length was counted as bytes")
	}
}

func TestSessionsPersistIsolateRotateExpireAndRevoke(t *testing.T) {
	s, db, path := newTestService(t)
	ana := mustRegister(t, s, "Ana", RoleStudent)
	pedro := mustRegister(t, s, "Pedro", RoleTeacher)
	first, tokenA, err := s.Login(t.Context(), "ANA", testPassword, "")
	if err != nil || first.User.ID != ana.ID {
		t.Fatal(first, err)
	}
	second, tokenB, err := s.Login(t.Context(), "Pedro", testPassword, "")
	if err != nil || second.User.ID != pedro.ID || tokenA == tokenB {
		t.Fatal(second, err)
	}
	var passwordHash, savedTokenHash string
	if err := db.SQL().QueryRow("SELECT password_hash FROM users WHERE id = ?", ana.ID).Scan(&passwordHash); err != nil {
		t.Fatal(err)
	}
	if err := db.SQL().QueryRow("SELECT token_hash FROM user_sessions WHERE user_id = ?", ana.ID).Scan(&savedTokenHash); err != nil {
		t.Fatal(err)
	}
	if passwordHash == testPassword || !strings.HasPrefix(passwordHash, passwordPrefix) || savedTokenHash != tokenHash(tokenA) || savedTokenHash == tokenA {
		t.Fatal("stored credentials are not protected")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := database.OpenSQLite(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	s = NewService(NewSQLite(reopened))
	got, err := s.Current(t.Context(), tokenA)
	if err != nil || got.User != ana || !got.ExpiresAt.Equal(first.ExpiresAt) {
		t.Fatal(got, err)
	}
	_, rotated, err := s.Login(t.Context(), "Ana", testPassword, tokenA)
	if err != nil || rotated == tokenA {
		t.Fatal(err)
	}
	if _, err := s.Current(t.Context(), tokenA); !errors.Is(err, ErrSession) {
		t.Fatal("old token survived login rotation", err)
	}
	if err := s.Logout(t.Context(), rotated); err != nil {
		t.Fatal(err)
	}
	if err := s.Logout(t.Context(), rotated); err != nil {
		t.Fatal("logout must be idempotent", err)
	}
	if _, err := s.Current(t.Context(), rotated); !errors.Is(err, ErrSession) {
		t.Fatal("revoked session accepted", err)
	}
	if got, err := s.Current(t.Context(), tokenB); err != nil || got.User != pedro {
		t.Fatal("another user was affected", got, err)
	}
	s.now = func() time.Time { return second.ExpiresAt.Add(-time.Second) }
	if _, err := s.Current(t.Context(), tokenB); err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return second.ExpiresAt }
	if _, err := s.Current(t.Context(), tokenB); !errors.Is(err, ErrSession) {
		t.Fatal("expiration boundary accepted", err)
	}
	for _, token := range []string{"", "invalid", strings.Repeat("a", 5000), tokenB[:42] + "!"} {
		if _, err := s.Current(t.Context(), token); !errors.Is(err, ErrSession) {
			t.Fatal("malformed token accepted", err)
		}
	}
}

func TestWrongAndMissingCredentialsHaveSameError(t *testing.T) {
	s, _, _ := newTestService(t)
	mustRegister(t, s, "Ana", RoleStudent)
	for _, value := range []struct{ name, password string }{
		{"Ana", "outra senha longa"}, {"Não existe", testPassword}, {"", testPassword}, {"Ana", "curta"},
	} {
		_, token, err := s.Login(t.Context(), value.name, value.password, "")
		if !errors.Is(err, ErrCredentials) || token != "" {
			t.Fatalf("token issued or wrong error: %v", err)
		}
	}
}

func TestSessionLimitCleanupAndAtomicFailure(t *testing.T) {
	s, db, _ := newTestService(t)
	user := mustRegister(t, s, "Ana", RoleStudent)
	store := NewSQLite(db)
	base := time.Now().UTC().Truncate(time.Second)
	var tokens []string
	for i := 0; i < MaxSessionsPerUser+2; i++ {
		var random [32]byte
		random[0] = byte(i + 1)
		token := base64.RawURLEncoding.EncodeToString(random[:])
		tokens = append(tokens, token)
		now := base.Add(time.Duration(i) * time.Second)
		if err := store.CreateSession(t.Context(), NewSession{
			UserID: user.ID, TokenHash: tokenHash(token), CreatedAt: now, ExpiresAt: now.Add(SessionLifetime),
		}); err != nil {
			t.Fatal(err)
		}
	}
	s.now = func() time.Time { return base.Add(time.Minute) }
	for i, token := range tokens {
		_, err := s.Current(t.Context(), token)
		if i < 2 && !errors.Is(err, ErrSession) || i >= 2 && err != nil {
			t.Fatalf("session %d err=%v", i, err)
		}
	}
	now := base.Add(time.Minute)
	if err := store.CreateSession(t.Context(), NewSession{
		UserID: "nonexistent", TokenHash: "failure", PreviousHash: tokenHash(tokens[2]), CreatedAt: now, ExpiresAt: now.Add(SessionLifetime),
	}); err == nil {
		t.Fatal("foreign key violation was accepted")
	}
	if _, err := s.Current(t.Context(), tokens[2]); err != nil {
		t.Fatal("rollback lost the previous session", err)
	}
	now = base.Add(2 * SessionLifetime)
	if err := store.CreateSession(t.Context(), NewSession{UserID: user.ID, TokenHash: "new", CreatedAt: now, ExpiresAt: now.Add(SessionLifetime)}); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.SQL().QueryRow("SELECT count(*) FROM user_sessions").Scan(&count); err != nil || count != 1 {
		t.Fatalf("expired session cleanup count=%d err=%v", count, err)
	}
	if _, err := db.SQL().Exec("DELETE FROM users WHERE id = ?", user.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.SQL().QueryRow("SELECT count(*) FROM user_sessions").Scan(&count); err != nil || count != 0 {
		t.Fatal("account deletion retained sessions", count, err)
	}
}

func TestCredentialWorkIsBoundedAndHonorsCancellation(t *testing.T) {
	s, db, _ := newTestService(t)
	s.passwordWork <- struct{}{}
	s.passwordWork <- struct{}{}
	if _, err := s.Register(t.Context(), "Ana", testPassword, RoleStudent); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	if _, _, err := s.Login(t.Context(), "Ana", testPassword, ""); !errors.Is(err, ErrBusy) {
		t.Fatal(err)
	}
	<-s.passwordWork
	<-s.passwordWork
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.Register(ctx, "Ana", testPassword, RoleStudent); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, _, err := s.Login(ctx, "Ana", testPassword, ""); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	var count int
	if err := db.SQL().QueryRow("SELECT count(*) FROM users").Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}

func TestConcurrentCanonicalRegistrationAllowsExactlyOneUser(t *testing.T) {
	s, _, _ := newTestService(t)
	start := make(chan struct{})
	finished := make(chan error, 2)
	for _, name := range []string{"Ana", "ANA"} {
		go func() {
			<-start
			_, err := s.Register(t.Context(), name, testPassword, RoleStudent)
			finished <- err
		}()
	}
	close(start)
	first, second := <-finished, <-finished
	if !(first == nil && errors.Is(second, ErrNameTaken) || second == nil && errors.Is(first, ErrNameTaken)) {
		t.Fatalf("concurrent registration errors: %v %v", first, second)
	}
}
