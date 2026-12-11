package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Pi3-l22/tactly/internal/domain"
)

// SnapshotProvider is a provider with an optional clear-text key.
type SnapshotProvider struct {
	domain.Provider
	APIKey string `json:"apiKey,omitempty"`
}

// Snapshot is a complete, portable copy of the user's data.
type Snapshot struct {
	Settings      domain.Settings         `json:"settings"`
	Profile       domain.Profile          `json:"profile"`
	Providers     []SnapshotProvider      `json:"providers"`
	Contacts      []domain.Contact        `json:"contacts"`
	Styles        []domain.Style          `json:"styles"`
	Messages      []domain.Message        `json:"messages"`
	Samples       []domain.LearningSample `json:"samples"`
	VoiceProfiles []domain.VoiceProfile   `json:"voiceProfiles"`
}

// Summary counts snapshot contents for previews.
type Summary struct {
	Providers     int  `json:"providers"`
	Contacts      int  `json:"contacts"`
	Styles        int  `json:"styles"`
	Messages      int  `json:"messages"`
	Samples       int  `json:"samples"`
	IncludesKeys  bool `json:"includesKeys"`
	HasProfile    bool `json:"hasProfile"`
	VoiceProfiles int  `json:"voiceProfiles"`
}

// Summary returns counts for s.
func (s Snapshot) Summary() Summary {
	summary := Summary{
		Providers: len(s.Providers), Contacts: len(s.Contacts), Styles: len(s.Styles), Messages: len(s.Messages),
		Samples: len(s.Samples), VoiceProfiles: len(s.VoiceProfiles), HasProfile: !s.Profile.Empty(),
	}
	for _, p := range s.Providers {
		if p.APIKey != "" {
			summary.IncludesKeys = true
		}
	}
	return summary
}

// Snapshot exports everything. API keys are included only when requested.
func (s *Store) Snapshot(ctx context.Context, includeKeys bool) (Snapshot, error) {
	var snap Snapshot
	var err error
	if snap.Settings, err = s.Settings(ctx); err != nil {
		return snap, err
	}
	if snap.Profile, err = s.Profile(ctx); err != nil {
		return snap, err
	}
	providers, err := s.Providers(ctx)
	if err != nil {
		return snap, err
	}
	for _, p := range providers {
		entry := SnapshotProvider{Provider: p}
		if includeKeys {
			_, key, err := s.Provider(ctx, p.ID)
			if err != nil {
				return snap, err
			}
			entry.APIKey = key
		}
		entry.HasKey, entry.KeyHint = false, ""
		snap.Providers = append(snap.Providers, entry)
	}
	if snap.Contacts, err = s.Contacts(ctx); err != nil {
		return snap, err
	}
	for i := range snap.Contacts {
		snap.Contacts[i].LastMessage, snap.Contacts[i].LastMessageAt, snap.Contacts[i].MessageCount = "", time.Time{}, 0
	}
	if snap.Styles, err = s.CustomStyles(ctx); err != nil {
		return snap, err
	}
	if snap.Messages, err = s.AllMessages(ctx); err != nil {
		return snap, err
	}
	if snap.Samples, err = s.Samples(ctx, "*", 0, 0); err != nil {
		return snap, err
	}
	snap.VoiceProfiles, err = s.VoiceProfiles(ctx)
	return snap, err
}

// ImportMode selects how a snapshot is applied.
type ImportMode string

const (
	// ImportMerge keeps existing data and adds items whose IDs are new.
	ImportMerge ImportMode = "merge"
	// ImportReplace wipes all data first.
	ImportReplace ImportMode = "replace"
)

