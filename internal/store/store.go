package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"urlshortener/internal/model"
)

var (
	ErrNotFound   = errors.New("store: link not found")
	ErrCodeExists = errors.New("store: code already exists")
)

const schema = `
CREATE TABLE IF NOT EXISTS links (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    code            TEXT    NOT NULL UNIQUE,
    target_url      TEXT    NOT NULL,
    title           TEXT    NOT NULL DEFAULT '',
    click_count     INTEGER NOT NULL DEFAULT 0,
    last_clicked_at TEXT,
    is_active       INTEGER NOT NULL DEFAULT 1,
    created_at      TEXT    NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_links_created ON links (created_at DESC);
`

const selectColumns = `
SELECT id, code, target_url, title, click_count, last_clicked_at, is_active, created_at
FROM links`

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	}

	dsn := "file:" + path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(1)

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) Migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}
	return nil
}

func (s *Store) Create(ctx context.Context, targetURL, code, title string) (*model.Link, error) {
	now := time.Now().UTC().Truncate(time.Second)
	result, err := s.db.ExecContext(ctx,
		`INSERT INTO links (code, target_url, title, created_at) VALUES (?, ?, ?, ?)`,
		code, targetURL, title, now.Format(time.RFC3339),
	)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return nil, ErrCodeExists
		}
		return nil, fmt.Errorf("insert link: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("read inserted id: %w", err)
	}

	return &model.Link{
		ID:         id,
		Code:       code,
		TargetURL:  targetURL,
		Title:      title,
		ClickCount: 0,
		IsActive:   true,
		CreatedAt:  now,
	}, nil
}

func (s *Store) GetByCode(ctx context.Context, code string) (*model.Link, error) {
	row := s.db.QueryRowContext(ctx, selectColumns+` WHERE code = ?`, code)
	return scanLink(row.Scan)
}

func (s *Store) List(ctx context.Context) ([]model.Link, error) {
	rows, err := s.db.QueryContext(ctx, selectColumns+` ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("query links: %w", err)
	}
	defer rows.Close()

	links := make([]model.Link, 0)
	for rows.Next() {
		link, err := scanLink(rows.Scan)
		if err != nil {
			return nil, err
		}
		links = append(links, *link)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate links: %w", err)
	}
	return links, nil
}

func (s *Store) Click(ctx context.Context, code string) (string, error) {
	now := time.Now().UTC().Truncate(time.Second).Format(time.RFC3339)

	var targetURL string
	err := s.db.QueryRowContext(ctx,
		`UPDATE links
		 SET click_count = click_count + 1, last_clicked_at = ?
		 WHERE code = ? AND is_active = 1
		 RETURNING target_url`,
		now, code,
	).Scan(&targetURL)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("record click: %w", err)
	}
	return targetURL, nil
}

func (s *Store) Delete(ctx context.Context, code string) (bool, error) {
	result, err := s.db.ExecContext(ctx, `DELETE FROM links WHERE code = ?`, code)
	if err != nil {
		return false, fmt.Errorf("delete link: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("count deleted rows: %w", err)
	}
	return affected == 1, nil
}

func scanLink(scan func(dest ...any) error) (*model.Link, error) {
	var (
		link      model.Link
		lastClick sql.NullString
		createdAt string
	)

	if err := scan(
		&link.ID,
		&link.Code,
		&link.TargetURL,
		&link.Title,
		&link.ClickCount,
		&lastClick,
		&link.IsActive,
		&createdAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("scan link: %w", err)
	}

	created, err := time.Parse(time.RFC3339, createdAt)
	if err != nil {
		return nil, fmt.Errorf("parse created_at: %w", err)
	}
	link.CreatedAt = created

	if lastClick.Valid {
		clicked, err := time.Parse(time.RFC3339, lastClick.String)
		if err != nil {
			return nil, fmt.Errorf("parse last_clicked_at: %w", err)
		}
		link.LastClickedAt = &clicked
	}

	return &link, nil
}
