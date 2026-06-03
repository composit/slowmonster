// Package web provides the HTTP frontend for slowmonster.
package web

import (
	"context"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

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

// Config holds configuration for the web server.
type Config struct {
	PublicKeyFile       string
	PrivateKeyFile      string
	CookiesSecure       bool
	RPDisplayName       string
	RPID                string
	RPOrigins           []string
	PublicHTTPBaseURL   string
	PollIntervalSeconds int

	// OAuth AS settings.
	IssuerURL   string
	OAuthScopes []string
}

// NewServer creates a configured HTTP server.
func NewServer(port int, cfg Config) (*http.Server, error) {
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

	sessions := internalwa.NewSessions(5 * time.Minute)
	recoveryLimiter := recovery.NewLimiter(time.Now)

	pollIntervalSeconds := cfg.PollIntervalSeconds
	if pollIntervalSeconds <= 0 {
		pollIntervalSeconds = 5
	}

	pollGuard := devicecodes.NewPollGuard(
		time.Duration(pollIntervalSeconds)*time.Second,
		time.Now,
	)
	userCodeLockout := devicecodes.NewUserCodeLockout(time.Now)

	// Background sweep of the poll-guard map; drops entries idle >15min.
	pollGuard.StartSweeper(context.Background(), time.Minute, 15*time.Minute)

	h := &handlers{
		tmpl:                tmpl,
		publicKey:           publicKey,
		wa:                  wa,
		sessions:            sessions,
		recoveryLimiter:     recoveryLimiter,
		privateKeyFile:      cfg.PrivateKeyFile,
		cookiesSecure:       cfg.CookiesSecure,
		publicHTTPBaseURL:   cfg.PublicHTTPBaseURL,
		pollIntervalSeconds: pollIntervalSeconds,
		pollGuard:           pollGuard,
		userCodeLockout:     userCodeLockout,
	}

	h.issuer = oauth.Issuer{
		URL:             cfg.IssuerURL,
		BaseURL:         cfg.PublicHTTPBaseURL,
		ScopesSupported: cfg.OAuthScopes,
	}

	mux := http.NewServeMux()

	// Static files
	staticSub, err := fs.Sub(staticFS, "static")
	if err != nil {
		return nil, fmt.Errorf("creating static sub-filesystem: %w", err)
	}

	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticSub))))

	// Auth routes (no auth middleware)
	mux.HandleFunc("GET /login", h.loginPage)
	mux.HandleFunc("POST /login", h.loginSubmit)
	mux.HandleFunc("POST /logout", h.logout)

	// Health check (no auth — for load balancer probes)
	mux.HandleFunc("GET /healthz", h.healthz)

	// Protected routes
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
	mux.Handle("GET /priority/{n}", h.requireAuth(http.HandlerFunc(h.priorityPage)))

	// Passkeys
	mux.Handle("GET /passkeys", h.requireAuth(http.HandlerFunc(h.passkeysPage)))
	mux.Handle("POST /passkeys/register/begin", h.requireAuth(http.HandlerFunc(h.passkeyRegisterBegin)))
	mux.Handle("POST /passkeys/register/finish", h.requireAuth(http.HandlerFunc(h.passkeyRegisterFinish)))
	mux.Handle("POST /passkeys/{id}/delete", h.requireAuth(http.HandlerFunc(h.passkeyDelete)))

	// Passkey sign-in (no auth — the ceremony itself authenticates)
	mux.HandleFunc("POST /passkeys/login/begin", h.passkeyLoginBegin)
	mux.HandleFunc("POST /passkeys/login/finish", h.passkeyLoginFinish)

	// Recovery codes (authenticated management)
	mux.Handle("GET /recovery-codes/setup", h.requireAuth(http.HandlerFunc(h.recoveryCodesSetup)))
	mux.Handle("GET /recovery-codes", h.requireAuth(http.HandlerFunc(h.recoveryCodesStatus)))
	mux.Handle("POST /recovery-codes/regenerate", h.requireAuth(http.HandlerFunc(h.recoveryCodesRegenerate)))

	// Account recovery (no auth — the code itself authenticates)
	mux.HandleFunc("GET /recover", h.recoverPage)
	mux.HandleFunc("POST /recover", h.recoverSubmit)

	// OAuth device authorization grant (no auth — CLI flow)
	mux.HandleFunc("POST /oauth/device/code", h.oauthDeviceCode)
	mux.HandleFunc("POST /oauth/token", h.oauthToken)

	// OAuth 2.1 AS endpoints
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", h.oauthDiscovery)
	mux.HandleFunc("GET /oauth/jwks", h.oauthJWKS)
	mux.HandleFunc("POST /oauth/register", h.oauthRegister)

	// OAuth authorize + consent (requires login)
	mux.Handle("GET /oauth/authorize", h.requireAuth(http.HandlerFunc(h.oauthAuthorize)))
	mux.Handle("POST /oauth/authorize/consent", h.requireAuth(http.HandlerFunc(h.oauthAuthorizeConsent)))

	// Device activation (authenticated; user approves a CLI sign-in)
	mux.Handle("GET /activate", h.requireAuth(http.HandlerFunc(h.activatePage)))
	mux.Handle("POST /activate", h.requireAuth(http.HandlerFunc(h.activateSubmit)))

	loggedMux := requestLogger(csrfMiddleware(mux))

	server := &http.Server{
		Addr:              fmt.Sprintf(":%d", port),
		Handler:           loggedMux,
		ReadHeaderTimeout: readHeaderTimeout,
	}

	slog.Info("HTTP server configured", "port", port)

	return server, nil
}
