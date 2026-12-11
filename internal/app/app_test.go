package app

import (
	"context"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Pi3-l22/tactly/internal/apperr"
	"github.com/Pi3-l22/tactly/internal/domain"
	"github.com/Pi3-l22/tactly/internal/mockllm"
	"github.com/Pi3-l22/tactly/internal/store"
)

type fixture struct {
	app     *App
	mock    *mockllm.Server
	contact domain.Contact
}

func setup(t *testing.T) fixture {
	t.Helper()
	mock := &mockllm.Server{}
	server := httptest.NewServer(mock)
	t.Cleanup(server.Close)
	a, err := New(Config{Mode: ModeServer, DataDir: t.TempDir(), Version: "test", SecretKey: "test-secret", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	ctx := context.Background()
	key := "sk-mock"
	if _, err := a.SaveProvider(ctx, ProviderInput{Provider: domain.Provider{Preset: "custom", Name: "Mock", Kind: "openai", BaseURL: server.URL + "/v1", Model: "mock-chat"}, APIKey: &key}); err != nil {
		t.Fatal(err)
	}
	contact, err := a.SaveContact(ctx, domain.Contact{Name: "小雨", Relationship: domain.RelationshipAmbiguous})
	if err != nil {
		t.Fatal(err)
	}
	return fixture{app: a, mock: mock, contact: contact}
}

func TestFirstProviderBecomesActive(t *testing.T) {
	f := setup(t)
	settings, _ := f.app.Settings(context.Background())
	if settings.ActiveProviderID == "" {
		t.Fatal("first provider was not activated")
	}
	result, err := f.app.TestProvider(context.Background(), ProviderProbe{ProviderID: settings.ActiveProviderID})
	if err != nil || !result.OK || result.Reply != "OK" {
		t.Fatalf("test provider: %+v %v", result, err)
	}
	models, err := f.app.ListModels(context.Background(), ProviderProbe{ProviderID: settings.ActiveProviderID})
	if err != nil || len(models) != 2 {
		t.Fatalf("models: %+v %v", models, err)
	}
}

func TestReplyStreamsAndPersists(t *testing.T) {
	f := setup(t)
	var mu sync.Mutex
	var events []Event
	result, err := f.app.Generate(context.Background(), GenerateRequest{
		StreamID: "s1", ContactID: f.contact.ID, Mode: domain.ModeReply, Text: "今天好累啊", Candidates: 2,
	}, func(e Event) {
		mu.Lock()
		events = append(events, e)
		mu.Unlock()
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Input == nil || result.Input.Role != domain.RoleThem || result.Input.Content != "今天好累啊" {
		t.Fatalf("input %+v", result.Input)
	}
	out := result.Output
	if out.Role != domain.RoleMe || len(out.Candidates) != 2 || out.Content != out.Candidates[0].Text || out.Draft != out.Content {
		t.Fatalf("output %+v", out)
	}
	if out.Generation == nil || out.Generation.Model != "mock-chat" || out.Generation.SourceText != "今天好累啊" {
		t.Fatalf("generation meta %+v", out.Generation)
	}
	types := map[string]int{}
	for _, e := range events {
		types[e.Type]++
	}
	if types["input"] != 1 || types["delta"] == 0 || types["candidate"] != 2 || types["done"] != 1 {
		t.Fatalf("events %+v", types)
	}
	page, _ := f.app.Messages(context.Background(), f.contact.ID, "", 50)
	if len(page.Messages) != 2 {
		t.Fatalf("persisted %d messages", len(page.Messages))
	}
	contacts, _ := f.app.Contacts(context.Background())
	if contacts[0].LastMessage != out.Content {
		t.Fatalf("contact summary not updated: %+v", contacts[0])
	}
}

func TestRegenerateSelectEditAndAdopt(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	first, err := f.app.Generate(ctx, GenerateRequest{ContactID: f.contact.ID, Mode: domain.ModeReply, Text: "今天好累啊", Candidates: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	again, err := f.app.Generate(ctx, GenerateRequest{RegenerateMessageID: first.Output.ID, Candidates: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if again.Output.ID != first.Output.ID || len(again.Output.Candidates) != 2 || again.Output.Selected != 1 {
		t.Fatalf("regenerate %+v", again.Output)
	}
	zero := 0
	selected, err := f.app.UpdateMessage(ctx, first.Output.ID, MessagePatch{Selected: &zero})
	if err != nil || selected.Content != selected.Candidates[0].Text {
		t.Fatalf("select %+v %v", selected, err)
	}
	if _, _, err := f.app.Adopt(ctx, first.Output.ID); !apperr.Is(err, apperr.InvalidInput) {
		t.Fatalf("adopting an unedited message must fail: %v", err)
	}
	edited := "辛苦啦，早点睡，明天请你喝奶茶"
	message, err := f.app.UpdateMessage(ctx, first.Output.ID, MessagePatch{Content: &edited})
	if err != nil || !message.Edited {
		t.Fatalf("edit %+v %v", message, err)
	}
	if _, _, err := f.app.Adopt(ctx, first.Output.ID); !apperr.Is(err, apperr.Forbidden) {
		t.Fatalf("learning is off by default: %v", err)
	}
	settings, _ := f.app.Settings(ctx)
	settings.LearningEnabled = true
	if _, err := f.app.UpdateSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	adopted, status, err := f.app.Adopt(ctx, first.Output.ID)
	if err != nil || !adopted.Learned || status.SampleCount != 1 {
		t.Fatalf("adopt %+v %+v %v", adopted, status, err)
	}
}

func TestPolishOpenerAndAnalyze(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	polish, err := f.app.Generate(ctx, GenerateRequest{ContactID: f.contact.ID, Mode: domain.ModePolish, Text: "我想周末约你出去"}, nil)
	if err != nil || polish.Input.Role != domain.RoleDraft || !strings.Contains(polish.Output.Content, "周末约你出去") {
		t.Fatalf("polish %+v %v", polish, err)
	}
	opener, err := f.app.Generate(ctx, GenerateRequest{ContactID: f.contact.ID, Mode: domain.ModeOpener}, nil)
	if err != nil || opener.Input != nil || opener.Output.Content == "" {
		t.Fatalf("opener %+v %v", opener, err)
	}
	analysis, err := f.app.Generate(ctx, GenerateRequest{ContactID: f.contact.ID, Mode: domain.ModeAnalyze, Text: "今天好累"}, nil)
	if err != nil || analysis.Output.Role != domain.RoleAnalysis || analysis.Output.Analysis == nil || len(analysis.Output.Analysis.Suggestions) != 2 {
		t.Fatalf("analysis %+v %v", analysis.Output, err)
	}
	// Reply with empty text answers the latest message from the contact.
	reply, err := f.app.Generate(ctx, GenerateRequest{ContactID: f.contact.ID, Mode: domain.ModeReply}, nil)
	if err != nil || reply.Input == nil || reply.Input.Content != "今天好累" {
		t.Fatalf("reply to latest %+v %v", reply, err)
	}
}

func TestRepairPathAndQuickChat(t *testing.T) {
	f := setup(t)
	f.mock.Override = func(system, last string) string {
		if strings.Contains(system, "当前模式：reply") && !strings.Contains(system, "一次且仅一次") {
			return "方案一：好的\n方案二：可以"
		}
		return ""
	}
	result, err := f.app.Generate(context.Background(), GenerateRequest{Mode: domain.ModeReply, Text: "周末有空吗"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Output.Candidates[0].Repaired || result.Output.ContactID != "" {
		t.Fatalf("expected repaired quick-chat output: %+v", result.Output)
	}
	boot, _ := f.app.Bootstrap(context.Background())
	if boot.Quick.MessageCount != 2 || len(boot.Styles) < 20 || len(boot.Presets) == 0 {
		t.Fatalf("bootstrap %+v", boot.Quick)
	}
}

func TestErrorsAndCancellation(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	if _, err := f.app.Generate(ctx, GenerateRequest{ContactID: f.contact.ID, Mode: domain.ModeReply}, nil); !apperr.Is(err, apperr.NoIncomingMessage) {
		t.Fatalf("empty reply should fail: %v", err)
	}
	if _, err := f.app.Generate(ctx, GenerateRequest{ContactID: "missing", Mode: domain.ModeReply, Text: "x"}, nil); !apperr.Is(err, apperr.NotFound) {
		t.Fatalf("unknown contact should fail: %v", err)
	}
	f.mock.Delay = 30 * time.Millisecond
	done := make(chan error, 1)
	go func() {
		_, err := f.app.Generate(ctx, GenerateRequest{StreamID: "cancel-me", ContactID: f.contact.ID, Mode: domain.ModeReply, Text: "在吗"}, nil)
		done <- err
	}()
	time.Sleep(60 * time.Millisecond)
	f.app.Cancel("cancel-me")
	if err := <-done; !apperr.Is(err, apperr.Cancelled) {
		t.Fatalf("expected cancelled, got %v", err)
	}
	// The input survives so the user can retry from it.
	page, _ := f.app.Messages(ctx, f.contact.ID, "", 10)
	if len(page.Messages) != 1 || page.Messages[0].Content != "在吗" {
		t.Fatalf("input not kept: %+v", page.Messages)
	}
	retry, err := f.app.Generate(ctx, GenerateRequest{ContactID: f.contact.ID, Mode: domain.ModeReply, SourceMessageID: page.Messages[0].ID}, nil)
	if err != nil || retry.Input.ID != page.Messages[0].ID {
		t.Fatalf("retry %+v %v", retry, err)
	}
}

func TestScreenshotImportAndBackup(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	extraction, err := f.app.ExtractScreenshot(ctx, []ImageInput{{MIME: "image/png", Data: []byte{0x89, 'P', 'N', 'G'}}})
	if err != nil || len(extraction.Messages) != 3 || extraction.Messages[0].Role != domain.RoleThem || extraction.ContactName != "小雨" {
		t.Fatalf("extraction %+v %v", extraction, err)
	}
	entries := make([]NewMessage, 0, len(extraction.Messages))
	for _, m := range extraction.Messages {
		entries = append(entries, NewMessage{Role: m.Role, Content: m.Text})
	}
	if _, err := f.app.AddMessages(ctx, f.contact.ID, entries, domain.SourceImported); err != nil {
		t.Fatal(err)
	}
	reply, err := f.app.Generate(ctx, GenerateRequest{ContactID: f.contact.ID, Mode: domain.ModeReply}, nil)
	if err != nil || reply.Input.Content != "想去看那个新上映的电影，一起吗" {
		t.Fatalf("reply after import %+v %v", reply.Input, err)
	}
	file, err := f.app.ExportBackup(ctx, ExportOptions{Password: "password-123", IncludeKeys: true})
	if err != nil {
		t.Fatal(err)
	}
	preview, err := f.app.PreviewBackup(file.Data, "password-123")
	if err != nil || preview.Summary.Messages != 4 || !preview.Summary.IncludesKeys {
		t.Fatalf("preview %+v %v", preview, err)
	}
	if err := f.app.ResetAll(ctx); err != nil {
		t.Fatal(err)
	}
	stats, _ := f.app.Stats(ctx)
	if stats.Messages != 0 || stats.Contacts != 0 {
		t.Fatalf("reset failed %+v", stats)
	}
	if _, err := f.app.ImportBackup(ctx, file.Data, "password-123", store.ImportReplace); err != nil {
		t.Fatal(err)
	}
	stats, _ = f.app.Stats(ctx)
	if stats.Messages != 4 || stats.Contacts != 1 {
		t.Fatalf("restore failed %+v", stats)
	}
	if _, err := f.app.Generate(ctx, GenerateRequest{ContactID: f.contact.ID, Mode: domain.ModeOpener}, nil); err != nil {
		t.Fatalf("restored provider unusable: %v", err)
	}
}

func TestStylesAndPacks(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	style, err := f.app.SaveStyle(ctx, domain.Style{Name: "北方大哥", Prompt: "豪爽、直接、带点幽默"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.SaveStyle(ctx, domain.Style{ID: "warm", Name: "x", Prompt: "y"}); !apperr.Is(err, apperr.Forbidden) {
		t.Fatalf("built-in style modification must fail: %v", err)
	}
	result, err := f.app.Generate(ctx, GenerateRequest{ContactID: f.contact.ID, Mode: domain.ModeReply, Text: "在干嘛", StyleID: style.ID}, nil)
	if err != nil || result.Output.Generation.StyleID != style.ID {
		t.Fatalf("custom style generation %+v %v", result.Output.Generation, err)
	}
	pack, _ := f.app.ExportStyles(ctx, nil)
	imported, err := f.app.ImportStyles(ctx, pack)
	if err != nil || len(imported) != 1 {
		t.Fatalf("import %+v %v", imported, err)
	}
	settings, _ := f.app.Settings(ctx)
	settings.Defaults.StyleID = style.ID
	_, _ = f.app.UpdateSettings(ctx, settings)
	if err := f.app.DeleteStyle(ctx, style.ID); err != nil {
		t.Fatal(err)
	}
	settings, _ = f.app.Settings(ctx)
	if settings.Defaults.StyleID != domain.DefaultStyleID {
		t.Fatalf("default style not reset")
	}
}
