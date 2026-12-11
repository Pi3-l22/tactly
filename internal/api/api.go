// Package api exposes internal/app over a JSON HTTP API. The same handler is
// mounted inside the desktop webview (via the Wails asset server) and served
// by the self-hosted server, so the frontend has a single transport.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/Pi3-l22/tactly/internal/app"
	"github.com/Pi3-l22/tactly/internal/apperr"
	"github.com/Pi3-l22/tactly/internal/domain"
	"github.com/Pi3-l22/tactly/internal/store"
)

// Options configure the handler.
type Options struct {
	App *app.App
	// Assets is the built frontend (frontend/dist). Nil disables static files.
	Assets fs.FS
	// Emit forwards generation events to the desktop webview. When nil,
	// streaming is only available through Server-Sent Events.
	Emit func(app.Event)
	// Auth enables password login (server mode). Nil disables auth.
	Auth   *Auth
	Logger *slog.Logger
	// SecurityHeaders adds CSP and related headers (server mode).
	SecurityHeaders bool
}

const (
	smallBody = 2 << 20
	largeBody = 96 << 20
)

type handler struct {
	opts Options
	app  *app.App
	log  *slog.Logger
}

// NewHandler builds the HTTP handler.
func NewHandler(opts Options) http.Handler {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	h := &handler{opts: opts, app: opts.App, log: opts.Logger}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.HandleFunc("GET /api/meta", h.meta)
	if opts.Auth != nil {
		mux.HandleFunc("POST /api/auth/login", opts.Auth.login)
		mux.HandleFunc("POST /api/auth/logout", opts.Auth.logout)
	}

	api := http.NewServeMux()
	api.HandleFunc("GET /api/bootstrap", h.bootstrap)
	api.HandleFunc("GET /api/settings", h.getSettings)
	api.HandleFunc("PUT /api/settings", h.putSettings)
	api.HandleFunc("GET /api/profile", h.getProfile)
	api.HandleFunc("PUT /api/profile", h.putProfile)

	api.HandleFunc("GET /api/providers", h.listProviders)
	api.HandleFunc("POST /api/providers", h.saveProvider)
	api.HandleFunc("PUT /api/providers/{id}", h.saveProvider)
	api.HandleFunc("DELETE /api/providers/{id}", h.deleteProvider)
	api.HandleFunc("POST /api/providers/models", h.listModels)
	api.HandleFunc("POST /api/providers/test", h.testProvider)

	api.HandleFunc("GET /api/contacts", h.listContacts)
	api.HandleFunc("POST /api/contacts", h.saveContact)
	api.HandleFunc("GET /api/contacts/{id}", h.getContact)
	api.HandleFunc("PUT /api/contacts/{id}", h.saveContact)
	api.HandleFunc("DELETE /api/contacts/{id}", h.deleteContact)

	api.HandleFunc("GET /api/styles", h.listStyles)
	api.HandleFunc("POST /api/styles", h.saveStyle)
	api.HandleFunc("PUT /api/styles/{id}", h.saveStyle)
	api.HandleFunc("DELETE /api/styles/{id}", h.deleteStyle)
	api.HandleFunc("POST /api/styles/export", h.exportStyles)
	api.HandleFunc("POST /api/styles/import", h.importStyles)

	api.HandleFunc("GET /api/conversations/{contact}/messages", h.listMessages)
	api.HandleFunc("POST /api/conversations/{contact}/messages", h.addMessages)
	api.HandleFunc("DELETE /api/conversations/{contact}/messages", h.clearMessages)
	api.HandleFunc("PATCH /api/messages/{id}", h.updateMessage)
	api.HandleFunc("DELETE /api/messages/{id}", h.deleteMessage)
	api.HandleFunc("POST /api/messages/{id}/adopt", h.adoptMessage)
	api.HandleFunc("GET /api/search", h.search)

	api.HandleFunc("POST /api/generate", h.generate)
	api.HandleFunc("POST /api/generate/cancel", h.cancel)
	api.HandleFunc("POST /api/vision/extract", h.extract)

	api.HandleFunc("GET /api/learning", h.learningStatus)
	api.HandleFunc("DELETE /api/learning", h.clearLearning)
	api.HandleFunc("POST /api/learning/rebuild", h.rebuildLearning)
	api.HandleFunc("GET /api/learning/samples", h.learningSamples)
	api.HandleFunc("DELETE /api/learning/samples/{id}", h.deleteSample)

	api.HandleFunc("POST /api/backup/export", h.exportBackup)
	api.HandleFunc("POST /api/backup/save", h.saveBackup)
	api.HandleFunc("POST /api/backup/preview", h.previewBackup)
	api.HandleFunc("POST /api/backup/import", h.importBackup)
	api.HandleFunc("GET /api/data/stats", h.stats)
	api.HandleFunc("POST /api/data/reset", h.reset)
	api.HandleFunc("POST /api/data/open", h.openDataDir)
	api.HandleFunc("POST /api/open-url", h.openURL)

	protected := http.Handler(api)
	if opts.Auth != nil {
		protected = opts.Auth.require(protected)
	}
	mux.Handle("/api/", csrfGuard(protected))
	if opts.Assets != nil {
		mux.Handle("/", newStatic(opts.Assets))
	}
	var root http.Handler = mux
	if opts.SecurityHeaders {
		root = securityHeaders(root)
	}
	return recoverer(opts.Logger, root)
}

