// Package app implements every use case of Tactly on top of the store, the
// LLM clients, the prompt builder and the output guard. Both the desktop shell
// and the self-hosted server expose this package through internal/api.
package app

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Pi3-l22/tactly/internal/apperr"
	"github.com/Pi3-l22/tactly/internal/domain"
	"github.com/Pi3-l22/tactly/internal/learning"
	"github.com/Pi3-l22/tactly/internal/llm"
	"github.com/Pi3-l22/tactly/internal/prompt"
	"github.com/Pi3-l22/tactly/internal/secrets"
	"github.com/Pi3-l22/tactly/internal/store"
)

// Mode is the runtime shell.
type Mode string

const (
	ModeDesktop Mode = "desktop"
	ModeServer  Mode = "server"
)

// Platform provides native capabilities in the desktop shell.
type Platform interface {
	// SaveFile asks the user where to save data. It returns "" when the user
	// cancels the dialog.
	SaveFile(ctx context.Context, suggestedName string, data []byte) (string, error)
	// OpenPath reveals a file or directory in the system file manager.
	OpenPath(path string) error
	// OpenURL opens an http(s) link in the default browser.
	OpenURL(url string) error
}

// Config configures the application.
type Config struct {
	Mode       Mode
	DataDir    string
	Version    string
	Logger     *slog.Logger
	HTTPClient *http.Client
	// UseKeyring stores the master key in the OS keychain (desktop).
	UseKeyring bool
	// SecretKey overrides the master key (TACTLY_SECRET_KEY).
	SecretKey string
	Platform  Platform
}

// App is the application facade. It is safe for concurrent use.
type App struct {
	cfg      Config
	store    *store.Store
	learning *learning.Service
	logger   *slog.Logger
	http     *http.Client
	sealer   *secrets.Sealer

	mu      sync.Mutex
	streams map[string]context.CancelFunc
	closed  bool
}

// MaxConcurrentGenerations bounds parallel generations.
const MaxConcurrentGenerations = 4

// New opens the data directory and prepares all services.
func New(cfg Config) (*App, error) {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Transport: http.DefaultTransport}
	}
	if cfg.DataDir == "" {
		return nil, apperr.Newf(apperr.Storage, "data directory is not configured")
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, apperr.Wrap(apperr.Storage, err)
	}
	sealer, err := secrets.Load(secrets.Options{DataDir: cfg.DataDir, UseKeyring: cfg.UseKeyring, EnvValue: cfg.SecretKey})
	if err != nil {
		return nil, apperr.Wrap(apperr.Storage, err)
	}
	st, err := store.Open(filepath.Join(cfg.DataDir, "tactly.db"), sealer)
	if err != nil {
		return nil, apperr.Wrap(apperr.Storage, err)
	}
	a := &App{cfg: cfg, store: st, logger: cfg.Logger, http: cfg.HTTPClient, sealer: sealer, streams: map[string]context.CancelFunc{}}
	a.learning = learning.New(st, a.completeJSONWithActive, cfg.Logger)
	return a, nil
}

// NewWithStore is used by tests to inject an existing store.
func NewWithStore(cfg Config, st *store.Store) *App {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{}
	}
	a := &App{cfg: cfg, store: st, logger: cfg.Logger, http: cfg.HTTPClient, streams: map[string]context.CancelFunc{}}
	a.learning = learning.New(st, a.completeJSONWithActive, cfg.Logger)
	return a
}

// Close cancels running work and closes the database.
func (a *App) Close() error {
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return nil
	}
	a.closed = true
	for _, cancel := range a.streams {
		cancel()
	}
	a.mu.Unlock()
	a.learning.Close()
	return a.store.Close()
}

// Store exposes the store to the API layer for auth state.
func (a *App) Store() *store.Store { return a.store }

// Info describes the running instance.
type Info struct {
	Name         string `json:"name"`
	Version      string `json:"version"`
	Mode         Mode   `json:"mode"`
	OS           string `json:"os"`
	Arch         string `json:"arch"`
	DataDir      string `json:"dataDir,omitempty"`
	SecretSource string `json:"secretSource,omitempty"`
	CanSaveFiles bool   `json:"canSaveFiles"`
	CanOpenPaths bool   `json:"canOpenPaths"`
}

// Info returns build and runtime information.
func (a *App) Info() Info {
	info := Info{
		Name: "Tactly", Version: a.cfg.Version, Mode: a.cfg.Mode, OS: runtime.GOOS, Arch: runtime.GOARCH,
		CanSaveFiles: a.cfg.Platform != nil, CanOpenPaths: a.cfg.Platform != nil,
	}
	if a.cfg.Mode == ModeDesktop {
		info.DataDir = a.cfg.DataDir
	}
	if a.sealer != nil {
		info.SecretSource = a.sealer.Source
	}
	return info
}

