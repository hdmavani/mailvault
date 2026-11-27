package parser

import (
	"strings"
	"testing"
)

func TestReadTextMultipart(t *testing.T) {
	raw := strings.Join([]string{
		"From: =?UTF-8?Q?Ren=C3=A9e?= <renee@example.org>",
		"To: alice@team.example",
		"Subject: =?UTF-8?B?SGVsbG8g8J+Riw==?=",
		"Message-ID: <abc@example.org>",
		"MIME-Version: 1.0",
		`Content-Type: multipart/mixed; boundary="outer"`,
		"",
		"--outer",
		`Content-Type: multipart/alternative; boundary="inner"`,
		"",
		"--inner",
		"Content-Type: text/plain; charset=utf-8",
		"Content-Transfer-Encoding: quoted-printable",
		"",
		"Caf=C3=A9 at nine.=",
		"",
		"--inner",
		"Content-Type: text/html; charset=utf-8",
		"",
		"<p>Caf&eacute; at <b>nine</b>.</p>",
		"--inner--",
		"--outer",
		`Content-Type: application/pdf; name="plan.pdf"`,
		"Content-Disposition: attachment; filename=\"plan.pdf\"",
		"Content-Transfer-Encoding: base64",
		"",
		"JVBERi0x",
		"LjQK",
		"--outer--",
		"",
	}, "\r\n")

	m, err := ReadText(strings.NewReader(raw), 0)
	if err != nil {
		t.Fatal(err)
	}
	if m.Subject != "Hello 👋" || !strings.Contains(m.From, "Renée") || m.MessageID != "<abc@example.org>" {
		t.Fatalf("headers = %+v", m)
	}
	if m.Text != "Café at nine." || m.FromHTML {
		t.Fatalf("text = %q (from html %v)", m.Text, m.FromHTML)
	}
	if len(m.Attachments) != 1 || m.Attachments[0].Filename != "plan.pdf" || m.Attachments[0].SizeBytes != 9 {
		t.Fatalf("attachments = %+v", m.Attachments)
	}
}

func TestReadTextHTMLOnlyAndTruncation(t *testing.T) {
	raw := "From: a@example.org\r\nSubject: hi\r\nContent-Type: text/html\r\n\r\n" +
		"<html><head><style>p{}</style></head><body><script>alert(1)</script><p>One</p><p>Two &amp; three</p></body></html>"
	m, err := ReadText(strings.NewReader(raw), 0)
	if err != nil {
		t.Fatal(err)
	}
	if !m.FromHTML || m.Text != "One\nTwo & three" {
		t.Fatalf("text = %q", m.Text)
	}

	m, err = ReadText(strings.NewReader(raw), 3)
	if err != nil {
		t.Fatal(err)
	}
	if m.Text != "One" || !m.Truncated {
		t.Fatalf("truncated text = %q (%v)", m.Text, m.Truncated)
	}
}
