package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Pi3-l22/tactly/internal/apperr"
	"github.com/Pi3-l22/tactly/internal/domain"
	"github.com/Pi3-l22/tactly/internal/secrets"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	sealer, err := secrets.NewSealer(make([]byte, 32), "test")
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(filepath.Join(t.TempDir(), "tactly.db"), sealer)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestSettingsAndProfileRoundTrip(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	settings, err := s.Settings(ctx)
	if err != nil || settings.Defaults.StyleID != domain.DefaultStyleID {
		t.Fatalf("defaults: %+v %v", settings, err)
	}
	settings.Theme = "dark"
	settings.Defaults.Candidates = 9 // normalised to MaxCandidates
	if err := s.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	loaded, _ := s.Settings(ctx)
	if loaded.Theme != "dark" || loaded.Defaults.Candidates != domain.MaxCandidates {
		t.Fatalf("loaded %+v", loaded)
	}
	if err := s.SaveProfile(ctx, domain.Profile{Nickname: "阿哲"}); err != nil {
		t.Fatal(err)
	}
	profile, _ := s.Profile(ctx)
	if profile.Nickname != "阿哲" {
		t.Fatalf("profile %+v", profile)
	}
}

func TestProviderKeysAreEncrypted(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	key := "sk-live-1234567890"
	p, err := s.SaveProvider(ctx, domain.Provider{Name: "OpenAI", Kind: "openai", BaseURL: "https://api.openai.com/v1", Model: "gpt"}, &key)
	if err != nil {
		t.Fatal(err)
	}
	if !p.HasKey || p.KeyHint != "sk-…7890" {
		t.Fatalf("provider %+v", p)
	}
	var raw string
	if err := s.db.QueryRow("SELECT api_key FROM providers WHERE id = ?", p.ID).Scan(&raw); err != nil || raw == key || raw == "" {
		t.Fatalf("key stored in clear text: %q", raw)
	}
	p.Model = "gpt-2"
	if _, err := s.SaveProvider(ctx, p, nil); err != nil {
		t.Fatal(err)
	}
	_, plain, _ := s.Provider(ctx, p.ID)
	if plain != key {
		t.Fatalf("key lost on update: %q", plain)
	}
	empty := ""
	updated, _ := s.SaveProvider(ctx, p, &empty)
	if updated.HasKey {
		t.Fatalf("key not cleared")
	}
	if err := s.DeleteProvider(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteProvider(ctx, p.ID); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestContactsMessagesAndCascade(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	contact, err := s.SaveContact(ctx, domain.Contact{Name: "小雨", Relationship: domain.RelationshipFriend, Initiative: domain.InitiativeNatural, Notes: "喜欢猫"})
	if err != nil {
		t.Fatal(err)
	}
	base := time.Now().Add(-time.Hour)
	for i, text := range []string{"在吗", "在的", "周末有空吗"} {
		role := domain.RoleThem
		if i == 1 {
			role = domain.RoleMe
		}
		if _, err := s.InsertMessage(ctx, domain.Message{ContactID: contact.ID, Role: role, Content: text, Source: domain.SourceManual, CreatedAt: base.Add(time.Duration(i) * time.Minute)}); err != nil {
			t.Fatal(err)
		}
	}
	analysis, _ := s.InsertMessage(ctx, domain.Message{ContactID: contact.ID, Role: domain.RoleAnalysis, Content: "x", Source: domain.SourceGenerated,
		Analysis: &domain.Analysis{Emotion: "期待"}, CreatedAt: base.Add(10 * time.Minute)})

	list, _ := s.Contacts(ctx)
	if len(list) != 1 || list[0].LastMessage != "周末有空吗" || list[0].MessageCount != 4 || list[0].Notes != "喜欢猫" {
		t.Fatalf("contacts %+v", list)
	}
	messages, hasMore, _ := s.Messages(ctx, contact.ID, "", 2)
	if len(messages) != 2 || !hasMore || messages[1].ID != analysis.ID || messages[1].Analysis == nil || messages[1].Analysis.Emotion != "期待" {
		t.Fatalf("messages %+v hasMore=%v", messages, hasMore)
	}
	older, hasMore, _ := s.Messages(ctx, contact.ID, messages[0].ID, 10)
	if len(older) != 2 || hasMore || older[0].Content != "在吗" {
		t.Fatalf("older %+v", older)
	}
	history, _ := s.ContextMessages(ctx, contact.ID, analysis.ID, 4000)
	if len(history) != 3 || history[2].Content != "周末有空吗" {
		t.Fatalf("history %+v", history)
	}
	limited, _ := s.ContextMessages(ctx, contact.ID, "", 12)
	if len(limited) != 1 || limited[0].Content != "周末有空吗" {
		t.Fatalf("budgeted history %+v", limited)
	}
	hits, _ := s.SearchMessages(ctx, "周末", 10)
	if len(hits) != 1 {
		t.Fatalf("search %+v", hits)
	}
	if _, err := s.InsertSample(ctx, domain.LearningSample{ContactID: contact.ID, FinalText: "x"}, 10); err != nil {
		t.Fatal(err)
	}
	if err := s.PutVoiceProfile(ctx, domain.VoiceProfile{Scope: "contact:" + contact.ID, SampleCount: 5}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteContact(ctx, contact.ID); err != nil {
		t.Fatal(err)
	}
	stats, _ := s.Stats(ctx)
	if stats.Contacts != 0 || stats.Messages != 0 || stats.Samples != 0 {
		t.Fatalf("cascade incomplete: %+v", stats)
	}
	if profile, _ := s.VoiceProfile(ctx, "contact:"+contact.ID); profile != nil {
		t.Fatalf("voice profile not deleted")
	}
}

func TestSamplesAreTrimmed(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		if _, err := s.InsertSample(ctx, domain.LearningSample{FinalText: "x", CreatedAt: time.Now().Add(time.Duration(i) * time.Second)}, 3); err != nil {
			t.Fatal(err)
		}
	}
	if count, _ := s.CountSamples(ctx); count != 3 {
		t.Fatalf("count = %d", count)
	}
}

func TestCustomStyles(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	style, err := s.SaveCustomStyle(ctx, domain.Style{Name: "北方大哥", Prompt: "豪爽", Icon: "🍺"})
	if err != nil || style.Category != domain.StyleCustom || style.ID == "" {
		t.Fatalf("style %+v %v", style, err)
	}
	style.Prompt = "更豪爽"
	if _, err := s.SaveCustomStyle(ctx, style); err != nil {
		t.Fatal(err)
	}
	loaded, _ := s.CustomStyle(ctx, style.ID)
	if loaded.Prompt != "更豪爽" {
		t.Fatalf("loaded %+v", loaded)
	}
}

func TestReopenKeepsData(t *testing.T) {
	dir := t.TempDir()
	sealer, _ := secrets.NewSealer(make([]byte, 32), "test")
	path := filepath.Join(dir, "x.db")
	s, err := Open(path, sealer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveContact(context.Background(), domain.Contact{Name: "A", Relationship: domain.RelationshipFriend, Initiative: domain.InitiativeNatural}); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(path, sealer)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if count, _ := s.CountContacts(context.Background()); count != 1 {
		t.Fatalf("count = %d", count)
	}
}
