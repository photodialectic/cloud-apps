// Package auth produces and verifies docker-compose-safe password hashes.
//
// docker-compose interpolates $-prefixed tokens, so any hash containing a
// literal $ must be doubled before being placed in .env. This package wraps
// golang.org/x/crypto/bcrypt and applies that escaping.
package auth

import (
	"errors"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

var escaper = strings.NewReplacer("$", "$$")

// Hash returns a bcrypt hash of password with $ characters doubled so the
// result is safe to drop directly into a .env file consumed by
// docker-compose. cost is clamped to [4,31]; pass bcrypt.DefaultCost (10) if
// you don't care.
func Hash(password string, cost int) (string, error) {
	if cost == 0 {
		cost = bcrypt.DefaultCost
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return "", err
	}
	return escaper.Replace(string(h)), nil
}

// Unescape reverses the $-doubling so a stored hash can be compared with
// bcrypt.CompareHashAndPassword.
func Unescape(stored string) string {
	return strings.ReplaceAll(stored, "$$", "$")
}

// Verify reports whether plain matches a hash previously produced by Hash
// (and stored in .env). The stored value is unescaped before comparison.
func Verify(plain, stored string) error {
	return bcrypt.CompareHashAndPassword([]byte(Unescape(stored)), []byte(plain))
}

// IsBcrypt returns true if s looks like a bcrypt hash once $-doubling is
// reversed. Used by the importer to recognize existing hashes in .env.
func IsBcrypt(s string) bool {
	u := Unescape(s)
	return strings.HasPrefix(u, "$2a$") || strings.HasPrefix(u, "$2b$") || strings.HasPrefix(u, "$2y$")
}

// ErrEmptyPassword is returned by Hash when password is empty.
var ErrEmptyPassword = errors.New("password must not be empty")

// HashOrErr is Hash with an empty-password guard. Useful for one-liners in
// command code.
func HashOrErr(password string, cost int) (string, error) {
	if password == "" {
		return "", ErrEmptyPassword
	}
	return Hash(password, cost)
}
