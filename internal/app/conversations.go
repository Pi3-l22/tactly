package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Pi3-l22/tactly/internal/apperr"
	"github.com/Pi3-l22/tactly/internal/backup"
	"github.com/Pi3-l22/tactly/internal/domain"
	"github.com/Pi3-l22/tactly/internal/store"
)

// MessagePage is a page of a conversation.
type MessagePage struct {
	Messages []domain.Message `json:"messages"`
	HasMore  bool             `json:"hasMore"`
}

func (a *App) checkConversation(ctx context.Context, contactID string) error {
	if contactID == domain.QuickChatContactID {
		return nil
	}
	_, err := a.store.Contact(ctx, contactID)
	return err
}

// Messages returns a page of messages (oldest first).
func (a *App) Messages(ctx context.Context, contactID, before string, limit int) (MessagePage, error) {
	if err := a.checkConversation(ctx, contactID); err != nil {
		return MessagePage{}, err
	}
	messages, hasMore, err := a.store.Messages(ctx, contactID, before, limit)
	return MessagePage{Messages: messages, HasMore: hasMore}, err
}

// NewMessage is a manually recorded message.
type NewMessage struct {
	Role    domain.Role `json:"role"`
	Content string      `json:"content"`
}

// AddMessages records messages typed or imported by the user.
func (a *App) AddMessages(ctx context.Context, contactID string, entries []NewMessage, source domain.Source) ([]domain.Message, error) {
	if err := a.checkConversation(ctx, contactID); err != nil {
		return nil, err
	}
	if len(entries) == 0 || len(entries) > 500 {
		return nil, apperr.Invalid("messages", "add between 1 and 500 messages")
	}
	if source != domain.SourceImported {
		source = domain.SourceManual
	}
	base := time.Now().UTC().Add(-time.Duration(len(entries)) * time.Millisecond)
	messages := make([]domain.Message, 0, len(entries))
	for index, entry := range entries {
		content := strings.TrimSpace(entry.Content)
		if entry.Role != domain.RoleThem && entry.Role != domain.RoleMe {
			return nil, apperr.Invalid("role", "role must be them or me")
		}
		if content == "" {
			continue
		}
		if domain.Runes(content) > domain.MaxMessageRunes {
			return nil, apperr.Invalid("content", "the message is too long")
		}
		messages = append(messages, domain.Message{
			ContactID: contactID, Role: entry.Role, Content: content, Source: source,
			CreatedAt: base.Add(time.Duration(index) * time.Millisecond),
		})
	}
	if len(messages) == 0 {
		return nil, apperr.Invalid("content", "message content is required")
	}
	return a.store.InsertMessages(ctx, messages)
}

// MessagePatch updates a message. Nil fields are left unchanged.
type MessagePatch struct {
	Content  *string      `json:"content,omitempty"`
	Selected *int         `json:"selected,omitempty"`
	Role     *domain.Role `json:"role,omitempty"`
}

// UpdateMessage edits content, switches the selected candidate or flips the
// role of a manual message.
func (a *App) UpdateMessage(ctx context.Context, messageID string, patch MessagePatch) (domain.Message, error) {
	message, err := a.store.Message(ctx, messageID)
	if err != nil {
		return message, err
	}
	if patch.Selected != nil {
		index := *patch.Selected
		if index < 0 || index >= len(message.Candidates) {
			return message, apperr.Invalid("selected", "candidate does not exist")
		}
		message.Selected = index
		message.Content = message.Candidates[index].Text
		message.Draft = message.Content
		message.Edited, message.Learned = false, false
	}
	if patch.Content != nil {
		content := strings.TrimSpace(*patch.Content)
		if content == "" {
			return message, apperr.Invalid("content", "message content is required")
		}
		if domain.Runes(content) > domain.MaxMessageRunes {
			return message, apperr.Invalid("content", "the message is too long")
		}
		if message.Role == domain.RoleAnalysis {
			return message, apperr.Invalid("content", "analysis cards cannot be edited")
		}
		if content != message.Content {
			message.Content = content
			message.Learned = false
		}
		message.Edited = message.Source == domain.SourceGenerated && message.Draft != "" && content != message.Draft
	}
	if patch.Role != nil {
		if message.Source == domain.SourceGenerated || (*patch.Role != domain.RoleThem && *patch.Role != domain.RoleMe) {
			return message, apperr.Invalid("role", "only recorded messages can switch between them and me")
		}
		message.Role = *patch.Role
	}
	return a.store.UpdateMessage(ctx, message)
}

// DeleteMessage removes a message.
func (a *App) DeleteMessage(ctx context.Context, messageID string) error {
	return a.store.DeleteMessage(ctx, messageID)
}

// ClearConversation removes all messages of a conversation.
func (a *App) ClearConversation(ctx context.Context, contactID string) error {
	if err := a.checkConversation(ctx, contactID); err != nil {
		return err
	}
	return a.store.ClearMessages(ctx, contactID)
}

// SearchResult is a message search hit with its conversation name.
type SearchResult struct {
	Message     domain.Message `json:"message"`
	ContactName string         `json:"contactName"`
}

// Search finds messages across all conversations.
func (a *App) Search(ctx context.Context, query string) ([]SearchResult, error) {
	messages, err := a.store.SearchMessages(ctx, query, 60)
	if err != nil {
		return nil, err
	}
	contacts, err := a.store.Contacts(ctx)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, contact := range contacts {
		names[contact.ID] = contact.Name
	}
	results := make([]SearchResult, 0, len(messages))
	for _, message := range messages {
		if message.ContactID != domain.QuickChatContactID {
			if _, ok := names[message.ContactID]; !ok {
				continue
			}
		}
		results = append(results, SearchResult{Message: message, ContactName: names[message.ContactID]})
	}
	return results, nil
}

