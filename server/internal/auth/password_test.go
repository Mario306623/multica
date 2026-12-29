package auth

import (
	"strings"
	"testing"
)

func TestHashPasswordRoundTrip(t *testing.T) {
	const password = "correct horse battery staple"

	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if strings.Contains(hash, password) {
		t.Fatalf("hash must not embed the password: %q", hash)
	}
	if !strings.HasPrefix(hash, passwordHashScheme+"$") {
		t.Fatalf("hash must carry its scheme prefix: %q", hash)
	}
	if !VerifyPassword(password, hash) {
		t.Fatal("VerifyPassword rejected the password it was derived from")
	}
	if VerifyPassword(password+"x", hash) {
		t.Fatal("VerifyPassword accepted a different password")
	}
}

func TestHashPasswordSaltsEveryHash(t *testing.T) {
	const password = "correct horse battery staple"

	first, err := HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	second, err := HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if first == second {
		t.Fatal("two hashes of the same password must differ")
	}
	if !VerifyPassword(password, first) || !VerifyPassword(password, second) {
		t.Fatal("both hashes must verify the same password")
	}
}

func TestValidatePasswordBounds(t *testing.T) {
	tests := []struct {
		name     string
		password string
		wantErr  error
	}{
		{"too short", strings.Repeat("a", MinPasswordLength-1), ErrPasswordTooShort},
		{"minimum length", strings.Repeat("a", MinPasswordLength), nil},
		{"maximum length", strings.Repeat("a", MaxPasswordLength), nil},
		{"too long", strings.Repeat("a", MaxPasswordLength+1), ErrPasswordTooLong},
		// The minimum counts runes, so a passphrase of multi-byte characters
		// must not be rejected for its UTF-8 byte length.
		{"multi-byte at minimum runes", strings.Repeat("密", MinPasswordLength), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidatePassword(tt.password); err != tt.wantErr {
				t.Fatalf("ValidatePassword = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

// A malformed stored digest is a mismatch, not an error: callers answer every
// failed sign-in the same way, so a storage problem must not become a
// distinguishable response.
func TestVerifyPasswordRejectsMalformedDigests(t *testing.T) {
	for _, encoded := range []string{
		"",
		"not-a-hash",
		"pbkdf2-sha256$0$c2FsdA$a2V5",
		"pbkdf2-sha256$600000$!!!$a2V5",
		"pbkdf2-sha256$600000$c2FsdA$!!!",
		"pbkdf2-sha256$600000$c2FsdA",
		"bcrypt$600000$c2FsdA$a2V5",
		"pbkdf2-sha256$" + strings.Repeat("9", 12) + "$c2FsdA$a2V5",
	} {
		if VerifyPassword("anything", encoded) {
			t.Fatalf("VerifyPassword accepted malformed digest %q", encoded)
		}
	}
}