// Import applies a snapshot atomically.
func (s *Store) Import(ctx context.Context, snap Snapshot, mode ImportMode) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return storageErr(err)
	}
	fail := func(err error) error {
		tx.Rollback()
		return storageErr(err)
	}
	if mode == ImportReplace {
		for _, table := range []string{"kv WHERE key <> 'auth'", "providers", "contacts", "styles", "messages", "learning_samples", "voice_profiles"} {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+table); err != nil {
				return fail(err)
			}
		}
	}
	verb := "INSERT OR IGNORE"
	if mode == ImportReplace {
		verb = "INSERT OR REPLACE"
	}
	now := s.nowMs()
	putKV := func(key string, value any, onlyIfMissing bool) error {
		data, _ := json.Marshal(value)
		statement := "INSERT OR REPLACE INTO kv(key, value, updated_at) VALUES(?,?,?)"
		if onlyIfMissing {
			statement = "INSERT OR IGNORE INTO kv(key, value, updated_at) VALUES(?,?,?)"
		}
		_, err := tx.ExecContext(ctx, statement, key, string(data), now)
		return err
	}
	merge := mode == ImportMerge
	if err := putKV("settings", snap.Settings.Normalize(), merge); err != nil {
		return fail(err)
	}
	if !snap.Profile.Empty() {
		if err := putKV("profile", snap.Profile, merge); err != nil {
			return fail(err)
		}
	}
	for _, p := range snap.Providers {
		sealed, err := s.sealer.Seal(p.APIKey)
		if err != nil {
			return fail(err)
		}
		options, _ := json.Marshal(providerOptions{Temperature: p.Temperature, MaxTokens: p.MaxTokens, Headers: p.Headers})
		if _, err := tx.ExecContext(ctx, verb+" INTO providers("+providerColumns+") VALUES(?,?,?,?,?,?,?,?,?,?)",
			p.ID, p.Name, p.Preset, p.Kind, p.BaseURL, p.Model, sealed, string(options), msOrNow(p.CreatedAt, now), msOrNow(p.UpdatedAt, now)); err != nil {
			return fail(err)
		}
	}
	for _, c := range snap.Contacts {
		pinned := 0
		if c.Pinned {
			pinned = 1
		}
		if _, err := tx.ExecContext(ctx, verb+" INTO contacts(id, name, pinned, data, created_at, updated_at) VALUES(?,?,?,?,?,?)",
			c.ID, c.Name, pinned, contactData(c), msOrNow(c.CreatedAt, now), msOrNow(c.UpdatedAt, now)); err != nil {
			return fail(err)
		}
	}
	for _, style := range snap.Styles {
		payload, _ := json.Marshal(struct {
			Name    string `json:"name"`
			Summary string `json:"summary"`
			Icon    string `json:"icon"`
			Prompt  string `json:"prompt"`
		}{style.Name, style.Summary, style.Icon, style.Prompt})
		if _, err := tx.ExecContext(ctx, verb+" INTO styles(id, data, created_at, updated_at) VALUES(?,?,?,?)",
			style.ID, string(payload), msOrNow(style.CreatedAt, now), msOrNow(style.UpdatedAt, now)); err != nil {
			return fail(err)
		}
	}
	for _, m := range snap.Messages {
		if _, err := tx.ExecContext(ctx, verb+" INTO messages("+messageColumns+") VALUES(?,?,?,?,?,?,?,?)",
			m.ID, m.ContactID, m.Role, m.Content, m.Source, encodeExtra(m), msOrNow(m.CreatedAt, now), msOrNow(m.UpdatedAt, now)); err != nil {
			return fail(err)
		}
	}
	for _, sample := range snap.Samples {
		data, _ := json.Marshal(sample)
		if _, err := tx.ExecContext(ctx, verb+" INTO learning_samples(id, contact_id, data, created_at) VALUES(?,?,?,?)",
			sample.ID, sample.ContactID, string(data), msOrNow(sample.CreatedAt, now)); err != nil {
			return fail(err)
		}
	}
	for _, profile := range snap.VoiceProfiles {
		data, _ := json.Marshal(profile)
		if _, err := tx.ExecContext(ctx, verb+" INTO voice_profiles(scope, data, updated_at) VALUES(?,?,?)", profile.Scope, string(data), now); err != nil {
			return fail(err)
		}
	}
	return storageErr(tx.Commit())
}

func msOrNow(t time.Time, now int64) int64 {
	if t.IsZero() {
		return now
	}
	return t.UnixMilli()
}
