package watchstate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

type ChannelState struct {
	ChannelID string
	LatestTS  string
}

type ThreadState struct {
	ChannelID   string
	RootTS      string
	ReplyCount  int
	LatestReply string
}

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	if path == "" {
		return nil, errors.New("state database path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create state directory: %w", err)
	}
	if err := ensurePrivateRegularFile(path); err != nil {
		return nil, err
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open state database: %w", err)
	}
	db.SetMaxOpenConns(1)
	store := &Store{db: db}
	if err := store.migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func ensurePrivateRegularFile(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		file, createErr := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
		if createErr != nil {
			return fmt.Errorf("create state database: %w", createErr)
		}
		return file.Close()
	}
	if err != nil {
		return fmt.Errorf("inspect state database: %w", err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 {
		return errors.New("state database must be a mode-0600 regular file")
	}
	return nil
}

func (s *Store) migrate(ctx context.Context) error {
	const schema = `
PRAGMA busy_timeout = 5000;
CREATE TABLE IF NOT EXISTS metadata (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS channels (
  channel_id TEXT PRIMARY KEY,
  latest_ts TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS threads (
  channel_id TEXT NOT NULL,
  root_ts TEXT NOT NULL,
  reply_count INTEGER NOT NULL,
  latest_reply TEXT NOT NULL,
  PRIMARY KEY (channel_id, root_ts)
);
CREATE TABLE IF NOT EXISTS delivered (
  channel_id TEXT NOT NULL,
  message_ts TEXT NOT NULL,
  PRIMARY KEY (channel_id, message_ts)
);`
	if _, err := s.db.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("migrate state database: %w", err)
	}
	return nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) Initialized(ctx context.Context) (bool, error) {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM metadata WHERE key = 'initialized'`).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read initialized state: %w", err)
	}
	return value == "1", nil
}

func (s *Store) Channel(ctx context.Context, channelID string) (ChannelState, bool, error) {
	state := ChannelState{ChannelID: channelID}
	err := s.db.QueryRowContext(ctx, `SELECT latest_ts FROM channels WHERE channel_id = ?`, channelID).Scan(&state.LatestTS)
	if errors.Is(err, sql.ErrNoRows) {
		return ChannelState{}, false, nil
	}
	if err != nil {
		return ChannelState{}, false, fmt.Errorf("read channel state: %w", err)
	}
	return state, true, nil
}

func (s *Store) Thread(ctx context.Context, channelID string, rootTS string) (ThreadState, bool, error) {
	state := ThreadState{ChannelID: channelID, RootTS: rootTS}
	err := s.db.QueryRowContext(ctx, `
SELECT reply_count, latest_reply FROM threads WHERE channel_id = ? AND root_ts = ?`, channelID, rootTS).
		Scan(&state.ReplyCount, &state.LatestReply)
	if errors.Is(err, sql.ErrNoRows) {
		return ThreadState{}, false, nil
	}
	if err != nil {
		return ThreadState{}, false, fmt.Errorf("read thread state: %w", err)
	}
	return state, true, nil
}

func (s *Store) SaveSnapshot(ctx context.Context, channels []ChannelState, threads []ThreadState, initialize bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin state snapshot: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM channels`); err != nil {
		return fmt.Errorf("clear channel snapshot: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM threads`); err != nil {
		return fmt.Errorf("clear thread snapshot: %w", err)
	}
	for _, channel := range channels {
		if _, err := tx.ExecContext(ctx, `INSERT INTO channels(channel_id, latest_ts) VALUES(?, ?)`, channel.ChannelID, channel.LatestTS); err != nil {
			return fmt.Errorf("save channel snapshot: %w", err)
		}
	}
	for _, thread := range threads {
		if _, err := tx.ExecContext(ctx, `
INSERT INTO threads(channel_id, root_ts, reply_count, latest_reply) VALUES(?, ?, ?, ?)`,
			thread.ChannelID, thread.RootTS, thread.ReplyCount, thread.LatestReply); err != nil {
			return fmt.Errorf("save thread snapshot: %w", err)
		}
	}
	if initialize {
		if _, err := tx.ExecContext(ctx, `
INSERT INTO metadata(key, value) VALUES('initialized', '1')
ON CONFLICT(key) DO UPDATE SET value = excluded.value`); err != nil {
			return fmt.Errorf("mark state initialized: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit state snapshot: %w", err)
	}
	return nil
}

func (s *Store) Delivered(ctx context.Context, channelID string, messageTS string) (bool, error) {
	var exists int
	err := s.db.QueryRowContext(ctx, `
SELECT 1 FROM delivered WHERE channel_id = ? AND message_ts = ?`, channelID, messageTS).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read delivered state: %w", err)
	}
	return true, nil
}

func (s *Store) MarkDelivered(ctx context.Context, channelID string, messageTS string) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO delivered(channel_id, message_ts) VALUES(?, ?)
ON CONFLICT(channel_id, message_ts) DO NOTHING`, channelID, messageTS)
	if err != nil {
		return fmt.Errorf("mark message delivered: %w", err)
	}
	return nil
}

func (s *Store) PruneDelivered(ctx context.Context, beforeTS string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM delivered WHERE message_ts < ?`, beforeTS); err != nil {
		return fmt.Errorf("prune delivered state: %w", err)
	}
	return nil
}
