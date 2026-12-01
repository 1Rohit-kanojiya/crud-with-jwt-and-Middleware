package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	// Blank import: we don't call anything from the driver directly.
	// Importing it runs its init(), which registers "mysql" with database/sql.
	_ "github.com/go-sql-driver/mysql"
)

// ErrNotFound lets handlers react to "no such row" without knowing anything about SQL.
var ErrNotFound = errors.New("not found")

type Todo struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Done      bool      `json:"done"`
	CreatedAt time.Time `json:"created_at"`
}

// ---------- connecting ----------

func OpenDB(ctx context.Context, dsn string) (*sql.DB, error) {
	db, err := sql.Open("mysql", dsn) // does NOT connect yet; just prepares the pool
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	// Connection pool settings
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(25)
	db.SetConnMaxLifetime(5 * time.Minute)

	// Ping actually connects, so we fail at startup if the DB is unreachable.
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping db: %w", err)
	}
	return db, nil
}

// ---------- the Store: ALL SQL lives here ----------

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

// CREATE
func (s *Store) Create(ctx context.Context, title string, done bool) (Todo, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO todos (title, done) VALUES (?, ?)`, title, done)
	if err != nil {
		return Todo{}, fmt.Errorf("insert todo: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Todo{}, fmt.Errorf("last insert id: %w", err)
	}
	return s.Get(ctx, id) // read it back so we return the DB-generated created_at
}

// READ (one)
func (s *Store) Get(ctx context.Context, id int64) (Todo, error) {
	var t Todo
	err := s.db.QueryRowContext(ctx,
		`SELECT id, title, done, created_at FROM todos WHERE id = ?`, id).
		Scan(&t.ID, &t.Title, &t.Done, &t.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Todo{}, ErrNotFound
	}
	if err != nil {
		return Todo{}, fmt.Errorf("get todo: %w", err)
	}
	return t, nil
}

// READ (all)
func (s *Store) List(ctx context.Context) ([]Todo, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, title, done, created_at FROM todos ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list todos: %w", err)
	}
	defer rows.Close() // ALWAYS close rows, or the connection is never returned to the pool

	todos := []Todo{} // empty slice (not nil) so JSON shows [] instead of null
	for rows.Next() {
		var t Todo
		if err := rows.Scan(&t.ID, &t.Title, &t.Done, &t.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan todo: %w", err)
		}
		todos = append(todos, t)
	}
	if err := rows.Err(); err != nil { // errors that happened while iterating
		return nil, fmt.Errorf("iterate todos: %w", err)
	}
	return todos, nil
}

// UPDATE
func (s *Store) Update(ctx context.Context, id int64, title string, done bool) (Todo, error) {
	_, err := s.db.ExecContext(ctx,
		`UPDATE todos SET title = ?, done = ? WHERE id = ?`, title, done, id)
	if err != nil {
		return Todo{}, fmt.Errorf("update todo: %w", err)
	}
	// MySQL reports 0 affected rows if the values didn't change, so we can't use
	// RowsAffected to detect "missing". Reading the row back handles both cases.
	return s.Get(ctx, id)
}

// DELETE
func (s *Store) Delete(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM todos WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete todo: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
