package identity

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

const MaxProfilePhotoBytes = 2 << 20

var (
	ErrProfileDescription  = errors.New("descrição de perfil inválida")
	ErrProfilePhotoMissing = errors.New("foto de perfil indisponível")
)

type Profile struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	PhotoVersion string `json:"photoVersion"`
}

func (s *SQLiteStore) GetProfile(ctx context.Context, userID string) (Profile, error) {
	var profile Profile
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(NULLIF(p.display_name, ''), u.name),
        COALESCE(p.description, ''), COALESCE(p.photo_version, '')
        FROM users u LEFT JOIN user_profiles p ON p.user_id = u.id WHERE u.id = ?`, userID).
		Scan(&profile.Name, &profile.Description, &profile.PhotoVersion)
	return profile, err
}

func (s *SQLiteStore) PutProfile(ctx context.Context, userID, name, description string) (Profile, error) {
	displayName, _, err := normalizeName(name)
	if err != nil {
		return Profile{}, err
	}
	if !utf8.ValidString(description) || utf8.RuneCountInString(description) > 280 ||
		strings.ContainsFunc(description, func(char rune) bool {
			return unicode.IsControl(char) && char != '\n' && char != '\r' && char != '\t'
		}) {
		return Profile{}, ErrProfileDescription
	}
	profile := Profile{Name: displayName, Description: description}
	err = s.db.QueryRowContext(ctx, `INSERT INTO user_profiles (user_id, display_name, description) VALUES (?, ?, ?)
        ON CONFLICT (user_id) DO UPDATE SET display_name = excluded.display_name, description = excluded.description
        RETURNING photo_version`, userID, displayName, description).Scan(&profile.PhotoVersion)
	return profile, err
}

func (s *SQLiteStore) GetProfilePhoto(ctx context.Context, userID, version string) ([]byte, string, error) {
	var data []byte
	var mediaType string
	err := s.db.QueryRowContext(ctx, `SELECT photo, photo_mime FROM user_profiles
        WHERE user_id = ? AND photo_version = ? AND photo IS NOT NULL`, userID, version).Scan(&data, &mediaType)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", ErrProfilePhotoMissing
	}
	return data, mediaType, err
}

func (s *SQLiteStore) PutProfilePhoto(ctx context.Context, userID, mediaType string, data []byte) (string, error) {
	var revision [12]byte
	if _, err := rand.Read(revision[:]); err != nil {
		return "", err
	}
	version := hex.EncodeToString(revision[:])
	_, err := s.db.ExecContext(ctx, `INSERT INTO user_profiles (user_id, photo, photo_mime, photo_version) VALUES (?, ?, ?, ?)
        ON CONFLICT (user_id) DO UPDATE SET photo = excluded.photo,
        photo_mime = excluded.photo_mime, photo_version = excluded.photo_version`, userID, data, mediaType, version)
	return version, err
}
