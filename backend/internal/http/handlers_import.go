package http

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/hdmavani/mailvault/internal/importer"
)

// Importing mail from another provider: admins only, from a dashboard
// session. The dashboard drives it one message per request, so each request
// stays short, a failed message doesn't stop the rest, and nothing about an
// import lives on the server between requests. A Resend API key is sent with
// each request and used for it only: never stored, logged or returned.

// importTimeout is how long one import request may take: one message, which
// may be large and come over a slow link
const importTimeout = 5 * time.Minute

func (s *Server) importer() *importer.Importer {
	return &importer.Importer{
		Store:     s.mailStore,
		Emails:    s.emailRepo,
		Domains:   s.domainRepo,
		Mailboxes: s.mailboxRepo,
		Log:       s.logger,
		MaxSize:   s.config.Storage.MaxSizeBytes,
	}
}

// extendDeadlines gives one import request longer than the server's default
// 30 seconds, for a large upload or download
func extendDeadlines(w http.ResponseWriter) {
	rc := http.NewResponseController(w)
	deadline := time.Now().Add(importTimeout)
	rc.SetReadDeadline(deadline)
	rc.SetWriteDeadline(deadline)
}

// importTarget resolves the mailbox an import writes to, answering the
// request itself when it can't
func (s *Server) importTarget(w http.ResponseWriter, r *http.Request, im *importer.Importer, address string) (importer.Target, bool) {
	t, err := im.Resolve(r.Context(), address)
	switch {
	case errors.Is(err, importer.ErrInvalidAddress), errors.Is(err, importer.ErrUnknownDomain):
		http.Error(w, err.Error(), http.StatusBadRequest)
		return t, false
	case err != nil:
		s.logger.ErrorContext(r.Context(), "failed to resolve import mailbox", "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return t, false
	}
	return t, true
}

// importResult answers with what happened to one message
func (s *Server) importResult(w http.ResponseWriter, r *http.Request, res *importer.Result, err error, source string) {
	ctx := r.Context()
	switch {
	case errors.Is(err, importer.ErrTooLarge):
		http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		return
	case err != nil:
		var re *importer.ResendError
		if errors.As(err, &re) {
			http.Error(w, re.Error(), http.StatusBadGateway)
			return
		}
		s.logger.WarnContext(ctx, "import failed", "source", source, "error", err)
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	if !res.Duplicate {
		if actor, ok := s.currentUser(w, r); ok {
			s.logger.AuditAdmin(ctx, "email.import."+source, actor.ID, res.ID)
		}
	}
	respondJSON(w, http.StatusOK, res)
}

// POST /api/admin/import/eml?address=info@example.com
// Body: one raw RFC-822 message, as uploaded
func (s *Server) handleImportEML(w http.ResponseWriter, r *http.Request) {
	extendDeadlines(w)
	im := s.importer()
	t, ok := s.importTarget(w, r, im, r.URL.Query().Get("address"))
	if !ok {
		return
	}
	if im.MaxSize > 0 && r.ContentLength > im.MaxSize {
		http.Error(w, importer.ErrTooLarge.Error(), http.StatusRequestEntityTooLarge)
		return
	}
	res, err := im.Import(r.Context(), t, r.Body, time.Time{})
	s.importResult(w, r, res, err, "eml")
}

type resendListRequest struct {
	APIKey  string `json:"api_key"`
	Address string `json:"address"` // mailbox here to import into
	Source  string `json:"source"`  // address as Resend has it; defaults to Address
	After   string `json:"after"`   // last Resend ID of the previous page
}

type resendListItem struct {
	ID         string    `json:"id"`
	From       string    `json:"from"`
	Subject    string    `json:"subject"`
	ReceivedAt time.Time `json:"received_at"`
	Imported   bool      `json:"imported"` // the mailbox already holds its Message-ID
}

// POST /api/admin/import/resend/list
// One page (up to 100) of the mail Resend received for an address, marking
// what the mailbox already holds
func (s *Server) handleResendList(w http.ResponseWriter, r *http.Request) {
	var req resendListRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	im := s.importer()
	t, ok := s.importTarget(w, r, im, req.Address)
	if !ok {
		return
	}
	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = t.Mailbox
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	page, err := s.newResend(req.APIKey).List(ctx, source, strings.TrimSpace(req.After))
	if err != nil {
		var re *importer.ResendError
		if errors.As(err, &re) {
			http.Error(w, re.Error(), http.StatusBadGateway)
			return
		}
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}

	items := make([]resendListItem, 0, len(page.Emails))
	for _, e := range page.Emails {
		item := resendListItem{ID: e.ID, From: e.From, Subject: e.Subject, ReceivedAt: e.CreatedAt}
		if e.MessageID != "" {
			if item.Imported, err = s.emailRepo.HasMessageID(r.Context(), t.Mailbox, e.MessageID); err != nil {
				s.logger.ErrorContext(r.Context(), "failed to check imported message", "error", err)
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
				return
			}
		}
		items = append(items, item)
	}
	next := ""
	if page.HasMore && len(page.Emails) > 0 {
		next = page.Emails[len(page.Emails)-1].ID
	}
	respondJSON(w, http.StatusOK, map[string]any{"emails": items, "next": next})
}

// POST /api/admin/import/resend/email
// Downloads one message Resend received and stores it in the mailbox
func (s *Server) handleResendImport(w http.ResponseWriter, r *http.Request) {
	extendDeadlines(w)
	var req struct {
		APIKey  string `json:"api_key"`
		Address string `json:"address"`
		ID      string `json:"id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	im := s.importer()
	t, ok := s.importTarget(w, r, im, req.Address)
	if !ok {
		return
	}
	raw, receivedAt, err := s.newResend(req.APIKey).Raw(r.Context(), strings.TrimSpace(req.ID))
	if err != nil {
		s.importResult(w, r, nil, err, "resend")
		return
	}
	defer raw.Close()
	res, err := im.Import(r.Context(), t, raw, receivedAt)
	s.importResult(w, r, res, err, "resend")
}
