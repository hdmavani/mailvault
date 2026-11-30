// Package filter sorts arriving mail into the inbox, Spam or Promotions.
//
// Nothing is ever dropped: inbound mail is stored exactly as before, and
// filing only adds a flag to its metadata. A reader can always move a
// message back. Spam is mail from a sender the account blocked, or mail the
// receiving side (Cloudflare) or an upstream filter marked as failing; a
// promotion is bulk marketing mail, recognized from the headers bulk senders
// are required to add.
package filter

import (
	"context"
	"net/mail"
	"strings"
)

// Flags a filed message carries, next to "read", "archived" and "deleted"
const (
	FlagSpam      = "spam"
	FlagPromotion = "promotion"
)

// Filter files arriving mail for the account that will read it
type Filter struct {
	Blocks *Blocklist
}

// Flags returns the flags a new message gets: spam when its sender is
// blocked for ownerID (or for any admin, when no one holds the address),
// else what its headers say. header may be nil (mail sent between this
// server's own addresses has no outside headers to judge); then only the
// block list applies. A failed block-list lookup files nothing: a message is
// never hidden because of a bookkeeping error.
func (f *Filter) Flags(ctx context.Context, ownerID, from string, header mail.Header) []string {
	if f == nil {
		return nil
	}
	if f.Blocks != nil {
		if blocked, err := f.Blocks.Blocked(ctx, ownerID, SenderAddress(from)); err == nil && blocked {
			return []string{FlagSpam}
		}
	}
	if header == nil {
		return nil
	}
	switch Category(header) {
	case FlagSpam:
		return []string{FlagSpam}
	case FlagPromotion:
		return []string{FlagPromotion}
	}
	return nil
}

// SenderAddress is the bare, lowercase address of a From header ("" if none)
func SenderAddress(from string) string {
	from = strings.TrimSpace(from)
	if a, err := mail.ParseAddress(from); err == nil {
		return strings.ToLower(a.Address)
	}
	// "Name <a@b>" that net/mail refused (bad quoting, say)
	if i, j := strings.LastIndex(from, "<"), strings.LastIndex(from, ">"); i >= 0 && j > i {
		from = from[i+1 : j]
	}
	if strings.Contains(from, "@") && !strings.ContainsAny(from, " \t") {
		return strings.ToLower(from)
	}
	return ""
}

// Mailers that send marketing campaigns, as they name themselves in X-Mailer
var marketingMailers = []string{
	"mailchimp", "sendinblue", "brevo", "klaviyo", "hubspot", "constant contact",
	"campaign monitor", "mailerlite", "convertkit", "activecampaign", "moosend",
	"omnisend", "getresponse", "aweber", "drip", "customer.io", "iterable", "braze",
}

// Category reads a message's headers: FlagSpam, FlagPromotion, or "" for the
// inbox.
//
// Spam: an upstream filter's verdict (X-Spam-Flag/X-Spam-Status), or the
// receiving side's checks (the topmost Authentication-Results, which
// Cloudflare adds): DMARC failed, or SPF failed with no passing DKIM.
//
// Promotion: one-click unsubscribe (List-Unsubscribe-Post, which bulk
// senders must offer), Precedence: bulk, or a marketing mailer. A plain
// List-Unsubscribe or List-Id is not enough: mailing lists and notifications
// (GitHub, say) carry those too.
func Category(h mail.Header) string {
	if v := strings.ToLower(strings.TrimSpace(h.Get("X-Spam-Flag"))); v == "yes" || v == "true" {
		return FlagSpam
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(h.Get("X-Spam-Status"))), "yes") {
		return FlagSpam
	}
	if auth := strings.ToLower(h.Get("Authentication-Results")); auth != "" {
		dmarc, spf, dkim := result(auth, "dmarc"), result(auth, "spf"), result(auth, "dkim")
		if dmarc == "fail" || (spf == "fail" && dkim != "pass") {
			return FlagSpam
		}
	}

	if h.Get("List-Unsubscribe-Post") != "" {
		return FlagPromotion
	}
	if p := strings.ToLower(strings.TrimSpace(h.Get("Precedence"))); p == "bulk" {
		return FlagPromotion
	}
	mailer := strings.ToLower(h.Get("X-Mailer"))
	for _, m := range marketingMailers {
		if mailer != "" && strings.Contains(mailer, m) {
			return FlagPromotion
		}
	}
	return ""
}

// result is one method's verdict in an Authentication-Results header
// ("spf=pass smtp.mailfrom=...; dkim=fail ..."), or ""
func result(header, method string) string {
	for i := 0; ; {
		j := strings.Index(header[i:], method+"=")
		if j < 0 {
			return ""
		}
		j += i
		// A whole word: not "xdkim=" or "header.dkim="
		if j == 0 || strings.ContainsRune(" \t;\r\n", rune(header[j-1])) {
			v := header[j+len(method)+1:]
			if k := strings.IndexAny(v, " \t;()\r\n"); k >= 0 {
				v = v[:k]
			}
			return v
		}
		i = j + 1
	}
}
