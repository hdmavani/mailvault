package parser

import (
	"bufio"
	"fmt"
	"mime"
	"net/mail"
	"os"
	"strings"
	"time"
)

// Headers represents parsed email headers
type Headers struct {
	MessageID string
	From      string
	To        []string // Combined To and Cc
	Subject   string
	Date      time.Time
	// Every header field, for filing the message (internal/filter)
	Header mail.Header
}

// ParseHeaders extracts headers from an .eml file
// This performs lightweight header-only parsing, no full MIME parsing
func ParseHeaders(emlPath string) (*Headers, error) {
	// Open email file
	file, err := os.Open(emlPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open email file: %w", err)
	}
	defer file.Close()

	// Parse email message
	msg, err := mail.ReadMessage(bufio.NewReader(file))
	if err != nil {
		return nil, fmt.Errorf("failed to parse email: %w", err)
	}

	headers := &Headers{Header: msg.Header}

	// Extract Message-ID
	headers.MessageID = msg.Header.Get("Message-ID")

	// Extract From
	headers.From = DecodeHeader(msg.Header.Get("From"))

	// Extract To and Cc (combine into recipients array)
	headers.To = extractRecipients(msg.Header)

	// Extract Subject
	headers.Subject = DecodeHeader(msg.Header.Get("Subject"))

	// Extract and parse Date
	if dateStr := msg.Header.Get("Date"); dateStr != "" {
		if parsedDate, err := mail.ParseDate(dateStr); err == nil {
			headers.Date = parsedDate
		} else {
			// If date parsing fails, use current time as fallback
			headers.Date = time.Now()
		}
	} else {
		headers.Date = time.Now()
	}

	return headers, nil
}

// extractRecipients combines To and Cc headers into a single list
func extractRecipients(header mail.Header) []string {
	recipients := []string{}

	// Extract To addresses
	if to := header.Get("To"); to != "" {
		recipients = append(recipients, splitAddresses(to)...)
	}

	// Extract Cc addresses
	if cc := header.Get("Cc"); cc != "" {
		recipients = append(recipients, splitAddresses(cc)...)
	}

	return recipients
}

// splitAddresses splits a comma-separated list of email addresses
func splitAddresses(addresses string) []string {
	var result []string

	for _, addr := range strings.Split(addresses, ",") {
		trimmed := strings.TrimSpace(addr)
		if trimmed != "" {
			result = append(result, DecodeHeader(trimmed))
		}
	}

	return result
}

// headerDecoder handles UTF-8, ISO-8859-1 and US-ASCII encoded-words; the
// dashboard decodes words in other charsets for display
var headerDecoder = new(mime.WordDecoder)

// DecodeHeader turns RFC 2047 encoded-words ("=?UTF-8?B?...?=", used for
// non-ASCII names and subjects) into text. Values it can't decode are
// returned unchanged.
func DecodeHeader(s string) string {
	if !strings.Contains(s, "=?") {
		return s
	}
	decoded, err := headerDecoder.DecodeHeader(s)
	if err != nil {
		return s
	}
	return decoded
}