// Learning -----------------------------------------------------------------------

// LearningStatus returns the learning summary.
func (a *App) LearningStatus(ctx context.Context) domain.LearningStatus {
	return a.learning.Status(ctx)
}

// Adopt turns an edited generated message into a learning sample.
func (a *App) Adopt(ctx context.Context, messageID string) (domain.Message, domain.LearningStatus, error) {
	message, err := a.store.Message(ctx, messageID)
	if err != nil {
		return message, domain.LearningStatus{}, err
	}
	if message.Role != domain.RoleMe || message.Source != domain.SourceGenerated || message.Generation == nil {
		return message, domain.LearningStatus{}, apperr.Invalid("messageID", "only generated replies can be adopted")
	}
	if message.Learned {
		return message, a.learning.Status(ctx), nil
	}
	if !message.Edited || message.Draft == message.Content {
		return message, domain.LearningStatus{}, apperr.Invalid("content", "edit the message before adopting it")
	}
	relationship := domain.RelationshipUnspecified
	if message.ContactID != "" {
		if contact, err := a.store.Contact(ctx, message.ContactID); err == nil {
			relationship = contact.Relationship
		}
	}
	status, err := a.learning.Adopt(ctx, domain.LearningSample{
		ContactID: message.ContactID, Mode: message.Generation.Mode, SourceText: message.Generation.SourceText,
		DraftText: message.Draft, FinalText: message.Content, StyleID: message.Generation.StyleID, Relationship: relationship,
	})
	if err != nil {
		return message, status, err
	}
	message.Learned = true
	message, err = a.store.UpdateMessage(ctx, message)
	return message, status, err
}

// LearningSamples lists samples.
func (a *App) LearningSamples(ctx context.Context, contactID string, limit, offset int) ([]domain.LearningSample, error) {
	if contactID == "" {
		contactID = "*"
	}
	return a.learning.Samples(ctx, contactID, limit, offset)
}

// DeleteLearningSample removes a sample.
func (a *App) DeleteLearningSample(ctx context.Context, sampleID string) (domain.LearningStatus, error) {
	return a.learning.DeleteSample(ctx, sampleID)
}

// ClearLearning removes all learning data.
func (a *App) ClearLearning(ctx context.Context) (domain.LearningStatus, error) {
	return a.learning.Clear(ctx)
}

// RebuildLearning re-distils voice profiles.
func (a *App) RebuildLearning(ctx context.Context) domain.LearningStatus {
	return a.learning.Rebuild(ctx)
}

// Backup -------------------------------------------------------------------------

// ExportOptions configures a backup.
type ExportOptions struct {
	Password    string `json:"password"`
	IncludeKeys bool   `json:"includeKeys"`
}

// ExportedFile is a generated backup.
type ExportedFile struct {
	Name string `json:"name"`
	Data []byte `json:"-"`
}

// ExportBackup builds a backup file.
func (a *App) ExportBackup(ctx context.Context, options ExportOptions) (ExportedFile, error) {
	if options.IncludeKeys && options.Password == "" {
		return ExportedFile{}, apperr.Invalid("password", "a password is required to include API keys")
	}
	snapshot, err := a.store.Snapshot(ctx, options.IncludeKeys)
	if err != nil {
		return ExportedFile{}, err
	}
	now := time.Now()
	data, err := backup.Encode(snapshot, options.Password, a.cfg.Version, now)
	if err != nil {
		return ExportedFile{}, err
	}
	return ExportedFile{Name: fmt.Sprintf("tactly-backup-%s%s", now.Format("20060102-150405"), backup.FileExt), Data: data}, nil
}

// SaveBackupFile exports and saves through the native dialog (desktop).
func (a *App) SaveBackupFile(ctx context.Context, options ExportOptions) (string, error) {
	if a.cfg.Platform == nil {
		return "", apperr.New(apperr.Forbidden)
	}
	file, err := a.ExportBackup(ctx, options)
	if err != nil {
		return "", err
	}
	return a.cfg.Platform.SaveFile(ctx, file.Name, file.Data)
}

// BackupPreview describes a backup before import.
type BackupPreview struct {
	Header  backup.Header `json:"header"`
	Summary store.Summary `json:"summary"`
}

// PreviewBackup decrypts a backup and summarises it.
func (a *App) PreviewBackup(data []byte, password string) (BackupPreview, error) {
	header, err := backup.Inspect(data)
	if err != nil {
		return BackupPreview{}, err
	}
	if header.Encrypted && password == "" {
		return BackupPreview{Header: header}, apperr.New(apperr.BackupPassword)
	}
	snapshot, header, err := backup.Decode(data, password)
	if err != nil {
		return BackupPreview{Header: header}, err
	}
	return BackupPreview{Header: header, Summary: snapshot.Summary()}, nil
}

// ImportBackup restores a backup.
func (a *App) ImportBackup(ctx context.Context, data []byte, password string, mode store.ImportMode) (BackupPreview, error) {
	if mode != store.ImportMerge && mode != store.ImportReplace {
		return BackupPreview{}, apperr.Invalid("mode", "mode must be merge or replace")
	}
	snapshot, header, err := backup.Decode(data, password)
	if err != nil {
		return BackupPreview{Header: header}, err
	}
	if err := a.store.Import(ctx, snapshot, mode); err != nil {
		return BackupPreview{Header: header}, err
	}
	return BackupPreview{Header: header, Summary: snapshot.Summary()}, nil
}
