package core

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

type DB struct {
	Writer  *sql.DB
	Readers []*sql.DB
}

func OpenDB(path string, poolSize int) (*DB, error) {
	writer, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open writer: %w", err)
	}
	writer.SetMaxOpenConns(1)

	pragmas := []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=NORMAL",
		"PRAGMA foreign_keys=ON",
		"PRAGMA busy_timeout=5000",
	}
	for _, p := range pragmas {
		if _, err := writer.Exec(p); err != nil {
			_ = writer.Close()
			return nil, fmt.Errorf("writer pragma %q: %w", p, err)
		}
	}

	readers := make([]*sql.DB, poolSize)
	for i := 0; i < poolSize; i++ {
		r, err := sql.Open("sqlite", path)
		if err != nil {
			_ = writer.Close()
			for j := 0; j < i; j++ {
				_ = readers[j].Close()
			}
			return nil, fmt.Errorf("open reader %d: %w", i, err)
		}
		for _, p := range pragmas {
			if _, err := r.Exec(p); err != nil {
				_ = r.Close()
				_ = writer.Close()
				for j := 0; j < i; j++ {
					_ = readers[j].Close()
				}
				return nil, fmt.Errorf("reader %d pragma %q: %w", i, p, err)
			}
		}
		if _, err := r.Exec("PRAGMA query_only=ON"); err != nil {
			_ = r.Close()
			_ = writer.Close()
			for j := 0; j < i; j++ {
				_ = readers[j].Close()
			}
			return nil, fmt.Errorf("reader %d query_only: %w", i, err)
		}
		readers[i] = r
	}

	return &DB{Writer: writer, Readers: readers}, nil
}

func (d *DB) Close() error {
	for _, r := range d.Readers {
		_ = r.Close()
	}
	return d.Writer.Close()
}