// Helpers ------------------------------------------------------------------------

func decode(w http.ResponseWriter, r *http.Request, limit int64, target any) error {
	body := http.MaxBytesReader(w, r.Body, limit)
	defer body.Close()
	decoder := json.NewDecoder(body)
	if err := decoder.Decode(target); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return apperr.Invalid("body", "the request is too large")
		}
		if errors.Is(err, io.EOF) {
			return apperr.Invalid("body", "the request body is empty")
		}
		return apperr.Invalid("body", "the request body is not valid JSON")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func (h *handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	appErr := apperr.As(err)
	status := apperr.HTTPStatus(appErr.Code)
	if status >= 500 && appErr.Code != apperr.Timeout {
		h.log.Warn("request failed", "method", r.Method, "path", r.URL.Path, "error_code", appErr.Code, "cause", errors.Unwrap(appErr))
	}
	writeJSON(w, status, map[string]any{"error": appErr})
}

func (h *handler) respond(w http.ResponseWriter, r *http.Request, value any, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if value == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func conversationID(r *http.Request) string {
	contact := r.PathValue("contact")
	if contact == "_quick" {
		return domain.QuickChatContactID
	}
	return contact
}

func queryInt(r *http.Request, key string, fallback int) int {
	if value, err := strconv.Atoi(r.URL.Query().Get(key)); err == nil {
		return value
	}
	return fallback
}

// Handlers -------------------------------------------------------------------------

func (h *handler) meta(w http.ResponseWriter, r *http.Request) {
	info := h.app.Info()
	authenticated := true
	if h.opts.Auth != nil {
		authenticated = h.opts.Auth.authenticated(r)
		if !authenticated {
			info.DataDir, info.SecretSource = "", ""
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"info": info, "authRequired": h.opts.Auth != nil, "authenticated": authenticated,
	})
}

func (h *handler) bootstrap(w http.ResponseWriter, r *http.Request) {
	value, err := h.app.Bootstrap(r.Context())
	h.respond(w, r, value, err)
}

func (h *handler) getSettings(w http.ResponseWriter, r *http.Request) {
	value, err := h.app.Settings(r.Context())
	h.respond(w, r, value, err)
}

func (h *handler) putSettings(w http.ResponseWriter, r *http.Request) {
	var settings domain.Settings
	if err := decode(w, r, smallBody, &settings); err != nil {
		h.fail(w, r, err)
		return
	}
	value, err := h.app.UpdateSettings(r.Context(), settings)
	h.respond(w, r, value, err)
}

func (h *handler) getProfile(w http.ResponseWriter, r *http.Request) {
	value, err := h.app.Profile(r.Context())
	h.respond(w, r, value, err)
}

func (h *handler) putProfile(w http.ResponseWriter, r *http.Request) {
	var profile domain.Profile
	if err := decode(w, r, smallBody, &profile); err != nil {
		h.fail(w, r, err)
		return
	}
	value, err := h.app.SaveProfile(r.Context(), profile)
	h.respond(w, r, value, err)
}

func (h *handler) listProviders(w http.ResponseWriter, r *http.Request) {
	value, err := h.app.Providers(r.Context())
	h.respond(w, r, value, err)
}

func (h *handler) saveProvider(w http.ResponseWriter, r *http.Request) {
	var input app.ProviderInput
	if err := decode(w, r, smallBody, &input); err != nil {
		h.fail(w, r, err)
		return
	}
	input.ID = r.PathValue("id")
	value, err := h.app.SaveProvider(r.Context(), input)
	h.respond(w, r, value, err)
}

func (h *handler) deleteProvider(w http.ResponseWriter, r *http.Request) {
	h.respond(w, r, nil, h.app.DeleteProvider(r.Context(), r.PathValue("id")))
}

func (h *handler) listModels(w http.ResponseWriter, r *http.Request) {
	var probe app.ProviderProbe
	if err := decode(w, r, smallBody, &probe); err != nil {
		h.fail(w, r, err)
		return
	}
	value, err := h.app.ListModels(r.Context(), probe)
	h.respond(w, r, value, err)
}

func (h *handler) testProvider(w http.ResponseWriter, r *http.Request) {
	var probe app.ProviderProbe
	if err := decode(w, r, smallBody, &probe); err != nil {
		h.fail(w, r, err)
		return
	}
	value, err := h.app.TestProvider(r.Context(), probe)
	h.respond(w, r, value, err)
}

func (h *handler) listContacts(w http.ResponseWriter, r *http.Request) {
	value, err := h.app.Contacts(r.Context())
	h.respond(w, r, value, err)
}

func (h *handler) getContact(w http.ResponseWriter, r *http.Request) {
	value, err := h.app.Contact(r.Context(), r.PathValue("id"))
	h.respond(w, r, value, err)
}

func (h *handler) saveContact(w http.ResponseWriter, r *http.Request) {
	var contact domain.Contact
	if err := decode(w, r, smallBody, &contact); err != nil {
		h.fail(w, r, err)
		return
	}
	contact.ID = r.PathValue("id")
	value, err := h.app.SaveContact(r.Context(), contact)
	h.respond(w, r, value, err)
}

func (h *handler) deleteContact(w http.ResponseWriter, r *http.Request) {
	h.respond(w, r, nil, h.app.DeleteContact(r.Context(), r.PathValue("id")))
}

func (h *handler) listStyles(w http.ResponseWriter, r *http.Request) {
	value, err := h.app.Styles(r.Context())
	h.respond(w, r, value, err)
}

func (h *handler) saveStyle(w http.ResponseWriter, r *http.Request) {
	var style domain.Style
	if err := decode(w, r, smallBody, &style); err != nil {
		h.fail(w, r, err)
		return
	}
	style.ID = r.PathValue("id")
	value, err := h.app.SaveStyle(r.Context(), style)
	h.respond(w, r, value, err)
}

func (h *handler) deleteStyle(w http.ResponseWriter, r *http.Request) {
	h.respond(w, r, nil, h.app.DeleteStyle(r.Context(), r.PathValue("id")))
}

func (h *handler) exportStyles(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := decode(w, r, smallBody, &body); err != nil {
		h.fail(w, r, err)
		return
	}
	value, err := h.app.ExportStyles(r.Context(), body.IDs)
	h.respond(w, r, value, err)
}

func (h *handler) importStyles(w http.ResponseWriter, r *http.Request) {
	var pack app.StylePack
	if err := decode(w, r, smallBody, &pack); err != nil {
		h.fail(w, r, err)
		return
	}
	value, err := h.app.ImportStyles(r.Context(), pack)
	h.respond(w, r, value, err)
}

func (h *handler) listMessages(w http.ResponseWriter, r *http.Request) {
	value, err := h.app.Messages(r.Context(), conversationID(r), r.URL.Query().Get("before"), queryInt(r, "limit", 100))
	h.respond(w, r, value, err)
}

func (h *handler) addMessages(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Messages []app.NewMessage `json:"messages"`
		Source   domain.Source    `json:"source"`
	}
	if err := decode(w, r, smallBody, &body); err != nil {
		h.fail(w, r, err)
		return
	}
	value, err := h.app.AddMessages(r.Context(), conversationID(r), body.Messages, body.Source)
	h.respond(w, r, value, err)
}

