// Package task holds the task domain model and its Postgres store.
package task

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("task not found")

type Task struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Done      bool      `json:"done"`
	CreatedAt time.Time `json:"created_at"`
}

// Store is what the HTTP layer depends on, so tests can swap in a fake.
// Every method is scoped to one user: a task owned by someone else is
// reported as ErrNotFound, so its existence is not revealed.
type Store interface {
	List(ctx context.Context, userID uuid.UUID) ([]Task, error)
	Get(ctx context.Context, userID uuid.UUID, id int64) (Task, error)
	Create(ctx context.Context, userID uuid.UUID, title string) (Task, error)
	SetDone(ctx context.Context, userID uuid.UUID, id int64, done bool) (Task, error)
	Delete(ctx context.Context, userID uuid.UUID, id int64) error
}

type PGStore struct {
	pool *pgxpool.Pool
}

func NewPGStore(pool *pgxpool.Pool) *PGStore {
	return &PGStore{pool: pool}
}

const columns = "id, title, done, created_at"

func (s *PGStore) List(ctx context.Context, userID uuid.UUID) ([]Task, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+columns+" FROM tasks WHERE user_id = $1 ORDER BY id", userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Task])
}

func (s *PGStore) Get(ctx context.Context, userID uuid.UUID, id int64) (Task, error) {
	return s.queryOne(ctx, "SELECT "+columns+" FROM tasks WHERE user_id = $1 AND id = $2", userID, id)
}

func (s *PGStore) Create(ctx context.Context, userID uuid.UUID, title string) (Task, error) {
	return s.queryOne(ctx, "INSERT INTO tasks (user_id, title) VALUES ($1, $2) RETURNING "+columns, userID, title)
}

func (s *PGStore) SetDone(ctx context.Context, userID uuid.UUID, id int64, done bool) (Task, error) {
	return s.queryOne(ctx, "UPDATE tasks SET done = $3 WHERE user_id = $1 AND id = $2 RETURNING "+columns, userID, id, done)
}

func (s *PGStore) Delete(ctx context.Context, userID uuid.UUID, id int64) error {
	tag, err := s.pool.Exec(ctx, "DELETE FROM tasks WHERE user_id = $1 AND id = $2", userID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PGStore) queryOne(ctx context.Context, sql string, args ...any) (Task, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return Task{}, err
	}
	t, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Task])
	if errors.Is(err, pgx.ErrNoRows) {
		return Task{}, ErrNotFound
	}
	return t, err
}
