// Package store provides typed access to the links and clicks tables.
package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrDuplicateCode = errors.New("short code already exists")
)

type Link struct {
	ID        int64
	ShortCode string
	LongURL   string
	CreatedAt time.Time
}

type LinkStats struct {
	Link
	ClickCount    int64
	LastClickedAt *time.Time
}

type Store struct {
	pool *pgxpool.Pool
}

func New(ctx context.Context, databaseURL string) (*Store, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() {
	s.pool.Close()
}

func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// CreateLink inserts a new short link. It returns ErrDuplicateCode if
// shortCode is already taken, so callers can decide whether to retry with a
// new random code or surface a conflict for a caller-supplied alias.
func (s *Store) CreateLink(ctx context.Context, shortCode, longURL string) (Link, error) {
	const q = `
		INSERT INTO links (short_code, long_url)
		VALUES ($1, $2)
		RETURNING id, short_code, long_url, created_at`

	var l Link
	err := s.pool.QueryRow(ctx, q, shortCode, longURL).Scan(&l.ID, &l.ShortCode, &l.LongURL, &l.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Link{}, ErrDuplicateCode
		}
		return Link{}, err
	}
	return l, nil
}

func (s *Store) GetLinkByCode(ctx context.Context, shortCode string) (Link, error) {
	const q = `
		SELECT id, short_code, long_url, created_at
		FROM links
		WHERE short_code = $1`

	var l Link
	err := s.pool.QueryRow(ctx, q, shortCode).Scan(&l.ID, &l.ShortCode, &l.LongURL, &l.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Link{}, ErrNotFound
		}
		return Link{}, err
	}
	return l, nil
}

func (s *Store) RecordClick(ctx context.Context, linkID int64, referrer, userAgent string) error {
	const q = `
		INSERT INTO clicks (link_id, referrer, user_agent)
		VALUES ($1, NULLIF($2, ''), NULLIF($3, ''))`

	_, err := s.pool.Exec(ctx, q, linkID, referrer, userAgent)
	return err
}

// ListLinks returns every link with its click stats, most recently created
// first.
func (s *Store) ListLinks(ctx context.Context) ([]LinkStats, error) {
	const q = `
		SELECT l.id, l.short_code, l.long_url, l.created_at,
		       COUNT(c.id), MAX(c.clicked_at)
		FROM links l
		LEFT JOIN clicks c ON c.link_id = l.id
		GROUP BY l.id
		ORDER BY l.created_at DESC`

	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var stats []LinkStats
	for rows.Next() {
		var ls LinkStats
		if err := rows.Scan(&ls.ID, &ls.ShortCode, &ls.LongURL, &ls.CreatedAt, &ls.ClickCount, &ls.LastClickedAt); err != nil {
			return nil, err
		}
		stats = append(stats, ls)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return stats, nil
}

func (s *Store) GetLinkStats(ctx context.Context, shortCode string) (LinkStats, error) {
	const q = `
		SELECT l.id, l.short_code, l.long_url, l.created_at,
		       COUNT(c.id), MAX(c.clicked_at)
		FROM links l
		LEFT JOIN clicks c ON c.link_id = l.id
		WHERE l.short_code = $1
		GROUP BY l.id`

	var stats LinkStats
	err := s.pool.QueryRow(ctx, q, shortCode).Scan(
		&stats.ID, &stats.ShortCode, &stats.LongURL, &stats.CreatedAt,
		&stats.ClickCount, &stats.LastClickedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return LinkStats{}, ErrNotFound
		}
		return LinkStats{}, err
	}
	return stats, nil
}
