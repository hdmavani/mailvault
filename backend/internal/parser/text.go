package parser

import (
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Limits on reading a message for its text
const (
	maxTextInput  = 25 << 20 // bytes of .eml read at most
	maxMIMEDepth  = 10       // nested multiparts followed
	maxMIMEParts  = 200      // parts looked at
	maxPartBuffer = 5 << 20  // decoded bytes kept from one text part
)

// Attachment describes a part of a message that isn't its body text
type Attachment struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	SizeBytes   int    `json:"size_bytes"` // decoded size
}

// Message is the readable content of an email: its headers decoded, its body
// as plain text and a list of its attachments
type Message struct {
	MessageID   string       `json:"message_id"`
	InReplyTo   string       `json:"in_reply_to,omitempty"`
	References  string       `json:"references,omitempty"`
	From        string       `json:"from"`
	ReplyTo     string       `json:"reply_to,omitempty"`
	To          string       `json:"to,omitempty"`
	Cc          string       `json:"cc,omitempty"`
	Subject     string       `json:"subject"`
	Date        string       `json:"date,omitempty"`
	Text        string       `json:"text"`
	FromHTML    bool         `json:"text_from_html,omitempty"` // the message had no plain-text part
	Truncated   bool         `json:"truncated,omitempty"`
	Attachments []Attachment `json:"attachments,omitempty"`
}

// ReadText parses a raw RFC 822 message for an agent or other plain-text
// reader. The text keeps at most maxChars characters (0: no limit). Nothing
// in the message is run or fetched; HTML is reduced to its text.
func ReadText(r io.Reader, maxChars int) (*Message, error) {
	msg, err := mail.ReadMessage(io.LimitReader(r, maxTextInput))
	if err != nil {
		return nil, fmt.Errorf("failed to parse email: %w", err)
	}

	h := msg.Header
	out := &Message{
		MessageID:  strings.TrimSpace(h.Get("Message-ID")),
		InReplyTo:  strings.TrimSpace(h.Get("In-Reply-To")),
		References: strings.TrimSpace(h.Get("References")),
		From:       DecodeHeader(h.Get("From")),
		ReplyTo:    DecodeHeader(h.Get("Reply-To")),
		To:         DecodeHeader(h.Get("To")),
		Cc:         DecodeHeader(h.Get("Cc")),
		Subject:    DecodeHeader(h.Get("Subject")),
		Date:       h.Get("Date"),
	}

	w := &walker{}
	w.walk(h, msg.Body, 0)

	switch {
	case w.plain != "":
		out.Text = w.plain
	case w.html != "":
		out.Text = htmlToText(w.html)
		out.FromHTML = true
	}
	out.Text = strings.TrimSpace(strings.ReplaceAll(out.Text, "\r\n", "\n"))
	if maxChars > 0 && utf8.RuneCountInString(out.Text) > maxChars {
		out.Text = string([]rune(out.Text)[:maxChars])
		out.Truncated = true
	}
	out.Attachments = w.attachments
	return out, nil
}

// header is the part of a MIME header the walker reads
type header interface {
	Get(key string) string
}

type walker struct {
	parts       int
	plain, html string
	attachments []Attachment
}

func (w *walker) walk(h header, body io.Reader, depth int) {
	w.parts++
	if w.parts > maxMIMEParts {
		return
	}

	mediaType, params, err := mime.ParseMediaType(h.Get("Content-Type"))
	if err != nil {
		mediaType, params = "text/plain", map[string]string{}
	}
	disposition, dparams, _ := mime.ParseMediaType(h.Get("Content-Disposition"))
	filename := DecodeHeader(dparams["filename"])
	if filename == "" {
		filename = DecodeHeader(params["name"])
	}

	if strings.HasPrefix(mediaType, "multipart/") {
		if depth >= maxMIMEDepth || params["boundary"] == "" {
			return
		}
		mr := multipart.NewReader(body, params["boundary"])
		for {
			p, err := mr.NextRawPart() // raw: the transfer encoding is decoded below
			if err != nil {
				return
			}
			w.walk(p.Header, p, depth+1)
			if w.parts > maxMIMEParts {
				return
			}
		}
	}

	decoded := decodeTransfer(h.Get("Content-Transfer-Encoding"), body)
	isText := mediaType == "text/plain" || mediaType == "text/html"
	if disposition == "attachment" || filename != "" || !isText {
		n, _ := io.Copy(io.Discard, decoded)
		if mediaType == "message/rfc822" && filename == "" {
			filename = "forwarded message.eml"
		}
		w.attachments = append(w.attachments, Attachment{Filename: filename, ContentType: mediaType, SizeBytes: int(n)})
		return
	}

	raw, _ := io.ReadAll(io.LimitReader(decoded, maxPartBuffer))
	text := toUTF8(raw, params["charset"])
	// The first body of each kind wins; later ones are usually quoted copies
	if mediaType == "text/plain" && w.plain == "" {
		w.plain = text
	} else if mediaType == "text/html" && w.html == "" {
		w.html = text
	}
}

func decodeTransfer(encoding string, r io.Reader) io.Reader {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "base64":
		return base64.NewDecoder(base64.StdEncoding, &base64Cleaner{r: r})
	case "quoted-printable":
		return quotedprintable.NewReader(r)
	}
	return r
}

// base64Cleaner drops the line breaks and spaces base64 bodies are wrapped with
type base64Cleaner struct{ r io.Reader }

func (c *base64Cleaner) Read(p []byte) (int, error) {
	for {
		n, err := c.r.Read(p)
		k := 0
		for _, b := range p[:n] {
			if b != '\r' && b != '\n' && b != ' ' && b != '\t' {
				p[k] = b
				k++
			}
		}
		if k > 0 || err != nil {
			return k, err
		}
	}
}

// toUTF8 converts a text part to UTF-8. Latin-1 and Windows-1252, the common
// legacy charsets, are converted; anything else invalid is replaced.
func toUTF8(b []byte, charset string) string {
	switch strings.ToLower(strings.TrimSpace(charset)) {
	case "iso-8859-1", "latin1", "latin-1", "windows-1252", "cp1252", "iso-8859-15":
		if !utf8.Valid(b) {
			var sb strings.Builder
			for _, c := range b {
				sb.WriteRune(rune(c))
			}
			return sb.String()
		}
	}
	return strings.ToValidUTF8(string(b), "�")
}

var (
	htmlDropBlocks = regexp.MustCompile(`(?is)<(script|style|head|title)\b[^>]*>.*?</(script|style|head|title)\s*>`)
	htmlComments   = regexp.MustCompile(`(?s)<!--.*?-->`)
	htmlBreaks     = regexp.MustCompile(`(?i)<br\s*/?>|</(p|div|tr|li|h[1-6]|blockquote|table|pre)\s*>`)
	htmlItems      = regexp.MustCompile(`(?i)<li\b[^>]*>`)
	htmlTags       = regexp.MustCompile(`(?s)<[^>]*>`)
	spaceRuns      = regexp.MustCompile(`[ \t\x{00A0}]+`)
	blankLines     = regexp.MustCompile(`\n\s*\n\s*\n+`)
)

// htmlToText reduces an HTML body to readable text
func htmlToText(s string) string {
	s = htmlDropBlocks.ReplaceAllString(s, "")
	s = htmlComments.ReplaceAllString(s, "")
	s = htmlBreaks.ReplaceAllString(s, "\n")
	s = htmlItems.ReplaceAllString(s, "\n- ")
	s = htmlTags.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = spaceRuns.ReplaceAllString(s, " ")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	return blankLines.ReplaceAllString(strings.Join(lines, "\n"), "\n\n")
}
