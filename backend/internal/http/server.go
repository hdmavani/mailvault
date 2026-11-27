package http

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/hdmavani/mailvault/internal/auth"
	"github.com/hdmavani/mailvault/internal/config"
	"github.com/hdmavani/mailvault/internal/domain"
	"github.com/hdmavani/mailvault/internal/email"
	"github.com/hdmavani/mailvault/internal/inbound"
	"github.com/hdmavani/mailvault/internal/mailbox"
	"github.com/hdmavani/mailvault/internal/mailstore"
	"github.com/hdmavani/mailvault/internal/parser"
	"github.com/hdmavani/mailvault/internal/security"
	"github.com/hdmavani/mailvault/internal/settings"
	"github.com/hdmavani/mailvault/internal/templates"
	"github.com/hdmavani/mailvault/internal/user"
	"github.com/hdmavani/mailvault/pkg/logger"
)

// Server encapsulates the HTTP server and its dependencies
type Server struct {
	config       *config.Config
	logger       *logger.Logger
	emailRepo    *email.Repository
	userRepo     *user.Repository
	domainRepo   *domain.Repository
	settingsRepo *settings.Repository
	mailboxRepo  *mailbox.Repository
	templateRepo *templates.Repository
	authService  *auth.Service
	mailStore    *mailstore.Store
	cfIPChecker  *security.CloudflareIPChecker
	hmacVerifier *security.HMACVerifier
	httpServer   *http.Server
}

// New creates a new HTTP server instance
func New(
	cfg *config.Config,
	log *logger.Logger,
	emailRepo *email.Repository,
	userRepo *user.Repository,
	domainRepo *domain.Repository,
	settingsRepo *settings.Repository,
	mailboxRepo *mailbox.Repository,
	templateRepo *templates.Repository,
	authService *auth.Service,
	mailStore *mailstore.Store,
	cfIPChecker *security.CloudflareIPChecker,
	hmacVerifier *security.HMACVerifier,
) *Server {
	return &Server{
		config:       cfg,
		logger:       log,
		emailRepo:    emailRepo,
		userRepo:     userRepo,
		domainRepo:   domainRepo,
		settingsRepo: settingsRepo,
		mailboxRepo:  mailboxRepo,
		templateRepo: templateRepo,
		authService:  authService,
		mailStore:    mailStore,
		cfIPChecker:  cfIPChecker,
		hmacVerifier: hmacVerifier,
	}
}

// Routes builds the HTTP handler with all routes and middleware
func (s *Server) Routes() http.Handler {
	router := chi.NewRouter()

	// Global middleware. Addresses are resolved first, from trusted proxies
	// only, so everything after sees the same client address.
	router.Use(s.cfIPChecker.ResolveAddresses)
	router.Use(s.requestLogger)
	router.Use(s.panicRecovery)
	router.Use(s.corsMiddleware)

	// Health check (no auth required)
	router.Get("/health", s.handleHealth)

	// Auth API
	authHandler := auth.NewHandler(s.authService, s.logger)
	router.Post("/api/login", authHandler.HandleLogin)

	// Inbound email API (Cloudflare IP validation required)
	router.Group(func(r chi.Router) {
		r.Use(s.cfIPChecker.Middleware)

		// Inbound email handler
		inboundHandler := inbound.NewHandler(
			s.config,
			s.logger,
			s.emailRepo,
			s.domainRepo,
			s.mailStore,
			parser.ParseHeaders,
			s.hmacVerifier,
			s.mailboxRepo.OwnerOf,
		)
		r.Post("/api/inbound/email", inboundHandler.Handle)
	})

	// Account API (protected by JWT). Users see the mail of their own
	// addresses; admins see every message.
	router.Group(func(r chi.Router) {
		r.Use(s.authService.Middleware)

		// Current account
		r.Get("/api/me", s.handleGetMe)
		r.Patch("/api/me", s.handleUpdateMe)
		r.Post("/api/user/password", s.handleUpdatePassword)

		r.Get("/api/emails", s.handleListEmails)
		r.Get("/api/emails/unread-count", s.handleUnreadCount)
		r.Get("/api/emails/{id}", s.handleGetEmail)
		r.Delete("/api/emails/{id}", s.handleDeleteEmail)
		r.Post("/api/emails/{id}/archive", s.handleArchiveEmail) // Archive endpoint
		r.Post("/api/emails/{id}/restore", s.handleRestoreEmail)
		r.Delete("/api/emails/{id}/permanent", s.handleDeletePermanently)
		r.Get("/api/emails/{id}/raw", s.handleGetRawEmail)
		r.Post("/api/emails/{id}/read", s.handleMarkRead)
		r.Delete("/api/emails/{id}/read", s.handleMarkUnread)

		// Send API
		r.Post("/api/emails/send", s.handleSendEmail)

		// Draft API
		r.Post("/api/emails/draft", s.handleSaveDraft)

		// Message templates
		r.Get("/api/templates", s.handleListTemplates)
		r.Post("/api/templates", s.handleCreateTemplate)
		r.Put("/api/templates/{id}", s.handleUpdateTemplate)
		r.Delete("/api/templates/{id}", s.handleDeleteTemplate)

		// Domains the account can use (all of them, for admins)
		r.Get("/api/domains", s.handleListDomains)

		// Operator API
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireAdmin)

			// Domain management
			r.Post("/api/domains", s.handleCreateDomain)
			r.Put("/api/domains/{id}", s.handleUpdateDomain)
			r.Delete("/api/domains/{id}", s.handleDeleteDomain)

			// Settings Management
			r.Get("/api/settings", s.handleGetSettings)
			r.Post("/api/settings", s.handleUpdateSettings)

			// Accounts
			r.Get("/api/admin/users", s.handleAdminListUsers)
			r.Post("/api/admin/users", s.handleAdminCreateUser)
			r.Patch("/api/admin/users/{id}", s.handleAdminUpdateUser)
			r.Post("/api/admin/users/{id}/password", s.handleAdminResetPassword)
			r.Delete("/api/admin/users/{id}", s.handleAdminDeleteUser)

			// Addresses a user reads and sends as
			r.Post("/api/admin/users/{id}/mailboxes", s.handleAdminAssignMailbox)
			r.Delete("/api/admin/mailboxes/{address}", s.handleAdminRemoveMailbox)
		})
	})

	return router
}

// Start initializes routes and starts the HTTP server
func (s *Server) Start() error {
	// Create HTTP server
	addr := fmt.Sprintf("%s:%d", s.config.Server.Host, s.config.Server.Port)
	s.httpServer = &http.Server{
		Addr:         addr,
		Handler:      s.Routes(),
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	s.logger.Info("starting HTTP server", "addr", addr)

	// Start server (blocking)
	if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("server error: %w", err)
	}

	return nil
}

// Shutdown gracefully shuts down the HTTP server
func (s *Server) Shutdown(ctx context.Context) error {
	s.logger.Info("shutting down HTTP server")
	return s.httpServer.Shutdown(ctx)
}

// handleHealth returns server health status
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status":"ok"}`))
}
