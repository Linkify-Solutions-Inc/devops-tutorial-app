// Package contacts is the application's one domain object. It exists to give
// the async pipeline (API -> Redis -> worker) real work to do, and to give the
// migration lesson a table worth changing.
package contacts

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound is returned when a contact id does not exist.
var ErrNotFound = errors.New("contact not found")

// Contact is the wire and storage shape. Greeting is nil until the worker has
// processed the contact.
type Contact struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Greeting  *string   `json:"greeting,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// Store is the data-access layer for contacts, backed by a pgx connection pool.
type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Ping reports whether the underlying database is reachable (used by readiness).
func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

func (s *Store) Create(ctx context.Context, name string) (Contact, error) {
	var c Contact
	err := s.pool.QueryRow(ctx,
		`INSERT INTO contacts (name) VALUES ($1) RETURNING id, name, greeting, created_at`,
		name,
	).Scan(&c.ID, &c.Name, &c.Greeting, &c.CreatedAt)
	return c, err
}

func (s *Store) List(ctx context.Context) ([]Contact, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, name, greeting, created_at FROM contacts ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Contact, 0)
	for rows.Next() {
		var c Contact
		if err := rows.Scan(&c.ID, &c.Name, &c.Greeting, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) Get(ctx context.Context, id int64) (Contact, error) {
	var c Contact
	err := s.pool.QueryRow(ctx,
		`SELECT id, name, greeting, created_at FROM contacts WHERE id = $1`, id,
	).Scan(&c.ID, &c.Name, &c.Greeting, &c.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Contact{}, ErrNotFound
	}
	return c, err
}

// SetGreeting stores the greeting the worker computed for a contact.
func (s *Store) SetGreeting(ctx context.Context, id int64, greeting string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE contacts SET greeting = $1 WHERE id = $2`, greeting, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) Delete(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM contacts WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Greeting renders the greeting line for a contact. The style comes from the
// "greeting-style" feature flag, so the SAME deployed binary can emit different
// greetings with no code change — that is the deploy-vs-release decoupling the
// flag lesson (Part 5) demonstrates.
func Greeting(name, style string) string {
	switch style {
	case "formal":
		return "Dear " + name + ", welcome aboard."
	default: // "casual" and any unknown style
		return "Hey " + name + "!"
	}
}