// Bootstrap is everything the UI needs on start.
type Bootstrap struct {
	Info      Info                  `json:"info"`
	Settings  domain.Settings       `json:"settings"`
	Profile   domain.Profile        `json:"profile"`
	Providers []domain.Provider     `json:"providers"`
	Presets   []llm.Preset          `json:"presets"`
	Styles    []domain.Style        `json:"styles"`
	Contacts  []domain.Contact      `json:"contacts"`
	Learning  domain.LearningStatus `json:"learning"`
	Quick     QuickSummary          `json:"quick"`
}

// QuickSummary describes the quick-chat conversation (no contact).
type QuickSummary struct {
	LastMessage   string    `json:"lastMessage,omitempty"`
	LastMessageAt time.Time `json:"lastMessageAt,omitzero"`
	MessageCount  int       `json:"messageCount"`
}

// Bootstrap loads the initial UI state.
func (a *App) Bootstrap(ctx context.Context) (Bootstrap, error) {
	var b Bootstrap
	var err error
	b.Info = a.Info()
	if b.Settings, err = a.store.Settings(ctx); err != nil {
		return b, err
	}
	if b.Profile, err = a.store.Profile(ctx); err != nil {
		return b, err
	}
	if b.Providers, err = a.store.Providers(ctx); err != nil {
		return b, err
	}
	b.Presets = llm.Presets()
	if b.Styles, err = a.Styles(ctx); err != nil {
		return b, err
	}
	if b.Contacts, err = a.store.Contacts(ctx); err != nil {
		return b, err
	}
	b.Learning = a.learning.Status(ctx)
	b.Quick = a.quickSummary(ctx)
	return b, nil
}

func (a *App) quickSummary(ctx context.Context) QuickSummary {
	messages, _, err := a.store.Messages(ctx, domain.QuickChatContactID, "", 50)
	summary := QuickSummary{}
	if err != nil {
		return summary
	}
	summary.MessageCount = len(messages)
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role.InContext() {
			summary.LastMessage = domain.TrimRunes(messages[i].Content, 80)
			summary.LastMessageAt = messages[i].CreatedAt
			break
		}
	}
	return summary
}

// Settings ----------------------------------------------------------------------

// Settings returns the current settings.
func (a *App) Settings(ctx context.Context) (domain.Settings, error) { return a.store.Settings(ctx) }

// UpdateSettings validates and stores settings.
func (a *App) UpdateSettings(ctx context.Context, settings domain.Settings) (domain.Settings, error) {
	settings = settings.Normalize()
	if settings.ActiveProviderID != "" {
		if _, _, err := a.store.Provider(ctx, settings.ActiveProviderID); err != nil {
			settings.ActiveProviderID = ""
		}
	}
	if settings.VisionProviderID != "" {
		if _, _, err := a.store.Provider(ctx, settings.VisionProviderID); err != nil {
			settings.VisionProviderID = ""
		}
	}
	if _, err := a.resolveStyle(ctx, settings.Defaults.StyleID); err != nil {
		settings.Defaults.StyleID = domain.DefaultStyleID
	}
	settings.VisionModel = domain.TrimRunes(settings.VisionModel, 200)
	if err := a.store.SaveSettings(ctx, settings); err != nil {
		return settings, err
	}
	return settings, nil
}

// Profile returns the user profile.
func (a *App) Profile(ctx context.Context) (domain.Profile, error) { return a.store.Profile(ctx) }

// SaveProfile validates and stores the profile.
func (a *App) SaveProfile(ctx context.Context, profile domain.Profile) (domain.Profile, error) {
	profile, err := profile.Normalize(time.Now())
	if err != nil {
		return profile, err
	}
	return profile, a.store.SaveProfile(ctx, profile)
}

// Styles --------------------------------------------------------------------------

// Styles returns built-in styles followed by custom styles.
func (a *App) Styles(ctx context.Context) ([]domain.Style, error) {
	builtin, err := prompt.BuiltinStyles()
	if err != nil {
		return nil, apperr.Wrap(apperr.Internal, err)
	}
	custom, err := a.store.CustomStyles(ctx)
	if err != nil {
		return nil, err
	}
	return append(builtin, custom...), nil
}

func (a *App) resolveStyle(ctx context.Context, styleID string) (domain.Style, error) {
	if style, ok := prompt.BuiltinStyle(styleID); ok {
		return style, nil
	}
	style, err := a.store.CustomStyle(ctx, styleID)
	if apperr.Is(err, apperr.NotFound) {
		return style, apperr.Invalid("styleID", "unknown style")
	}
	return style, err
}

// SaveStyle creates or updates a custom style.
func (a *App) SaveStyle(ctx context.Context, style domain.Style) (domain.Style, error) {
	if _, builtin := prompt.BuiltinStyle(style.ID); builtin {
		return style, apperr.Newf(apperr.Forbidden, "built-in styles cannot be modified")
	}
	style, err := style.NormalizeCustom()
	if err != nil {
		return style, err
	}
	return a.store.SaveCustomStyle(ctx, style)
}

