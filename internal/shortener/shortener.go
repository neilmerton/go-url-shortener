// Package shortener contains the pure logic for generating and validating
// short codes and target URLs. It has no database dependency.
package shortener

import (
	"crypto/rand"
	"errors"
	"net/url"
	"regexp"
)

const (
	codeAlphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	codeLength   = 7

	minAliasLength = 3
	maxAliasLength = 32
)

var aliasPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

var (
	ErrInvalidURL   = errors.New("url must be an absolute http or https URL")
	ErrInvalidAlias = errors.New("alias must be 3-32 characters of letters, digits, underscore, or hyphen")
)

// GenerateCode returns a random base62 short code of a fixed length.
func GenerateCode() (string, error) {
	b := make([]byte, codeLength)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i, v := range b {
		b[i] = codeAlphabet[int(v)%len(codeAlphabet)]
	}
	return string(b), nil
}

// ValidateURL ensures the target URL is absolute and uses http or https.
func ValidateURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return ErrInvalidURL
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return ErrInvalidURL
	}
	if u.Host == "" {
		return ErrInvalidURL
	}
	return nil
}

// ValidateAlias ensures a caller-supplied custom short code is well-formed.
func ValidateAlias(alias string) error {
	if len(alias) < minAliasLength || len(alias) > maxAliasLength {
		return ErrInvalidAlias
	}
	if !aliasPattern.MatchString(alias) {
		return ErrInvalidAlias
	}
	return nil
}
