package store

import (
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/undie/undie/internal/domain"
)

// Store provides explicit PostgreSQL persistence using pgxpool.
type Store struct {
	pool      *pgxpool.Pool
	secretKey string
}

func New(pool *pgxpool.Pool, secretKey ...string) *Store {
	sk := ""
	if len(secretKey) > 0 {
		sk = secretKey[0]
	}
	return &Store{pool: pool, secretKey: sk}
}

func (s *Store) Pool() *pgxpool.Pool {
	return s.pool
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
