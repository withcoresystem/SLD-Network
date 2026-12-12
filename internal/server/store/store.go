package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/withcoresystem/sld-network/internal/server/secretbox"
	_ "modernc.org/sqlite"
)

// Store owns the SQLite database and the data directory.
type Store struct {
	db        *sql.DB
	path      string
	dataDir   string
	secretKey []byte
	auditMu   sync.Mutex
}

// Open opens (and migrates) the SLD-Network SQLite database.
func Open(path string) (*Store, error) {
	path = filepath.Clean(path)
	dataDir := filepath.Dir(path)
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	_ = os.Chmod(dataDir, 0o700)

	dsn := "file:" + filepath.ToSlash(path) +
		"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)" +
		"&_pragma=busy_timeout(5000)&_pragma=synchronous(FULL)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(4)
	db.SetConnMaxLifetime(0)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}

	secretKey, err := secretbox.LoadOrCreate(dataDir)
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("load secret key: %w", err)
	}
	s := &Store{db: db, path: path, dataDir: dataDir, secretKey: secretKey}
	if err := s.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) DB() *sql.DB { return s.db }

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}
