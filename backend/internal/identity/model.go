// Package identity owns accounts and revocable sessions. A self-declared profile
// role is presentation data, not proof of authority over a class or resource.
package identity

import (
	"context"
	"errors"
	"time"
)

type Role string

const (
	RoleStudent           Role = "aluno"
	RoleTeacher           Role = "professor"
	SessionLifetime            = 12 * time.Hour
	MaxSessionsPerUser         = 10
	MinPasswordCharacters      = 15
	MaxPasswordCharacters      = 128
)

var (
	ErrName        = errors.New("nome inválido")
	ErrPassword    = errors.New("senha inválida")
	ErrRole        = errors.New("identificação de perfil inválida")
	ErrNameTaken   = errors.New("nome de acesso em uso")
	ErrCredentials = errors.New("nome ou senha inválidos")
	ErrSession     = errors.New("sessão inválida ou expirada")
	ErrBusy        = errors.New("serviço de credenciais ocupado")
)

type User struct {
	ID        string
	Name      string
	Role      Role
	CreatedAt time.Time
}

type Session struct {
	User      User
	ExpiresAt time.Time
}

type Credentials struct {
	User         User
	PasswordHash string `json:"-"`
}

type NewUser struct {
	User         User
	NameKey      string
	PasswordHash string `json:"-"`
}

type NewSession struct {
	UserID       string
	TokenHash    string `json:"-"`
	PreviousHash string `json:"-"`
	CreatedAt    time.Time
	ExpiresAt    time.Time
}

type Store interface {
	CreateUser(context.Context, NewUser) error
	FindCredentials(context.Context, string) (Credentials, error)
	CreateSession(context.Context, NewSession) error
	FindSession(context.Context, string, time.Time) (Session, error)
	RevokeSession(context.Context, string) error
}
