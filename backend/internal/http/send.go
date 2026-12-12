package http

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hdmavani/mailvault/internal/email"
	"github.com/hdmavani/mailvault/internal/outbound"
)

const (
	// maxAttachmentBytes caps the attachments of one message, before encoding
	maxAttachmentBytes = 25 << 20
	// maxSendBody caps a whole send request: attachments plus the message itself
	maxSendBody = maxAttachmentBytes + 5<<20
)

// Flags that record how far an outgoing message got. A message is stored as
// "sending" before the relay is contacted, so a crash or a refused message
// never leaves it looking delivered.
const (
	flagSending = "sending"
	flagSent    = "sent"
	flagFailed  = "failed"
)

// addressField accepts recipients as one string ("a@x.org, Ann <b@y.org>") or
// as a JSON array of such strings
type addressField []string

func (a *addressField) UnmarshalJSON(data []byte) error {
	var one string
	if err := json.Unmarshal(data, &one); err == nil {
		*a = addressField{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(data, &many); err != nil {
		return errors.New("recipients must be a string or a list of strings")
	}
	*a = many
	return nil
}

type sendEmailRequest struct {
	From       string       `json:"from"`
	To         addressField `json:"to"`
	Cc         addressField `json:"cc,omitempty"`
	Bcc        addressField `json:"bcc,omitempty"`
	Subject    string       `json:"subject"`
	Body       string       `json:"body"`
	InReplyTo  string       `json:"in_reply_to,omitempty"`
	References []string     `json:"references,omitempty"`
	MessageID  string       `json:"message_id,omitempty"`
}

// senderAddress parses a From value, which may carry a display name
// ("Ann <ann@example.org>"), and returns it with the domain it sends as
func senderAddress(from string) (*mail.Address, string, error) {
	addr, err := mail.ParseAddress(from)
	if err != nil {
		return nil, "", errors.New("Invalid From address format")
	}
	at := strings.LastIndex(addr.Address, "@")
	if at < 1 || at == len(addr.Address)-1 {
		return nil, "", errors.New("Invalid From address format")
	}
	return addr, strings.ToLower(addr.Address[at+1:]), nil
}

// displayAddress formats an address for message listings, where names are
// shown as typed rather than in their encoded header form
func displayAddress(a *mail.Address) string {
	if a.Name == "" {
		return a.Address
	}
	return fmt.Sprintf("%s <%s>", a.Name, a.Address)
}

// referenceList reads the references form field, sent either as repeated
// values or as one JSON array
func referenceList(values []string) []string {
	var out []string
	for _, v := range values {
		var list []string
		if strings.HasPrefix(strings.TrimSpace(v), "[") && json.Unmarshal([]byte(v), &list) == nil {
			out = append(out, list...)
		} else if v != "" {
			out = append(out, v)
		}
	}
	return out
}

// readAttachments loads the uploaded files of a send request
func readAttachments(files []*multipart.FileHeader) ([]outbound.Attachment, error) {
	var out []outbound.Attachment
	var total int64
	for _, hdr := range files {
		total += hdr.Size
		if total > maxAttachmentBytes {
			return nil, fmt.Errorf("Attachments are limited to %d MB per message", maxAttachmentBytes>>20)
		}
		f, err := hdr.Open()
		if err != nil {
			return nil, fmt.Errorf("Could not read attachment %q", hdr.Filename)
		}
		content, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("Could not read attachment %q", hdr.Filename)
		}
		out = append(out, outbound.Attachment{
			Filename:    hdr.Filename,
			Content:     content,
			ContentType: hdr.Header.Get("Content-Type"),
		})
	}
	return out, nil
}

// plural picks the singular or plural form of a word for n
func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// handleSendEmail sends a message: straight to the inboxes of recipients on
// domains this server hosts, and through the domain's relay to everyone else
func (s *Server) handleSendEmail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u, ok := s.currentUser(w, r)
	if !ok {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxSendBody)

	var req sendEmailRequest
	var files []*multipart.FileHeader

	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			s.logger.ErrorContext(ctx, "failed to parse multipart form", "error", err)
			http.Error(w, "Invalid multipart form", http.StatusBadRequest)
			return
		}
		defer r.MultipartForm.RemoveAll()

		form := r.MultipartForm.Value
		req.From = r.FormValue("from")
		req.To = form["to"]
		req.Cc = form["cc"]
		req.Bcc = form["bcc"]
		req.Subject = r.FormValue("subject")
		req.Body = r.FormValue("body")
		req.InReplyTo = r.FormValue("in_reply_to")
		req.MessageID = r.FormValue("message_id")
		req.References = referenceList(form["references"])
		files = r.MultipartForm.File["attachments"]
	} else {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			s.logger.ErrorContext(ctx, "failed to decode send request", "error", err)
			http.Error(w, "Invalid request body", http.StatusBadRequest)
			return
		}
	}

	// These values are written into message headers; a line break would let a
	// caller inject headers of their own (extra recipients, spoofed fields)
	headerFields := []string{req.From, req.Subject, req.InReplyTo, req.MessageID}
	for _, list := range [][]string{req.To, req.Cc, req.Bcc, req.References} {
		headerFields = append(headerFields, list...)
	}
	for _, v := range headerFields {
		if strings.ContainsAny(v, "\r\n") {
			http.Error(w, "Header fields must not contain line breaks", http.StatusBadRequest)
			return
		}
	}

	if req.From == "" {
		http.Error(w, "From and To fields are required", http.StatusBadRequest)
		return
	}
	from, fromDomain, err := senderAddress(req.From)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	sendReq := &outbound.SendRequest{
		From:       from,
		Subject:    req.Subject,
		InReplyTo:  req.InReplyTo,
		References: req.References,
	}
	for _, field := range []struct {
		name   string
		values []string
		into   *[]*mail.Address
	}{
		{"To", req.To, &sendReq.To},
		{"Cc", req.Cc, &sendReq.Cc},
		{"Bcc", req.Bcc, &sendReq.Bcc},
	} {
		list, err := outbound.ParseAddressList(field.values...)
		if err != nil {
			http.Error(w, fmt.Sprintf("Invalid %s address: check for typos and separate addresses with commas", field.name), http.StatusBadRequest)
			return
		}
		*field.into = list
	}
	if err := sendReq.Validate(); err != nil {
		if errors.Is(err, outbound.ErrNoRecipients) {
			http.Error(w, "From and To fields are required", http.StatusBadRequest)
		} else {
			http.Error(w, err.Error(), http.StatusBadRequest)
		}
		return
	}

	// Get domain configuration; accounts may only send as their own addresses
	d, err := s.domainRepo.GetByName(ctx, fromDomain)
	if err != nil {
		s.logger.ErrorContext(ctx, "failed to get domain for sending", "domain", fromDomain, "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	allowed, err := s.mayUseAddress(ctx, u, from.Address)
	if err != nil {
		s.logger.ErrorContext(ctx, "failed to check sender address", "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	if d == nil || !allowed {
		http.Error(w, "You can only send from your own addresses", http.StatusForbidden)
		return
	}
	domainName := d.Name

	// Colleagues on domains this server hosts get the message straight in
	// their inbox; only outside addresses go through the relay
	local, external, err := s.splitRecipients(ctx, sendReq.Envelope())
	if err != nil {
		s.logger.ErrorContext(ctx, "failed to sort recipients", "error", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	var sender outbound.Sender
	if len(external) > 0 {
		if !canSend(*d) {
			http.Error(w, fmt.Sprintf("%s has no SMTP relay set up, so it can only send to addresses on this server. Can't reach: %s",
				domainName, strings.Join(external, ", ")), http.StatusBadRequest)
			return
		}
		// Relay settings are written by admins only, so internal relays are allowed
		factory := &outbound.Factory{AllowPrivateHosts: true}
		if sender, err = factory.GetSender(d); err != nil {
			s.logger.ErrorContext(ctx, "failed to create sender", "domain", domainName, "provider", d.OutboundProvider, "error", err)
			http.Error(w, "Failed to initialize sender configuration: "+err.Error(), http.StatusInternalServerError)
			return
		}
	}

	// The relay may take up to MaxSendTime. Without more time the server's
	// 30s write timeout would drop the reply to a send that succeeded, and
	// the user, seeing an error, would send it again.
	allowTime(w, outbound.MaxSendTime+time.Minute)

	if sendReq.Attachments, err = readAttachments(files); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// A body with no HTML structure is plain text: keep its line breaks
	sendReq.Body = req.Body
	if !strings.Contains(req.Body, "<br") && !strings.Contains(req.Body, "<p") && !strings.Contains(req.Body, "<div") && !strings.Contains(req.Body, "<html") {
		sendReq.Body = strings.ReplaceAll(req.Body, "\n", "<br>")
	}

	// A caller may supply the Message-ID (a draft being sent); otherwise make one
	if strings.HasPrefix(req.MessageID, "<") && strings.HasSuffix(req.MessageID, ">") {
		sendReq.MessageID = req.MessageID
	} else {
		sendReq.MessageID = fmt.Sprintf("<%s@%s>", uuid.New().String(), domainName)
	}
	sendReq.Date = time.Now()

	// 1. Store the message exactly as composed, Bcc included, under "sent".
	// Disk comes first: the relay is only contacted once the copy is safe.
	stored, err := sendReq.Message(true)
	if err != nil {
		s.logger.ErrorContext(ctx, "failed to build message", "error", err)
		http.Error(w, "Failed to build email", http.StatusInternalServerError)
		return
	}
	storeResult, err := s.mailStore.Store(ctx, domainName, "sent", bytes.NewReader(stored))
	if err != nil {
		s.logger.ErrorContext(ctx, "failed to store sent email to disk", "error", err)
		http.Error(w, "Failed to save email", http.StatusInternalServerError)
		return
	}

	// 2. Record it as still sending
	recipients := make([]string, 0, len(sendReq.To)+len(sendReq.Cc))
	for _, a := range append(append([]*mail.Address{}, sendReq.To...), sendReq.Cc...) {
		recipients = append(recipients, displayAddress(a))
	}
	sentEmail := &email.Email{
		ID:         storeResult.ID,
		OwnerID:    u.ID,
		Domain:     domainName,
		Mailbox:    "sent",
		MessageID:  sendReq.MessageID,
		References: append([]string{sendReq.InReplyTo}, sendReq.References...),
		Sender:     displayAddress(from),
		Recipients: recipients,
		Subject:    req.Subject,
		ReceivedAt: sendReq.Date,
		FilePath:   storeResult.FilePath,
		SizeBytes:  storeResult.Size,
		Flags:      []string{flagSending, "read", "seen"},
	}
	if err := s.emailRepo.Insert(ctx, sentEmail); err != nil {
		s.logger.ErrorContext(ctx, "failed to save sent email record", "id", sentEmail.ID, "error", err)
		if err := s.mailStore.Delete(storeResult.FilePath); err != nil {
			s.logger.ErrorContext(ctx, "failed to remove unrecorded sent email", "id", sentEmail.ID, "error", err)
		}
		http.Error(w, "Failed to save email record", http.StatusInternalServerError)
		return
	}

	markFailed := func() {
		if err := s.emailRepo.UpdateFlags(ctx, sentEmail.ID, []string{flagFailed, "read", "seen"}); err != nil {
			s.logger.ErrorContext(ctx, "failed to mark email as failed", "id", sentEmail.ID, "error", err)
		}
	}

	// 3. Deliver to colleagues on this server, without the Bcc header
	if len(local) > 0 {
		delivered, err := sendReq.Message(false)
		if err == nil {
			err = s.deliverLocally(ctx, sendReq, delivered, local)
		}
		if err != nil {
			s.logger.ErrorContext(ctx, "failed to deliver locally", "id", sentEmail.ID, "error", err)
			markFailed()
			http.Error(w, "The message was not delivered to everyone on this server; try again", http.StatusInternalServerError)
			return
		}
	}

	// 4. Hand the rest to the relay
	upstreamID := ""
	if len(external) > 0 {
		sendReq.RelayTo = external
		if upstreamID, err = sender.Send(sendReq); err != nil {
			s.logger.ErrorContext(ctx, "failed to send email", "id", sentEmail.ID, "domain", domainName, "error", err)
			markFailed()
			msg := "The message was not sent: " + err.Error()
			if len(local) > 0 {
				msg = fmt.Sprintf("Delivered to %d %s on this server, but not to outside recipients: %s",
					len(local), plural(len(local), "address", "addresses"), err.Error())
			}
			http.Error(w, msg, http.StatusBadGateway)
			return
		}
	}

	if err := s.emailRepo.UpdateFlags(ctx, sentEmail.ID, []string{flagSent, "read", "seen"}); err != nil {
		s.logger.ErrorContext(ctx, "failed to mark email as sent", "id", sentEmail.ID, "error", err)
	}

	if upstreamID != "" {
		if err := s.emailRepo.UpdateUpstreamID(ctx, sentEmail.ID, upstreamID); err != nil {
			s.logger.ErrorContext(ctx, "failed to update upstream id", "id", sentEmail.ID, "error", err)
		}
	}

	s.logger.InfoContext(ctx, "email sent successfully", "id", sentEmail.ID, "domain", domainName,
		"local", len(local), "relayed", len(external), "upstream_id", upstreamID)
	respondJSON(w, http.StatusOK, map[string]any{
		"id":          sentEmail.ID,
		"status":      "sent",
		"upstream_id": upstreamID,
		"local":       len(local),    // delivered straight to inboxes on this server
		"relayed":     len(external), // handed to the SMTP relay
	})
}
