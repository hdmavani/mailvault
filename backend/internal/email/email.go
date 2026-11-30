package email

import (
	"errors"
	"time"
)

// ErrNotFound is returned when an email does not exist or is not visible to the caller
var ErrNotFound = errors.New("email not found")

// Folders a mailbox listing can show
const (
	FolderInbox   = "inbox"
	FolderSent    = "sent"
	FolderDrafts  = "drafts"
	FolderArchive = "archive"
	FolderTrash   = "trash"
	// Filed on arrival by internal/filter, or moved there by the reader
	FolderSpam       = "spam"
	FolderPromotions = "promotions"
)

// Flags that file a message under Spam or Promotions (internal/filter sets
// them on arrival)
const (
	FlagSpam      = "spam"
	FlagPromotion = "promotion"
)

// Email represents an email message metadata
type Email struct {
	ID                string    `json:"id"`                  // UUID
	OwnerID           string    `json:"owner_id"`            // Account that reads this message; "" if no one holds the address
	Domain            string    `json:"domain"`              // Receiving domain
	Mailbox           string    `json:"mailbox"`             // Receiving mailbox (user@domain.com), or "sent"
	MessageID         string    `json:"message_id"`          // RFC-822 Message-ID
	UpstreamMessageID string    `json:"upstream_message_id"` // Provider ID (re_123, etc)
	Sender            string    `json:"sender"`              // From header
	Recipients        []string  `json:"recipients"`          // To/Cc headers
	Subject           string    `json:"subject"`             // Subject line
	ReceivedAt        time.Time `json:"received_at"`         // When email was received
	FilePath          string    `json:"file_path"`           // Relative path to .eml file
	SizeBytes         int64     `json:"size_bytes"`          // Email size in bytes
	Flags             []string  `json:"flags"`               // ["read", "archived", "deleted"]
	CreatedAt         time.Time `json:"created_at"`          // Database record creation time
}

// Viewer is who is asking for mail: one account, which sees only its own
// messages, or an admin, who sees every message on the server.
type Viewer struct {
	UserID string
	All    bool
}

// CanSee reports whether the viewer may read e
func (v Viewer) CanSee(e *Email) bool {
	return v.All || (v.UserID != "" && e.OwnerID == v.UserID)
}

// Filters for querying emails
type Filters struct {
	Viewer   Viewer // Required: whose mail may be returned
	OwnerID  string // Admins only: narrow the listing to one account's mail
	DomainID string // Filter by Domain UUID
	// One inbox: mail received at this address, or for sent and drafts,
	// sent from it. Lowercase.
	Address string
	Folder  string // inbox (default), sent, drafts, archive, trash, spam or promotions
	Query   string // Search query
	Unread  bool   // Only messages without the "read" flag
	// Admins only: just the mail they read themselves, on their own addresses
	// or ones no one holds, leaving out other accounts' messages
	Personal bool
}
