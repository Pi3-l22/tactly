package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/Pi3-l22/tactly/internal/apperr"
	"github.com/Pi3-l22/tactly/internal/domain"
	"github.com/Pi3-l22/tactly/internal/id"
)

// Contacts ----------------------------------------------------------------------

func scanContact(scanner interface{ Scan(...any) error }, withSummary bool) (domain.Contact, error) {
	var c domain.Contact
	var data string
	var pinned int
	var created, updated int64
	var lastMessage sql.NullString
	var lastAt sql.NullInt64
	var count int
	targets := []any{&c.ID, &c.Name, &pinned, &data, &created, &updated}
	if withSummary {
		targets = append(targets, &lastMessage, &lastAt, &count)
	}
	if err := scanner.Scan(targets...); err != nil {
		return c, err
	}
	contactID, name := c.ID, c.Name
	if err := json.Unmarshal([]byte(data), &c); err != nil {
		return c, err
	}
	c.ID, c.Name, c.Pinned = contactID, name, pinned == 1
	c.CreatedAt, c.UpdatedAt = fromMs(created), fromMs(updated)
	if withSummary {
		c.LastMessage = domain.TrimRunes(lastMessage.String, 80)
		c.LastMessageAt = fromMs(lastAt.Int64)
		c.MessageCount = count
	}
	return c, nil
}

const contactSummaryColumns = `c.id, c.name, c.pinned, c.data, c.created_at, c.updated_at,
	(SELECT content FROM messages m WHERE m.contact_id = c.id AND m.role IN ('them','me') ORDER BY m.created_at DESC, m.id DESC LIMIT 1),
	(SELECT MAX(created_at) FROM messages m WHERE m.contact_id = c.id),
	(SELECT COUNT(*) FROM messages m WHERE m.contact_id = c.id)`

// Contacts lists contacts with their latest message, pinned first and then by
// recent activity.
func (s *Store) Contacts(ctx context.Context) ([]domain.Contact, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+contactSummaryColumns+" FROM contacts c")
	if err != nil {
		return nil, storageErr(err)
	}
	defer rows.Close()
	contacts := []domain.Contact{}
	for rows.Next() {
		c, err := scanContact(rows, true)
		if err != nil {
			return nil, storageErr(err)
		}
		contacts = append(contacts, c)
	}
	return contacts, storageErr(rows.Err())
}

// Contact returns one contact.
func (s *Store) Contact(ctx context.Context, contactID string) (domain.Contact, error) {
	row := s.db.QueryRowContext(ctx, "SELECT "+contactSummaryColumns+" FROM contacts c WHERE c.id = ?", contactID)
	c, err := scanContact(row, true)
	return c, storageErr(err)
}

// CountContacts returns the number of contacts.
func (s *Store) CountContacts(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM contacts").Scan(&count)
	return count, storageErr(err)
}

func contactData(c domain.Contact) string {
	c.ID, c.Name, c.Pinned = "", "", false
	c.LastMessage, c.MessageCount = "", 0
	data, _ := json.Marshal(struct {
		domain.Contact
		CreatedAt     *struct{} `json:"createdAt,omitempty"`
		UpdatedAt     *struct{} `json:"updatedAt,omitempty"`
		LastMessageAt *struct{} `json:"lastMessageAt,omitempty"`
	}{Contact: c})
	return string(data)
}

// SaveContact inserts (empty ID) or updates a contact.
func (s *Store) SaveContact(ctx context.Context, c domain.Contact) (domain.Contact, error) {
	now := s.nowMs()
	pinned := 0
	if c.Pinned {
		pinned = 1
	}
	if c.ID == "" {
		c.ID = id.New()
		if _, err := s.db.ExecContext(ctx, "INSERT INTO contacts(id, name, pinned, data, created_at, updated_at) VALUES(?,?,?,?,?,?)",
			c.ID, c.Name, pinned, contactData(c), now, now); err != nil {
			return c, storageErr(err)
		}
	} else {
		result, err := s.db.ExecContext(ctx, "UPDATE contacts SET name=?, pinned=?, data=?, updated_at=? WHERE id=?",
			c.Name, pinned, contactData(c), now, c.ID)
		if err != nil {
			return c, storageErr(err)
		}
		if affected, _ := result.RowsAffected(); affected == 0 {
			return c, apperr.New(apperr.NotFound)
		}
	}
	return s.Contact(ctx, c.ID)
}

