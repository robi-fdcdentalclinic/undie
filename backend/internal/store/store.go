package store

import (
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/undie/undie/internal/domain"
)

// Store provides explicit PostgreSQL persistence using pgxpool.
type Store struct {
	pool      *pgxpool.Pool
	readPool  *pgxpool.Pool
	secretKey string
}

func New(pool *pgxpool.Pool, secretKey ...string) *Store {
	sk := ""
	if len(secretKey) > 0 {
		sk = secretKey[0]
	}
	return &Store{pool: pool, secretKey: sk}
}

// WithReadPool configures an optional read-replica pool for dashboard and history queries.
func (s *Store) WithReadPool(readPool *pgxpool.Pool) *Store {
	s.readPool = readPool
	return s
}

func (s *Store) Pool() *pgxpool.Pool {
	return s.pool
}

// reader returns the read-replica pool when configured, falling back to the primary pool.
func (s *Store) reader() *pgxpool.Pool {
	if s.readPool != nil {
		return s.readPool
	}
	return s.pool
}

// escapeLike escapes PostgreSQL LIKE/ILIKE wildcards (%, _, \) so user input matches literally.
func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return domain.ErrConflict
		case "23503", "23514":
			return domain.ErrInvalidInput
		}
	}
	return err
}
