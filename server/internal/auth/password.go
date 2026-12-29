package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Password hashing uses PBKDF2-HMAC-SHA256 from the standard library, so a
// password sign-in needs no third-party dependency. The stored form carries its
// own parameters:
//
//	pbkdf2-sha256$<iterations>$<base64 salt>$<base64 derived key>
//
// which keeps hashes written under an older cost factor verifiable after the
// constant below is raised.
const (
	passwordHashScheme     = "pbkdf2-sha256"
	passwordHashIterations = 600_000
	passwordSaltBytes      = 16
	passwordKeyBytes       = 32

	// Caps the work a single stored hash can demand, so a row written by a
	// misconfigured or tampered writer cannot turn a sign-in into a CPU sink.
	maxPasswordHashIterations = 10_000_000
)

// Password length bounds. The minimum counts runes so a passphrase of
// non-ASCII characters is not rejected for its UTF-8 byte length; the maximum
// counts bytes because that is what PBKDF2 actually hashes.
const (
	MinPasswordLength = 8
	MaxPasswordLength = 128
)

var (
	ErrPasswordTooShort = fmt.Errorf("password must be at least %d characters", MinPasswordLength)
	ErrPasswordTooLong  = fmt.Errorf("password must be at most %d characters", MaxPasswordLength)
)

// ValidatePassword enforces the length policy shared by signup and reset.
func ValidatePassword(password string) error {
	if utf8.RuneCountInString(password) < MinPasswordLength {
		return ErrPasswordTooShort
	}
	if len(password) > MaxPasswordLength {
		return ErrPasswordTooLong
	}
	return nil
}

// HashPassword derives a new PBKDF2 digest with a fresh random salt.
func HashPassword(password string) (string, error) {
	salt := make([]byte, passwordSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, passwordHashIterations, passwordKeyBytes)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s$%d$%s$%s",
		passwordHashScheme,
		passwordHashIterations,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// VerifyPassword reports whether password matches the encoded digest. A
// malformed digest is a mismatch, not an error: callers answer every failed
// sign-in the same way, and a stored-hash problem must not become a
// distinguishable response.
func VerifyPassword(password, encoded string) bool {
	iterations, salt, want, err := parsePasswordHash(encoded)
	if err != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, iterations, len(want))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}

var errMalformedPasswordHash = errors.New("auth: malformed password hash")

func parsePasswordHash(encoded string) (iterations int, salt, key []byte, err error) {
	parts := strings.Split(strings.TrimSpace(encoded), "$")
	if len(parts) != 4 || parts[0] != passwordHashScheme {
		return 0, nil, nil, errMalformedPasswordHash
	}
	iterations, err = strconv.Atoi(parts[1])
	if err != nil || iterations < 1 || iterations > maxPasswordHashIterations {
		return 0, nil, nil, errMalformedPasswordHash
	}
	salt, err = base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil || len(salt) == 0 {
		return 0, nil, nil, errMalformedPasswordHash
	}
	key, err = base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil || len(key) == 0 {
		return 0, nil, nil, errMalformedPasswordHash
	}
	return iterations, salt, key, nil
}