func (h *handler) clearMessages(w http.ResponseWriter, r *http.Request) {
	h.respond(w, r, nil, h.app.ClearConversation(r.Context(), conversationID(r)))
}

func (h *handler) updateMessage(w http.ResponseWriter, r *http.Request) {
	var patch app.MessagePatch
	if err := decode(w, r, smallBody, &patch); err != nil {
		h.fail(w, r, err)
		return
	}
	value, err := h.app.UpdateMessage(r.Context(), r.PathValue("id"), patch)
	h.respond(w, r, value, err)
}

func (h *handler) deleteMessage(w http.ResponseWriter, r *http.Request) {
	h.respond(w, r, nil, h.app.DeleteMessage(r.Context(), r.PathValue("id")))
}

func (h *handler) adoptMessage(w http.ResponseWriter, r *http.Request) {
	message, status, err := h.app.Adopt(r.Context(), r.PathValue("id"))
	h.respond(w, r, map[string]any{"message": message, "learning": status}, err)
}

func (h *handler) search(w http.ResponseWriter, r *http.Request) {
	value, err := h.app.Search(r.Context(), r.URL.Query().Get("q"))
	h.respond(w, r, value, err)
}

func (h *handler) generate(w http.ResponseWriter, r *http.Request) {
	var request app.GenerateRequest
	if err := decode(w, r, smallBody, &request); err != nil {
		h.fail(w, r, err)
		return
	}
	if strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		h.generateSSE(w, r, request)
		return
	}
	// Desktop: events go through the webview bridge; the generation outlives
	// the asset request context, which WebView2 does not cancel reliably.
	result, err := h.app.Generate(context.WithoutCancel(r.Context()), request, h.opts.Emit)
	h.respond(w, r, result, err)
}

