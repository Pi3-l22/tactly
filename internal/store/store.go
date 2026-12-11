// Package store persists all user data in a single SQLite database using the
// pure-Go modernc.org/sqlite driver (no CGO). API keys are encrypted with the
// secrets.Sealer before they touch disk.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Pi3-l22/tactly/internal/apperr"
	"github.com/Pi3-l22/tactly/internal/domain"
	"github.com/Pi3-l22/tactly/internal/id"
	"github.com/Pi3-l22/tactly/internal/secrets"
)

// Store is safe for concurrent use.
type Store struct {
	db     *sql.DB
	sealer *secrets.Sealer
	path   string
	now    func() time.Time
}

// Open opens (and migrates) the database at path. Use ":memory:" in tests.
func Open(path string, sealer *secrets.Sealer) (*Store, error) {
	if sealer == nil {
		return nil, errors.New("store: sealer is required")
	}
	dsn := ""
	if path == ":memory:" {
		// A named shared in-memory database survives connection pooling.
		dsn = "file:" + id.New() + "?mode=memory&cache=shared&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	} else {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("store: create data dir: %w", err)
		}
		dsn = "file:" + filepath.ToSlash(path) + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	s := &Store{db: db, sealer: sealer, path: path, now: time.Now}
	if err := s.migrate(context.Background()); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close releases the database.
func (s *Store) Close() error { return s.db.Close() }

// Path returns the database location.
func (s *Store) Path() string { return s.path }

func (s *Store) nowMs() int64 { return s.now().UnixMilli() }

func fromMs(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}

var migrations = []string{
	`CREATE TABLE kv (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL,
		updated_at INTEGER NOT NULL
	);
	CREATE TABLE providers (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		preset TEXT NOT NULL DEFAULT '',
		kind TEXT NOT NULL,
		base_url TEXT NOT NULL,
		model TEXT NOT NULL DEFAULT '',
		api_key TEXT NOT NULL DEFAULT '',
		options TEXT NOT NULL DEFAULT '{}',
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);
	CREATE TABLE contacts (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		pinned INTEGER NOT NULL DEFAULT 0,
		data TEXT NOT NULL,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);
	CREATE TABLE styles (
		id TEXT PRIMARY KEY,
		data TEXT NOT NULL,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);
	CREATE TABLE messages (
		id TEXT PRIMARY KEY,
		contact_id TEXT NOT NULL,
		role TEXT NOT NULL,
		content TEXT NOT NULL,
		source TEXT NOT NULL,
		extra TEXT NOT NULL DEFAULT '{}',
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);
	CREATE INDEX messages_by_contact ON messages(contact_id, created_at, id);
	CREATE TABLE learning_samples (
		id TEXT PRIMARY KEY,
		contact_id TEXT NOT NULL DEFAULT '',
		data TEXT NOT NULL,
		created_at INTEGER NOT NULL
	);
	CREATE INDEX samples_by_contact ON learning_samples(contact_id, created_at);
	CREATE TABLE voice_profiles (
		scope TEXT PRIMARY KEY,
		data TEXT NOT NULL,
		updated_at INTEGER NOT NULL
	);`,
}

func (s *Store) migrate(ctx context.Context) error {
	var version int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("store: read schema version: %w", err)
	}
	if version > len(migrations) {
		return fmt.Errorf("store: database schema v%d is newer than this build (v%d); please upgrade Tactly", version, len(migrations))
	}
	for index := version; index < len(migrations); index++ {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, migrations[index]); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: migration %d: %w", index+1, err)
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", index+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func storageErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return apperr.New(apperr.NotFound)
	}
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		return err
	}
	return apperr.Wrap(apperr.Storage, err)
}

// Key-value -------------------------------------------------------------------

// GetJSON loads a JSON value into target; it returns false when missing.
func (s *Store) GetJSON(ctx context.Context, key string, target any) (bool, error) {
	var value string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM kv WHERE key = ?", key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, storageErr(err)
	}
	if err := json.Unmarshal([]byte(value), target); err != nil {
		return false, storageErr(err)
	}
	return true, nil
}

// PutJSON stores value under key.
func (s *Store) PutJSON(ctx context.Context, key string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return storageErr(err)
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO kv(key, value, updated_at) VALUES(?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, key, string(data), s.nowMs())
	return storageErr(err)
}

// DeleteKey removes a key.
func (s *Store) DeleteKey(ctx context.Context, key string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM kv WHERE key = ?", key)
	return storageErr(err)
}

// Settings returns the stored settings (defaults when missing).
func (s *Store) Settings(ctx context.Context) (domain.Settings, error) {
	settings := domain.DefaultSettings()
	if _, err := s.GetJSON(ctx, "settings", &settings); err != nil {
		return domain.DefaultSettings(), err
	}
	return settings.Normalize(), nil
}

// SaveSettings persists settings.
func (s *Store) SaveSettings(ctx context.Context, settings domain.Settings) error {
	return s.PutJSON(ctx, "settings", settings.Normalize())
}

// Profile returns the user profile.
func (s *Store) Profile(ctx context.Context) (domain.Profile, error) {
	var profile domain.Profile
	_, err := s.GetJSON(ctx, "profile", &profile)
	return profile, err
}

// SaveProfile persists the user profile.
func (s *Store) SaveProfile(ctx context.Context, profile domain.Profile) error {
	return s.PutJSON(ctx, "profile", profile)
}

// Providers -------------------------------------------------------------------