// DeleteStyle removes a custom style and resets defaults that referenced it.
func (a *App) DeleteStyle(ctx context.Context, styleID string) error {
	if _, builtin := prompt.BuiltinStyle(styleID); builtin {
		return apperr.Newf(apperr.Forbidden, "built-in styles cannot be deleted")
	}
	if err := a.store.DeleteCustomStyle(ctx, styleID); err != nil {
		return err
	}
	settings, err := a.store.Settings(ctx)
	if err == nil && settings.Defaults.StyleID == styleID {
		settings.Defaults.StyleID = domain.DefaultStyleID
		_ = a.store.SaveSettings(ctx, settings)
	}
	return nil
}

// StylePack is a shareable collection of custom styles.
type StylePack struct {
	Format  string           `json:"format"`
	Version int              `json:"version"`
	Styles  []StylePackEntry `json:"styles"`
}

// StylePackEntry is one shared style.
type StylePackEntry struct {
	Name    string `json:"name"`
	Summary string `json:"summary,omitempty"`
	Icon    string `json:"icon,omitempty"`
	Prompt  string `json:"prompt"`
}

const stylePackFormat = "tactly-styles"

// ExportStyles returns the selected (or all) custom styles as a pack.
func (a *App) ExportStyles(ctx context.Context, ids []string) (StylePack, error) {
	styles, err := a.store.CustomStyles(ctx)
	if err != nil {
		return StylePack{}, err
	}
	wanted := map[string]bool{}
	for _, styleID := range ids {
		wanted[styleID] = true
	}
	pack := StylePack{Format: stylePackFormat, Version: 1, Styles: []StylePackEntry{}}
	for _, style := range styles {
		if len(wanted) == 0 || wanted[style.ID] {
			pack.Styles = append(pack.Styles, StylePackEntry{Name: style.Name, Summary: style.Summary, Icon: style.Icon, Prompt: style.Prompt})
		}
	}
	return pack, nil
}

// ImportStyles adds every valid style from a pack.
func (a *App) ImportStyles(ctx context.Context, pack StylePack) ([]domain.Style, error) {
	if pack.Format != stylePackFormat || len(pack.Styles) == 0 || len(pack.Styles) > 200 {
		return nil, apperr.Invalid("file", "not a Tactly style pack")
	}
	imported := []domain.Style{}
	for _, entry := range pack.Styles {
		style, err := domain.Style{Name: entry.Name, Summary: entry.Summary, Icon: entry.Icon, Prompt: entry.Prompt}.NormalizeCustom()
		if err != nil {
			continue
		}
		saved, err := a.store.SaveCustomStyle(ctx, style)
		if err != nil {
			return imported, err
		}
		imported = append(imported, saved)
	}
	if len(imported) == 0 {
		return nil, apperr.Invalid("file", "the pack contains no valid styles")
	}
	return imported, nil
}

// Contacts ------------------------------------------------------------------------

// Contacts lists contacts.
func (a *App) Contacts(ctx context.Context) ([]domain.Contact, error) { return a.store.Contacts(ctx) }

// Contact returns one contact.
func (a *App) Contact(ctx context.Context, contactID string) (domain.Contact, error) {
	return a.store.Contact(ctx, contactID)
}

// SaveContact creates (empty ID) or updates a contact.
func (a *App) SaveContact(ctx context.Context, contact domain.Contact) (domain.Contact, error) {
	contact, err := contact.Normalize(time.Now())
	if err != nil {
		return contact, err
	}
	if contact.DefaultStyleID != "" {
		if _, err := a.resolveStyle(ctx, contact.DefaultStyleID); err != nil {
			contact.DefaultStyleID = ""
		}
	}
	if contact.ID == "" {
		count, err := a.store.CountContacts(ctx)
		if err != nil {
			return contact, err
		}
		if count >= domain.MaxContacts {
			return contact, apperr.Newf(apperr.InvalidInput, "you can save up to %d contacts", domain.MaxContacts)
		}
	}
	return a.store.SaveContact(ctx, contact)
}

// DeleteContact removes a contact with its history and learning data.
func (a *App) DeleteContact(ctx context.Context, contactID string) error {
	return a.store.DeleteContact(ctx, contactID)
}

// Data management -----------------------------------------------------------------

// Stats returns storage statistics.
func (a *App) Stats(ctx context.Context) (store.Stats, error) { return a.store.Stats(ctx) }

// ResetAll deletes all user data.
func (a *App) ResetAll(ctx context.Context) error {
	if _, err := a.learning.Clear(ctx); err != nil {
		return err
	}
	if err := a.store.Wipe(ctx); err != nil {
		return err
	}
	_ = a.store.Vacuum(ctx)
	return nil
}

// OpenDataDir reveals the data directory (desktop only).
func (a *App) OpenDataDir() error {
	if a.cfg.Platform == nil {
		return apperr.New(apperr.Forbidden)
	}
	return a.cfg.Platform.OpenPath(a.cfg.DataDir)
}

// OpenURL opens an external link in the system browser (desktop only).
func (a *App) OpenURL(raw string) error {
	if a.cfg.Platform == nil {
		return apperr.New(apperr.Forbidden)
	}
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return apperr.Invalid("url", "only http(s) links can be opened")
	}
	return a.cfg.Platform.OpenURL(parsed.String())
}