func (h *handler) generateSSE(w http.ResponseWriter, r *http.Request, request app.GenerateRequest) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		h.fail(w, r, apperr.Newf(apperr.Internal, "streaming is not supported by this server"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()
	var mu sync.Mutex
	write := func(event app.Event) {
		mu.Lock()
		defer mu.Unlock()
		data, err := json.Marshal(event)
		if err != nil {
			return
		}
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event.Type, data)
		flusher.Flush()
	}
	_, _ = h.app.Generate(r.Context(), request, write)
}

func (h *handler) cancel(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StreamID string `json:"streamID"`
	}
	if err := decode(w, r, smallBody, &body); err != nil {
		h.fail(w, r, err)
		return
	}
	h.app.Cancel(body.StreamID)
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) extract(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Images []app.ImageInput `json:"images"`
	}
	if err := decode(w, r, largeBody, &body); err != nil {
		h.fail(w, r, err)
		return
	}
	value, err := h.app.ExtractScreenshot(r.Context(), body.Images)
	h.respond(w, r, value, err)
}

func (h *handler) learningStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.app.LearningStatus(r.Context()))
}

func (h *handler) clearLearning(w http.ResponseWriter, r *http.Request) {
	value, err := h.app.ClearLearning(r.Context())
	h.respond(w, r, value, err)
}