// DeleteContact removes a contact and everything that belongs to it.
func (s *Store) DeleteContact(ctx context.Context, contactID string) error {
	if contactID == "" {
		return apperr.Invalid("id", "contact id is required")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return storageErr(err)
	}
	result, err := tx.ExecContext(ctx, "DELETE FROM contacts WHERE id = ?", contactID)
	if err != nil {
		tx.Rollback()
		return storageErr(err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		tx.Rollback()
		return apperr.New(apperr.NotFound)
	}
	for _, statement := range []string{
		"DELETE FROM messages WHERE contact_id = ?",
		"DELETE FROM learning_samples WHERE contact_id = ?",
	} {
		if _, err := tx.ExecContext(ctx, statement, contactID); err != nil {
			tx.Rollback()
			return storageErr(err)
		}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM voice_profiles WHERE scope = ?", "contact:"+contactID); err != nil {
		tx.Rollback()
		return storageErr(err)
	}
	return storageErr(tx.Commit())
}

// Styles ----------------------------------------------------------------------

// CustomStyles lists user-defined styles.
func (s *Store) CustomStyles(ctx context.Context) ([]domain.Style, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, data, created_at, updated_at FROM styles ORDER BY created_at, id")
	if err != nil {
		return nil, storageErr(err)
	}
	defer rows.Close()
	styles := []domain.Style{}
	for rows.Next() {
		style, err := scanStyle(rows)
		if err != nil {
			return nil, storageErr(err)
		}
		styles = append(styles, style)
	}
	return styles, storageErr(rows.Err())
}

func scanStyle(scanner interface{ Scan(...any) error }) (domain.Style, error) {
	var style domain.Style
	var styleID, data string
	var created, updated int64
	if err := scanner.Scan(&styleID, &data, &created, &updated); err != nil {
		return style, err
	}
	if err := json.Unmarshal([]byte(data), &style); err != nil {
		return style, err
	}
	style.ID, style.CreatedAt, style.UpdatedAt = styleID, fromMs(created), fromMs(updated)
	style.Category, style.Policy, style.Builtin = domain.StyleCustom, domain.PolicyInherit, false
	return style, nil
}

// CustomStyle returns one user-defined style.
func (s *Store) CustomStyle(ctx context.Context, styleID string) (domain.Style, error) {
	row := s.db.QueryRowContext(ctx, "SELECT id, data, created_at, updated_at FROM styles WHERE id = ?", styleID)
	style, err := scanStyle(row)
	return style, storageErr(err)
}

// SaveCustomStyle inserts or updates a user-defined style.
func (s *Store) SaveCustomStyle(ctx context.Context, style domain.Style) (domain.Style, error) {
	payload, _ := json.Marshal(struct {
		Name    string `json:"name"`
		Summary string `json:"summary"`
		Icon    string `json:"icon"`
		Prompt  string `json:"prompt"`
	}{style.Name, style.Summary, style.Icon, style.Prompt})
	now := s.nowMs()
	if style.ID == "" {
		style.ID = "custom-" + id.New()
		if _, err := s.db.ExecContext(ctx, "INSERT INTO styles(id, data, created_at, updated_at) VALUES(?,?,?,?)", style.ID, string(payload), now, now); err != nil {
			return style, storageErr(err)
		}
	} else {
		result, err := s.db.ExecContext(ctx, "UPDATE styles SET data=?, updated_at=? WHERE id=?", string(payload), now, style.ID)
		if err != nil {
			return style, storageErr(err)
		}
		if affected, _ := result.RowsAffected(); affected == 0 {
			return style, apperr.New(apperr.NotFound)
		}
	}
	return s.CustomStyle(ctx, style.ID)
}

// DeleteCustomStyle removes a style.
func (s *Store) DeleteCustomStyle(ctx context.Context, styleID string) error {
	result, err := s.db.ExecContext(ctx, "DELETE FROM styles WHERE id = ?", styleID)
	if err != nil {
		return storageErr(err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return apperr.New(apperr.NotFound)
	}
	return nil
}

// Messages --------------------------------------------------------------------

type messageExtra struct {
	Candidates []domain.Candidate `json:"candidates,omitempty"`
	Selected   int                `json:"selected,omitempty"`
	Draft      string             `json:"draft,omitempty"`
	Edited     bool               `json:"edited,omitempty"`
	Learned    bool               `json:"learned,omitempty"`
	Generation *domain.Generation `json:"generation,omitempty"`
	Analysis   *domain.Analysis   `json:"analysis,omitempty"`
}

const messageColumns = "id, contact_id, role, content, source, extra, created_at, updated_at"

func scanMessage(scanner interface{ Scan(...any) error }) (domain.Message, error) {
	var m domain.Message
	var extra string
	var created, updated int64
	if err := scanner.Scan(&m.ID, &m.ContactID, &m.Role, &m.Content, &m.Source, &extra, &created, &updated); err != nil {
		return m, err
	}
	var e messageExtra
	_ = json.Unmarshal([]byte(extra), &e)
	m.Candidates, m.Selected, m.Draft, m.Edited, m.Learned, m.Generation, m.Analysis = e.Candidates, e.Selected, e.Draft, e.Edited, e.Learned, e.Generation, e.Analysis
	m.CreatedAt, m.UpdatedAt = fromMs(created), fromMs(updated)
	return m, nil
}

func encodeExtra(m domain.Message) string {
	data, _ := json.Marshal(messageExtra{
		Candidates: m.Candidates, Selected: m.Selected, Draft: m.Draft, Edited: m.Edited,
		Learned: m.Learned, Generation: m.Generation, Analysis: m.Analysis,
	})
	return string(data)
}

func collectMessages(rows *sql.Rows) ([]domain.Message, error) {
	defer rows.Close()
	messages := []domain.Message{}
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, storageErr(err)
		}
		messages = append(messages, m)
	}
	return messages, storageErr(rows.Err())
}

