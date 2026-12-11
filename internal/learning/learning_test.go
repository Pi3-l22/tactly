package learning

import (
	"context"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Pi3-l22/tactly/internal/apperr"
	"github.com/Pi3-l22/tactly/internal/domain"
	"github.com/Pi3-l22/tactly/internal/llm"
	"github.com/Pi3-l22/tactly/internal/secrets"
	"github.com/Pi3-l22/tactly/internal/store"
)

func newStore(t *testing.T) *store.Store {
	sealer, _ := secrets.NewSealer(make([]byte, 32), "test")
	s, err := store.Open(filepath.Join(t.TempDir(), "t.db"), sealer)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func enable(t *testing.T, s *store.Store) {
	settings, _ := s.Settings(context.Background())
	settings.LearningEnabled = true
	if err := s.SaveSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
}

func TestAdoptRequiresOptInAndRealEdit(t *testing.T) {
	s := newStore(t)
	svc := New(s, nil, nil)
	defer svc.Close()
	ctx := context.Background()
	if _, err := svc.Adopt(ctx, domain.LearningSample{DraftText: "a", FinalText: "b"}); !apperr.Is(err, apperr.Forbidden) {
		t.Fatalf("expected forbidden, got %v", err)
	}
	enable(t, s)
	if _, err := svc.Adopt(ctx, domain.LearningSample{DraftText: "same", FinalText: "same"}); !apperr.Is(err, apperr.InvalidInput) {
		t.Fatalf("expected invalid, got %v", err)
	}
}

func TestDistillationAfterFiveSamples(t *testing.T) {
	s := newStore(t)
	enable(t, s)
	var calls atomic.Int32
	svc := New(s, func(ctx context.Context, messages []llm.Message) (string, error) {
		calls.Add(1)
		if !strings.Contains(messages[0].Content, "提炼稳定的说话习惯") {
			t.Errorf("unexpected distill prompt")
		}
		return `{"summary":"短句，爱用“哈哈”","preferredWords":["哈哈","哈哈"],"avoidWords":[],"sentenceHabits":["先接情绪"],"allowEmoji":false,"allowDash":false,"maxLines":1,"preferredMin":5,"preferredMax":30}`, nil
	}, nil)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		if _, err := svc.Adopt(ctx, domain.LearningSample{ContactID: "c1", SourceText: "在吗", DraftText: "在的呀", FinalText: "在呢哈哈", Mode: domain.ModeReply}); err != nil {
			t.Fatal(err)
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if status := svc.Status(ctx); !status.Distilling && status.GlobalProfile != nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	svc.Close()
	status := svc.Status(ctx)
	if status.GlobalProfile == nil || status.GlobalProfile.Summary == "" || len(status.GlobalProfile.PreferredWords) != 1 {
		t.Fatalf("global profile not distilled: %+v", status)
	}
	if len(status.Profiles) != 2 {
		t.Fatalf("expected global + contact profiles, got %d", len(status.Profiles))
	}
	voice := New(s, nil, nil).Context(ctx, Query{ContactID: "c1", Mode: domain.ModeReply, Source: "在吗"})
	if voice.Global == nil || voice.Contact == nil || len(voice.Examples) != domain.MaxPromptVoiceExamples {
		t.Fatalf("voice context incomplete: %+v", voice)
	}
	other := New(s, nil, nil).Context(ctx, Query{ContactID: "c2", Mode: domain.ModeReply, Source: "在吗"})
	if other.Contact != nil || len(other.Examples) != 0 {
		t.Fatalf("samples leaked to another contact: %+v", other)
	}
}

func TestDistillFailureFallsBackToLocalProfile(t *testing.T) {
	s := newStore(t)
	enable(t, s)
	svc := New(s, func(context.Context, []llm.Message) (string, error) {
		return "", apperr.New(apperr.ProviderUnreachable)
	}, nil)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		_, _ = svc.Adopt(ctx, domain.LearningSample{SourceText: "x", DraftText: "a", FinalText: "好的😀"})
	}
	waitIdle(t, svc)
	svc.Close()
	status := svc.Status(ctx)
	if status.GlobalProfile == nil || !status.GlobalProfile.AllowEmoji || status.LastError == "" {
		t.Fatalf("expected local fallback with error: %+v", status)
	}
}

func TestRepresentativeAndRank(t *testing.T) {
	samples := make([]domain.LearningSample, 0, 20)
	base := time.Now()
	for i := 0; i < 20; i++ {
		samples = append(samples, domain.LearningSample{ID: string(rune('a' + i)), FinalText: string(rune('a' + i)), CreatedAt: base.Add(time.Duration(i) * time.Minute)})
	}
	picked := Representative(samples, 8)
	if len(picked) != 8 || picked[len(picked)-1].FinalText != "t" || picked[0].FinalText != "a" {
		t.Fatalf("representative = %+v", picked)
	}
	ranked := Rank(Query{Source: "今天加班好累"}, []domain.LearningSample{
		{ID: "1", SourceText: "周末去哪玩"}, {ID: "2", SourceText: "今天加班好累啊"},
	}, 1)
	if len(ranked) != 1 || ranked[0].ID != "2" {
		t.Fatalf("rank = %+v", ranked)
	}
}

func waitIdle(t *testing.T, svc *Service) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		svc.mu.Lock()
		busy := svc.distilling
		svc.mu.Unlock()
		if !busy {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("distillation did not finish")
}
