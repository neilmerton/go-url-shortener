// Package linksvc orchestrates creating a short link: validating input and
// choosing between a caller-supplied alias or a generated code. It is shared
// by the JSON API and the web UI so the two don't duplicate this logic.
package linksvc

import (
	"context"
	"errors"

	"github.com/neilmerton/go-url-shortener/internal/shortener"
	"github.com/neilmerton/go-url-shortener/internal/store"
)

const maxGenerateAttempts = 5

// CreateLink validates longURL (and customCode, if provided) and creates the
// link. Callers should check the returned error against
// shortener.ErrInvalidURL, shortener.ErrInvalidAlias, and
// store.ErrDuplicateCode to map it to their own response format.
func CreateLink(ctx context.Context, s *store.Store, longURL, customCode string) (store.Link, error) {
	if err := shortener.ValidateURL(longURL); err != nil {
		return store.Link{}, err
	}

	if customCode != "" {
		if err := shortener.ValidateAlias(customCode); err != nil {
			return store.Link{}, err
		}
		return s.CreateLink(ctx, customCode, longURL)
	}

	return createWithGeneratedCode(ctx, s, longURL)
}

// createWithGeneratedCode retries a handful of times on random short code
// collisions, which are rare given the code space but possible.
func createWithGeneratedCode(ctx context.Context, s *store.Store, longURL string) (store.Link, error) {
	var lastErr error
	for attempt := 0; attempt < maxGenerateAttempts; attempt++ {
		code, err := shortener.GenerateCode()
		if err != nil {
			return store.Link{}, err
		}

		link, err := s.CreateLink(ctx, code, longURL)
		if err == nil {
			return link, nil
		}
		if !errors.Is(err, store.ErrDuplicateCode) {
			return store.Link{}, err
		}
		lastErr = err
	}
	return store.Link{}, lastErr
}