func reverse(messages []domain.Message) {
	for i, j := 0, len(messages)-1; i < j; i, j = i+1, j-1 {
		messages[i], messages[j] = messages[j], messages[i]
	}
}

// Messages returns up to limit messages of a conversation in chronological
// order. When before is set, only messages older than that id are returned.
func (s *Store) Messages(ctx context.Context, contactID, before string, limit int) ([]domain.Message, bool, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var rows *sql.Rows
	var err error
	if before != "" {
		var created int64
		if err := s.db.QueryRowContext(ctx, "SELECT created_at FROM messages WHERE id = ?", before).Scan(&created); err != nil {
			return nil, false, storageErr(err)
		}
		rows, err = s.db.QueryContext(ctx, "SELECT "+messageColumns+` FROM messages WHERE contact_id = ? AND (created_at < ? OR (created_at = ? AND id < ?))
			ORDER BY created_at DESC, id DESC LIMIT ?`, contactID, created, created, before, limit+1)
	} else {
		rows, err = s.db.QueryContext(ctx, "SELECT "+messageColumns+" FROM messages WHERE contact_id = ? ORDER BY created_at DESC, id DESC LIMIT ?", contactID, limit+1)
	}
	if err != nil {
		return nil, false, storageErr(err)
	}
	messages, err := collectMessages(rows)
	if err != nil {
		return nil, false, err
	}
	hasMore := len(messages) > limit
	if hasMore {
		messages = messages[:limit]
	}
	reverse(messages)
	return messages, hasMore, nil
}

// ContextMessages returns the newest in-context messages (them/me) created
// before the given message id (exclusive), newest last, within a rune budget.
func (s *Store) ContextMessages(ctx context.Context, contactID, beforeID string, budget int) ([]domain.Message, error) {
	if budget <= 0 {
		return nil, nil
	}
	query := "SELECT " + messageColumns + " FROM messages WHERE contact_id = ? AND role IN ('them','me')"
	args := []any{contactID}
	if beforeID != "" {
		var created int64
		if err := s.db.QueryRowContext(ctx, "SELECT created_at FROM messages WHERE id = ?", beforeID).Scan(&created); err != nil {
			return nil, storageErr(err)
		}
		query += " AND (created_at < ? OR (created_at = ? AND id < ?))"
		args = append(args, created, created, beforeID)
	}
	query += " ORDER BY created_at DESC, id DESC LIMIT 400"
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, storageErr(err)
	}
	all, err := collectMessages(rows)
	if err != nil {
		return nil, err
	}
	used := 0
	selected := make([]domain.Message, 0, len(all))
	for _, m := range all {
		cost := domain.Runes(m.Content) + 4
		if used+cost > budget {
			break
		}
		used += cost
		selected = append(selected, m)
	}
	reverse(selected)
	return selected, nil
}

