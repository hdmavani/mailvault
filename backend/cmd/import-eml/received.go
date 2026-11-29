package main

import (
	"time"

	"github.com/hdmavani/mailvault/internal/parser"
)

// importedAt decides the received_at time an imported message gets, which is
// where it sorts in the inbox.
//
// Live inbound mail uses its arrival time and ignores the Date header, since
// a sender can set Date to anything (a future date pins a message to the top).
// Imported mail arrived long ago, so "now" would put the whole import at the
// top of the inbox in one block.
//
// h.Date is the parsed Date header; parser.ParseHeaders sets it to time.Now()
// when the header is missing or unreadable. fileTime is the .eml file's
// modification time (the download time for files fetched from Resend).
func importedAt(h *parser.Headers, fileTime time.Time) time.Time {
	// TODO(you): choose the time an imported message sorts by.
	return time.Now()
}