func (h *handler) rebuildLearning(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.app.RebuildLearning(r.Context()))
}

func (h *handler) learningSamples(w http.ResponseWriter, r *http.Request) {
	value, err := h.app.LearningSamples(r.Context(), r.URL.Query().Get("contact"), queryInt(r, "limit", 50), queryInt(r, "offset", 0))
	h.respond(w, r, value, err)
}

func (h *handler) deleteSample(w http.ResponseWriter, r *http.Request) {
	value, err := h.app.DeleteLearningSample(r.Context(), r.PathValue("id"))
	h.respond(w, r, value, err)
}

func (h *handler) exportBackup(w http.ResponseWriter, r *http.Request) {
	var options app.ExportOptions
	if err := decode(w, r, smallBody, &options); err != nil {
		h.fail(w, r, err)
		return
	}
	file, err := h.app.ExportBackup(r.Context(), options)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+file.Name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(file.Data)
}

func (h *handler) saveBackup(w http.ResponseWriter, r *http.Request) {
	var options app.ExportOptions
	if err := decode(w, r, smallBody, &options); err != nil {
		h.fail(w, r, err)
		return
	}
	path, err := h.app.SaveBackupFile(context.WithoutCancel(r.Context()), options)
	h.respond(w, r, map[string]any{"path": path, "saved": path != ""}, err)
}

type backupBody struct {
	Data     []byte           `json:"data"`
	Password string           `json:"password"`
	Mode     store.ImportMode `json:"mode"`
}

func (h *handler) previewBackup(w http.ResponseWriter, r *http.Request) {
	var body backupBody
	if err := decode(w, r, largeBody, &body); err != nil {
		h.fail(w, r, err)
		return
	}
	value, err := h.app.PreviewBackup(body.Data, body.Password)
	h.respond(w, r, value, err)
}

func (h *handler) importBackup(w http.ResponseWriter, r *http.Request) {
	var body backupBody
	if err := decode(w, r, largeBody, &body); err != nil {
		h.fail(w, r, err)
		return
	}
	value, err := h.app.ImportBackup(r.Context(), body.Data, body.Password, body.Mode)
	h.respond(w, r, value, err)
}

func (h *handler) stats(w http.ResponseWriter, r *http.Request) {
	value, err := h.app.Stats(r.Context())
	h.respond(w, r, value, err)
}

func (h *handler) reset(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Confirm string `json:"confirm"`
	}
	if err := decode(w, r, smallBody, &body); err != nil {
		h.fail(w, r, err)
		return
	}
	if body.Confirm != "RESET" {
		h.fail(w, r, apperr.Invalid("confirm", "type RESET to confirm"))
		return
	}
	h.respond(w, r, nil, h.app.ResetAll(r.Context()))
}

func (h *handler) openDataDir(w http.ResponseWriter, r *http.Request) {
	h.respond(w, r, nil, h.app.OpenDataDir())
}

// Middleware -----------------------------------------------------------------------

// csrfGuard requires a custom header on state-changing requests. Browsers
// cannot add custom headers to cross-site requests without a CORS preflight,
// which this server never approves.
func csrfGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("X-Tactly") != "1" {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": apperr.Newf(apperr.Forbidden, "missing X-Tactly header")})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Referrer-Policy", "no-referrer")
		header.Set("X-Frame-Options", "DENY")
		header.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		header.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; font-src 'self' data:; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}

func recoverer(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if value := recover(); value != nil {
				if value == http.ErrAbortHandler {
					panic(value)
				}
				logger.Error("panic in handler", "path", r.URL.Path, "panic", fmt.Sprint(value))
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": apperr.New(apperr.Internal)})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (h *handler) openURL(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL string `json:"url"`
	}
	if err := decode(w, r, smallBody, &body); err != nil {
		h.fail(w, r, err)
		return
	}
	h.respond(w, r, nil, h.app.OpenURL(body.URL))
}