// Message returns one message.
func (s *Store) Message(ctx context.Context, messageID string) (domain.Message, error) {
	m, err := scanMessage(s.db.QueryRowContext(ctx, "SELECT "+messageColumns+" FROM messages WHERE id = ?", messageID))
	return m, storageErr(err)
}

// InsertMessage stores a new message, assigning ID and timestamps.
func (s *Store) InsertMessage(ctx context.Context, m domain.Message) (domain.Message, error) {
	now := s.now().UTC()
	if m.ID == "" {
		m.ID = id.New()
	}
	if m.CreatedAt.IsZero() {
		m.CreatedAt = now
	}
	m.UpdatedAt = now
	_, err := s.db.ExecContext(ctx, "INSERT INTO messages("+messageColumns+") VALUES(?,?,?,?,?,?,?,?)",
		m.ID, m.ContactID, m.Role, m.Content, m.Source, encodeExtra(m), m.CreatedAt.UnixMilli(), m.UpdatedAt.UnixMilli())
	return m, storageErr(err)
}

// InsertMessages stores several messages in one transaction.
func (s *Store) InsertMessages(ctx context.Context, messages []domain.Message) ([]domain.Message, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, storageErr(err)
	}
	now := s.now().UTC()
	for i := range messages {
		if messages[i].ID == "" {
			messages[i].ID = id.New()
		}
		if messages[i].CreatedAt.IsZero() {
			messages[i].CreatedAt = now
		}
		messages[i].UpdatedAt = now
		m := messages[i]
		if _, err := tx.ExecContext(ctx, "INSERT INTO messages("+messageColumns+") VALUES(?,?,?,?,?,?,?,?)",
			m.ID, m.ContactID, m.Role, m.Content, m.Source, encodeExtra(m), m.CreatedAt.UnixMilli(), m.UpdatedAt.UnixMilli()); err != nil {
			tx.Rollback()
			return nil, storageErr(err)
		}
	}
	return messages, storageErr(tx.Commit())
}

// UpdateMessage replaces the mutable fields of a message.
func (s *Store) UpdateMessage(ctx context.Context, m domain.Message) (domain.Message, error) {
	m.UpdatedAt = s.now().UTC()
	result, err := s.db.ExecContext(ctx, "UPDATE messages SET role=?, content=?, extra=?, updated_at=? WHERE id=?",
		m.Role, m.Content, encodeExtra(m), m.UpdatedAt.UnixMilli(), m.ID)
	if err != nil {
		return m, storageErr(err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return m, apperr.New(apperr.NotFound)
	}
	return m, nil
}

// DeleteMessage removes one message.
func (s *Store) DeleteMessage(ctx context.Context, messageID string) error {
	result, err := s.db.ExecContext(ctx, "DELETE FROM messages WHERE id = ?", messageID)
	if err != nil {
		return storageErr(err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return apperr.New(apperr.NotFound)
	}
	return nil
}

// ClearMessages removes every message of a conversation.
func (s *Store) ClearMessages(ctx context.Context, contactID string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM messages WHERE contact_id = ?", contactID)
	return storageErr(err)
}

// SearchHit is a message search result.
type SearchHit struct {
	Message domain.Message `json:"message"`
}

// SearchMessages performs a case-insensitive substring search.
func (s *Store) SearchMessages(ctx context.Context, query string, limit int) ([]domain.Message, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []domain.Message{}, nil
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(query)
	rows, err := s.db.QueryContext(ctx, "SELECT "+messageColumns+` FROM messages WHERE content LIKE ? ESCAPE '\'
		ORDER BY created_at DESC, id DESC LIMIT ?`, "%"+escaped+"%", limit)
	if err != nil {
		return nil, storageErr(err)
	}
	return collectMessages(rows)
}

// AllMessages returns every message (backup).
func (s *Store) AllMessages(ctx context.Context) ([]domain.Message, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+messageColumns+" FROM messages ORDER BY created_at, id")
	if err != nil {
		return nil, storageErr(err)
	}
	return collectMessages(rows)
}

// Learning --------------------------------------------------------------------

// Samples lists learning samples, newest first. contactID "*" means all.
func (s *Store) Samples(ctx context.Context, contactID string, limit, offset int) ([]domain.LearningSample, error) {
	query := "SELECT data FROM learning_samples"
	args := []any{}
	if contactID != "*" {
		query += " WHERE contact_id = ?"
		args = append(args, contactID)
	}
	query += " ORDER BY created_at DESC, id DESC"
	if limit > 0 {
		query += " LIMIT ? OFFSET ?"
		args = append(args, limit, max(offset, 0))
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, storageErr(err)
	}
	defer rows.Close()
	samples := []domain.LearningSample{}
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, storageErr(err)
		}
		var sample domain.LearningSample
		if json.Unmarshal([]byte(data), &sample) == nil {
			samples = append(samples, sample)
		}
	}
	return samples, storageErr(rows.Err())
}

