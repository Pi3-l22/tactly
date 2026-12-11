package backup

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Pi3-l22/tactly/internal/apperr"
	"github.com/Pi3-l22/tactly/internal/domain"
	"github.com/Pi3-l22/tactly/internal/secrets"
	"github.com/Pi3-l22/tactly/internal/store"
)

func newStore(t *testing.T, seed byte) *store.Store {
	key := bytes.Repeat([]byte{seed}, 32)
	sealer, _ := secrets.NewSealer(key, "test")
	s, err := store.Open(filepath.Join(t.TempDir(), "b.db"), sealer)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func seed(t *testing.T, s *store.Store) {
	ctx := context.Background()
	key := "sk-secret-value-1234"
	if _, err := s.SaveProvider(ctx, domain.Provider{Name: "DeepSeek", Kind: "openai", BaseURL: "https://api.deepseek.com", Model: "deepseek-chat"}, &key); err != nil {
		t.Fatal(err)
	}
	contact, err := s.SaveContact(ctx, domain.Contact{Name: "小雨", Relationship: domain.RelationshipFriend, Initiative: domain.InitiativeNatural})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.InsertMessage(ctx, domain.Message{ContactID: contact.ID, Role: domain.RoleThem, Content: "在吗", Source: domain.SourceManual}); err != nil {
		t.Fatal(err)
	}
	_ = s.SaveProfile(ctx, domain.Profile{Nickname: "阿哲"})
}

func TestEncryptedRoundTripAcrossMasterKeys(t *testing.T) {
	source := newStore(t, 1)
	seed(t, source)
	snapshot, err := source.Snapshot(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Encode(snapshot, "correct horse", "1.0.0", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("sk-secret")) || bytes.Contains(data, []byte("小雨")) {
		t.Fatalf("backup leaks clear text")
	}
	if _, _, err := Decode(data, "wrong password"); !apperr.Is(err, apperr.BackupPassword) {
		t.Fatalf("expected password error, got %v", err)
	}
	decoded, header, err := Decode(data, "correct horse")
	if err != nil || !header.Encrypted || !decoded.Summary().IncludesKeys {
		t.Fatalf("decode: %+v %v", header, err)
	}
	// Restore into a store with a different master key.
	target := newStore(t, 2)
	if err := target.Import(context.Background(), decoded, store.ImportReplace); err != nil {
		t.Fatal(err)
	}
	providers, _ := target.Providers(context.Background())
	if len(providers) != 1 {
		t.Fatalf("providers %+v", providers)
	}
	_, key, _ := target.Provider(context.Background(), providers[0].ID)
	if key != "sk-secret-value-1234" {
		t.Fatalf("key not re-encrypted correctly: %q", key)
	}
	stats, _ := target.Stats(context.Background())
	if stats.Contacts != 1 || stats.Messages != 1 {
		t.Fatalf("stats %+v", stats)
	}
	// Merging the same backup again must not duplicate anything.
	if err := target.Import(context.Background(), decoded, store.ImportMerge); err != nil {
		t.Fatal(err)
	}
	stats, _ = target.Stats(context.Background())
	if stats.Contacts != 1 || stats.Messages != 1 {
		t.Fatalf("merge duplicated data: %+v", stats)
	}
}

func TestPlainBackupNeverContainsKeys(t *testing.T) {
	source := newStore(t, 3)
	seed(t, source)
	snapshot, _ := source.Snapshot(context.Background(), true)
	data, err := Encode(snapshot, "", "1.0.0", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	decoded, header, err := Decode(data, "")
	if err != nil || header.Encrypted || decoded.Summary().IncludesKeys {
		t.Fatalf("plain backup: %+v %v", header, err)
	}
	if _, err := Encode(snapshot, "short", "1", time.Now()); !apperr.Is(err, apperr.InvalidInput) {
		t.Fatalf("short password accepted")
	}
	if _, _, err := Decode([]byte(`{"format":"other"}`), ""); !apperr.Is(err, apperr.BackupInvalid) {
		t.Fatalf("foreign file accepted")
	}
}