type providerOptions struct {
	Temperature *float64          `json:"temperature,omitempty"`
	MaxTokens   int               `json:"maxTokens,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
}

func (s *Store) scanProvider(scanner interface{ Scan(...any) error }) (domain.Provider, string, error) {
	var p domain.Provider
	var key, options string
	var created, updated int64
	if err := scanner.Scan(&p.ID, &p.Name, &p.Preset, &p.Kind, &p.BaseURL, &p.Model, &key, &options, &created, &updated); err != nil {
		return p, "", err
	}
	var opts providerOptions
	_ = json.Unmarshal([]byte(options), &opts)
	p.Temperature, p.MaxTokens, p.Headers = opts.Temperature, opts.MaxTokens, opts.Headers
	p.CreatedAt, p.UpdatedAt = fromMs(created), fromMs(updated)
	plain := ""
	if key != "" {
		var err error
		plain, err = s.sealer.Open(key)
		if err != nil {
			// The key cannot be decrypted (e.g. the master key changed); the
			// provider stays usable once the user re-enters the key.
			plain = ""
		}
	}
	p.HasKey = plain != ""
	p.KeyHint = secrets.Hint(plain)
	return p, plain, nil
}

const providerColumns = "id, name, preset, kind, base_url, model, api_key, options, created_at, updated_at"

// Providers lists providers by creation time.
func (s *Store) Providers(ctx context.Context) ([]domain.Provider, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+providerColumns+" FROM providers ORDER BY created_at, id")
	if err != nil {
		return nil, storageErr(err)
	}
	defer rows.Close()
	providers := []domain.Provider{}
	for rows.Next() {
		p, _, err := s.scanProvider(rows)
		if err != nil {
			return nil, storageErr(err)
		}
		providers = append(providers, p)
	}
	return providers, storageErr(rows.Err())
}

// Provider returns a provider and its decrypted API key.
func (s *Store) Provider(ctx context.Context, providerID string) (domain.Provider, string, error) {
	row := s.db.QueryRowContext(ctx, "SELECT "+providerColumns+" FROM providers WHERE id = ?", providerID)
	p, key, err := s.scanProvider(row)
	if err != nil {
		return p, "", storageErr(err)
	}
	return p, key, nil
}

// SaveProvider inserts or updates a provider. apiKey nil keeps the stored
// key; a pointer to "" removes it.
func (s *Store) SaveProvider(ctx context.Context, p domain.Provider, apiKey *string) (domain.Provider, error) {
	options, _ := json.Marshal(providerOptions{Temperature: p.Temperature, MaxTokens: p.MaxTokens, Headers: p.Headers})
	now := s.nowMs()
	if p.ID == "" {
		p.ID = id.New()
		sealed := ""
		if apiKey != nil {
			var err error
			if sealed, err = s.sealer.Seal(strings.TrimSpace(*apiKey)); err != nil {
				return p, storageErr(err)
			}
		}
		_, err := s.db.ExecContext(ctx, "INSERT INTO providers("+providerColumns+") VALUES(?,?,?,?,?,?,?,?,?,?)",
			p.ID, p.Name, p.Preset, p.Kind, p.BaseURL, p.Model, sealed, string(options), now, now)
		if err != nil {
			return p, storageErr(err)
		}
	} else {
		result, err := s.db.ExecContext(ctx, `UPDATE providers SET name=?, preset=?, kind=?, base_url=?, model=?, options=?, updated_at=? WHERE id=?`,
			p.Name, p.Preset, p.Kind, p.BaseURL, p.Model, string(options), now, p.ID)
		if err != nil {
			return p, storageErr(err)
		}
		if affected, _ := result.RowsAffected(); affected == 0 {
			return p, apperr.New(apperr.NotFound)
		}
		if apiKey != nil {
			sealed, err := s.sealer.Seal(strings.TrimSpace(*apiKey))
			if err != nil {
				return p, storageErr(err)
			}
			if _, err := s.db.ExecContext(ctx, "UPDATE providers SET api_key=? WHERE id=?", sealed, p.ID); err != nil {
				return p, storageErr(err)
			}
		}
	}
	saved, _, err := s.Provider(ctx, p.ID)
	return saved, err
}

// DeleteProvider removes a provider.
func (s *Store) DeleteProvider(ctx context.Context, providerID string) error {
	result, err := s.db.ExecContext(ctx, "DELETE FROM providers WHERE id = ?", providerID)
	if err != nil {
		return storageErr(err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return apperr.New(apperr.NotFound)
	}
	return nil
}

// Wipe deletes every row (used by "reset all data" and backup overwrite).
func (s *Store) Wipe(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return storageErr(err)
	}
	for _, table := range []string{"kv WHERE key <> 'auth'", "providers", "contacts", "styles", "messages", "learning_samples", "voice_profiles"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table); err != nil {
			tx.Rollback()
			return storageErr(err)
		}
	}
	return storageErr(tx.Commit())
}

// Vacuum compacts the database file.
func (s *Store) Vacuum(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, "VACUUM")
	return storageErr(err)
}

// Stats summarises stored data.
type Stats struct {
	Contacts int   `json:"contacts"`
	Messages int   `json:"messages"`
	Styles   int   `json:"styles"`
	Samples  int   `json:"samples"`
	Bytes    int64 `json:"bytes"`
}

// Stats returns row counts and the database size.
func (s *Store) Stats(ctx context.Context) (Stats, error) {
	var stats Stats
	err := s.db.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM contacts), (SELECT COUNT(*) FROM messages),
		(SELECT COUNT(*) FROM styles), (SELECT COUNT(*) FROM learning_samples)`).
		Scan(&stats.Contacts, &stats.Messages, &stats.Styles, &stats.Samples)
	if s.path != ":memory:" {
		for _, suffix := range []string{"", "-wal"} {
			if info, statErr := os.Stat(s.path + suffix); statErr == nil {
				stats.Bytes += info.Size()
			}
		}
	}
	return stats, storageErr(err)
}