// CountSamples returns the total number of samples.
func (s *Store) CountSamples(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM learning_samples").Scan(&count)
	return count, storageErr(err)
}

// InsertSample stores a sample and trims the collection to maxSamples.
func (s *Store) InsertSample(ctx context.Context, sample domain.LearningSample, maxSamples int) (domain.LearningSample, error) {
	if sample.ID == "" {
		sample.ID = id.New()
	}
	if sample.CreatedAt.IsZero() {
		sample.CreatedAt = s.now().UTC()
	}
	data, _ := json.Marshal(sample)
	if _, err := s.db.ExecContext(ctx, "INSERT INTO learning_samples(id, contact_id, data, created_at) VALUES(?,?,?,?)",
		sample.ID, sample.ContactID, string(data), sample.CreatedAt.UnixMilli()); err != nil {
		return sample, storageErr(err)
	}
	if maxSamples > 0 {
		_, err := s.db.ExecContext(ctx, `DELETE FROM learning_samples WHERE id IN (
			SELECT id FROM learning_samples ORDER BY created_at DESC, id DESC LIMIT -1 OFFSET ?)`, maxSamples)
		if err != nil {
			return sample, storageErr(err)
		}
	}
	return sample, nil
}

// DeleteSample removes one sample.
func (s *Store) DeleteSample(ctx context.Context, sampleID string) error {
	result, err := s.db.ExecContext(ctx, "DELETE FROM learning_samples WHERE id = ?", sampleID)
	if err != nil {
		return storageErr(err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return apperr.New(apperr.NotFound)
	}
	return nil
}

// ClearLearning removes all samples and voice profiles.
func (s *Store) ClearLearning(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return storageErr(err)
	}
	for _, statement := range []string{"DELETE FROM learning_samples", "DELETE FROM voice_profiles"} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			tx.Rollback()
			return storageErr(err)
		}
	}
	return storageErr(tx.Commit())
}

// VoiceProfile returns a distilled profile or nil.
func (s *Store) VoiceProfile(ctx context.Context, scope string) (*domain.VoiceProfile, error) {
	var data string
	err := s.db.QueryRowContext(ctx, "SELECT data FROM voice_profiles WHERE scope = ?", scope).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, storageErr(err)
	}
	var profile domain.VoiceProfile
	if err := json.Unmarshal([]byte(data), &profile); err != nil {
		return nil, storageErr(err)
	}
	return &profile, nil
}

// VoiceProfiles lists all profiles.
func (s *Store) VoiceProfiles(ctx context.Context) ([]domain.VoiceProfile, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT data FROM voice_profiles ORDER BY scope")
	if err != nil {
		return nil, storageErr(err)
	}
	defer rows.Close()
	profiles := []domain.VoiceProfile{}
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return nil, storageErr(err)
		}
		var profile domain.VoiceProfile
		if json.Unmarshal([]byte(data), &profile) == nil {
			profiles = append(profiles, profile)
		}
	}
	return profiles, storageErr(rows.Err())
}

// PutVoiceProfile stores a profile.
func (s *Store) PutVoiceProfile(ctx context.Context, profile domain.VoiceProfile) error {
	data, _ := json.Marshal(profile)
	_, err := s.db.ExecContext(ctx, `INSERT INTO voice_profiles(scope, data, updated_at) VALUES(?,?,?)
		ON CONFLICT(scope) DO UPDATE SET data = excluded.data, updated_at = excluded.updated_at`, profile.Scope, string(data), s.nowMs())
	return storageErr(err)
}

// DeleteVoiceProfile removes a profile.
func (s *Store) DeleteVoiceProfile(ctx context.Context, scope string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM voice_profiles WHERE scope = ?", scope)
	return storageErr(err)
}
