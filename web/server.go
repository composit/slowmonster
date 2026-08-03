// Package web provides the HTTP frontend for slowmonster.
package web

import (
	"context"
	"crypto/ecdsa"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"

	"git.sr.ht/~mr_mattr/slowmonster/internal/devicecodes"
	"git.sr.ht/~mr_mattr/slowmonster/internal/oauth"
	"git.sr.ht/~mr_mattr/slowmonster/internal/recovery"
	internalwa "git.sr.ht/~mr_mattr/slowmonster/internal/webauthn"
)

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static/*
var staticFS embed.FS

const readHeaderTimeout = 10 * time.Second

// maxFormBodyBytes caps request bodies parsed as form data, guarding against
// memory exhaustion from oversized submissions. Forms in this app are tiny;
// 1 MiB is generous headroom.
const maxFormBodyBytes = 1 << 20

// pollGuardMaxIdle is how long an idle poll-guard entry is retained before the
// background sweeper drops it.
const pollGuardMaxIdle = 15 * time.Minute

// Config holds configuration for the web server.
type Config struct {
	PublicKeyFile       string
	PrivateKeyFile      string
	RPDisplayName       string
	RPID                string
	PublicHTTPBaseURL   string
	IssuerURL           string
	RPOrigins           []string
	OAuthScopes         []string
	PollIntervalSeconds int
	CookiesSecure       bool
}

// NewServer creates a configured HTTP server. ctx bounds the lifetime of the
// poll-guard sweeper started by newHandlers.
//
//nolint:gocritic // hugeParam: NewServer is the exported entrypoint; its Config-by-value signature is part of the stable API.
func NewServer(ctx context.Context, port int, cfg Config) (*http.Server, error) {
	tmpl, err := template.New("").Funcs(templateFuncs()).ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("parsing templates: %w", err)
	}

	publicKey, err := parsePublicKey(cfg.PublicKeyFile)
	if err != nil {
		return nil, fmt.Errorf("parsing public key: %w", err)
	}

	wa, err := internalwa.New(internalwa.Config{
		RPDisplayName: cfg.RPDisplayName,
		RPID:          cfg.RPID,
		RPOrigins:     cfg.RPOrigins,
	})
	if err != nil {
		return nil, fmt.Errorf("configuring webauthn: %w", err)
	}

	h := newHandlers(ctx, &cfg, tmpl, publicKey, wa)

	mux := http.NewServeMux()

	staticSub, err := fs.Sub(staticFS, "static")
	if err != nil {
		return nil, fmt.Errorf("creating static sub-filesystem: %w", err)
	}

	registerRoutes(mux, h, staticSub)

	loggedMux := requestLogger(csrfMiddleware(mux))

	server := &http.Server{
		Addr:              fmt.Sprintf(":%d", port),
		Handler:           loggedMux,
		ReadHeaderTimeout: readHeaderTimeout,
	}

	slog.InfoContext(ctx, "HTTP server configured", "port", port)

	return server, nil
}

// newHandlers assembles the handlers struct and its supporting session,
// rate-limit, and poll-guard state, starting the poll-guard sweeper, which
// runs until ctx is canceled.
func newHandlers(ctx context.Context, cfg *Config, tmpl *template.Template, publicKey *ecdsa.PublicKey, wa *webauthn.WebAuthn) *handlers {
	pollIntervalSeconds := cfg.PollIntervalSeconds
	if pollIntervalSeconds <= 0 {
		pollIntervalSeconds = 5
	}

	pollGuard := devicecodes.NewPollGuard(
		time.Duration(pollIntervalSeconds)*time.Second,
		time.Now,
	)

	// Background sweep of the poll-guard map; drops entries idle past pollGuardMaxIdle.
	pollGuard.StartSweeper(ctx, time.Minute, pollGuardMaxIdle)

	h := &handlers{
		tmpl:                tmpl,
		publicKey:           publicKey,
		wa:                  wa,
		sessions:            internalwa.NewSessions(waSessionTTL),
		recoveryLimiter:     recovery.NewLimiter(time.Now),
		privateKeyFile:      cfg.PrivateKeyFile,
		cookiesSecure:       cfg.CookiesSecure,
		publicHTTPBaseURL:   cfg.PublicHTTPBaseURL,
		pollIntervalSeconds: pollIntervalSeconds,
		pollGuard:           pollGuard,
		userCodeLockout:     devicecodes.NewUserCodeLockout(time.Now),
	}

	h.issuer = oauth.Issuer{
		URL:             cfg.IssuerURL,
		BaseURL:         cfg.PublicHTTPBaseURL,
		ScopesSupported: cfg.OAuthScopes,
	}

	return h
}

// registerRoutes wires every HTTP route onto mux.
func registerRoutes(mux *http.ServeMux, h *handlers, staticSub fs.FS) {
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticSub))))

	registerAuthRoutes(mux, h)
	registerTicketRoutes(mux, h)
	registerPasskeyRoutes(mux, h)
	registerRecoveryRoutes(mux, h)
	registerOAuthRoutes(mux, h)
}

// registerAuthRoutes wires login/logout and the health check (no auth).
func registerAuthRoutes(mux *http.ServeMux, h *handlers) {
	mux.HandleFunc("GET /login", h.loginPage)
	mux.HandleFunc("POST /login", h.loginSubmit)
	mux.HandleFunc("POST /logout", h.logout)

	// Health check (no auth — for load balancer probes).
	mux.HandleFunc("GET /healthz", h.healthz)
}

// registerTicketRoutes wires the authenticated ticket/time/amount/report routes.
func registerTicketRoutes(mux *http.ServeMux, h *handlers) {
	mux.Handle("GET /", h.requireAuth(http.HandlerFunc(h.rootTickets)))
	mux.Handle("GET /tickets/new", h.requireAuth(http.HandlerFunc(h.newTicketForm)))
	mux.Handle("POST /tickets", h.requireAuth(http.HandlerFunc(h.createTicket)))
	mux.Handle("GET /tickets/{id}", h.requireAuth(http.HandlerFunc(h.ticketDetail)))
	mux.Handle("GET /tickets/{id}/edit", h.requireAuth(http.HandlerFunc(h.editTicketForm)))
	mux.Handle("POST /tickets/{id}", h.requireAuth(http.HandlerFunc(h.updateTicket)))
	mux.Handle("POST /tickets/reorder", h.requireAuth(http.HandlerFunc(h.reorderTickets)))
	mux.Handle("POST /tickets/{id}/complete", h.requireAuth(http.HandlerFunc(h.toggleComplete)))
	mux.Handle("POST /tickets/{id}/close", h.requireAuth(http.HandlerFunc(h.toggleClosed)))
	mux.Handle("POST /tickets/{id}/start", h.requireAuth(http.HandlerFunc(h.startTimer)))
	mux.Handle("POST /tickets/{id}/stop", h.requireAuth(http.HandlerFunc(h.stopTimer)))
	mux.Handle("POST /tickets/{id}/times", h.requireAuth(http.HandlerFunc(h.createTime)))
	mux.Handle("POST /times/{id}", h.requireAuth(http.HandlerFunc(h.updateTime)))
	mux.Handle("DELETE /times/{id}", h.requireAuth(http.HandlerFunc(h.deleteTime)))
	mux.Handle("POST /tickets/{id}/amounts", h.requireAuth(http.HandlerFunc(h.createAmount)))
	mux.Handle("POST /amounts/{id}", h.requireAuth(http.HandlerFunc(h.updateAmount)))
	mux.Handle("DELETE /amounts/{id}", h.requireAuth(http.HandlerFunc(h.deleteAmount)))
	mux.Handle("POST /settings/timezone", h.requireAuth(http.HandlerFunc(h.setTimezone)))
	mux.Handle("GET /reports", h.requireAuth(http.HandlerFunc(h.reportsIndex)))
	mux.Handle("GET /reports/{name}", h.requireAuth(http.HandlerFunc(h.reportDetail)))
	mux.Handle("GET /priority", h.requireAuth(http.HandlerFunc(h.prioritiesIndex)))
	mux.Handle("GET /priority/unprioritized", h.requireAuth(http.HandlerFunc(h.unprioritizedPage)))
	mux.Handle("GET /priority/unstarted", h.requireAuth(http.HandlerFunc(h.unstartedPage)))
	mux.Handle("GET /priority/{n}", h.requireAuth(http.HandlerFunc(h.priorityPage)))
	mux.Handle("GET /search", h.requireAuth(http.HandlerFunc(h.searchPage)))
}

// registerPasskeyRoutes wires passkey management and sign-in routes.
func registerPasskeyRoutes(mux *http.ServeMux, h *handlers) {
	mux.Handle("GET /passkeys", h.requireAuth(http.HandlerFunc(h.passkeysPage)))
	mux.Handle("POST /passkeys/register/begin", h.requireAuth(http.HandlerFunc(h.passkeyRegisterBegin)))
	mux.Handle("POST /passkeys/register/finish", h.requireAuth(http.HandlerFunc(h.passkeyRegisterFinish)))
	mux.Handle("POST /passkeys/{id}/delete", h.requireAuth(http.HandlerFunc(h.passkeyDelete)))

	// Passkey sign-in (no auth — the ceremony itself authenticates).
	mux.HandleFunc("POST /passkeys/login/begin", h.passkeyLoginBegin)
	mux.HandleFunc("POST /passkeys/login/finish", h.passkeyLoginFinish)
}

// registerRecoveryRoutes wires recovery-code management and account recovery.
func registerRecoveryRoutes(mux *http.ServeMux, h *handlers) {
	mux.Handle("GET /recovery-codes/setup", h.requireAuth(http.HandlerFunc(h.recoveryCodesSetup)))
	mux.Handle("GET /recovery-codes", h.requireAuth(http.HandlerFunc(h.recoveryCodesStatus)))
	mux.Handle("POST /recovery-codes/regenerate", h.requireAuth(http.HandlerFunc(h.recoveryCodesRegenerate)))

	// Account recovery (no auth — the code itself authenticates).
	mux.HandleFunc("GET /recover", h.recoverPage)
	mux.HandleFunc("POST /recover", h.recoverSubmit)
}

// registerOAuthRoutes wires the OAuth device grant, token, AS metadata,
// authorize/consent, and device-activation routes.
func registerOAuthRoutes(mux *http.ServeMux, h *handlers) {
	// OAuth device authorization grant (no auth — CLI flow).
	mux.HandleFunc("POST /oauth/device/code", h.oauthDeviceCode)
	mux.HandleFunc("POST /oauth/token", h.oauthToken)

	// OAuth 2.1 AS endpoints.
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", h.oauthDiscovery)
	mux.HandleFunc("GET /oauth/jwks", h.oauthJWKS)
	mux.HandleFunc("POST /oauth/register", h.oauthRegister)

	// OAuth authorize + consent (requires login).
	mux.Handle("GET /oauth/authorize", h.requireAuth(http.HandlerFunc(h.oauthAuthorize)))
	mux.Handle("POST /oauth/authorize/consent", h.requireAuth(http.HandlerFunc(h.oauthAuthorizeConsent)))

	// Device activation (authenticated; user approves a CLI sign-in).
	mux.Handle("GET /activate", h.requireAuth(http.HandlerFunc(h.activatePage)))
	mux.Handle("POST /activate", h.requireAuth(http.HandlerFunc(h.activateSubmit)))
}
