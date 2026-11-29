package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hdmavani/mailvault/internal/db"
	"github.com/hdmavani/mailvault/internal/domain"
	"github.com/hdmavani/mailvault/internal/email"
	"github.com/hdmavani/mailvault/internal/mailbox"
	"github.com/hdmavani/mailvault/internal/mailstore"
	"github.com/hdmavani/mailvault/pkg/logger"
)

const sample = "From: Alice <alice@sender.test>\r\n" +
	"To: info@example.com\r\n" +
	"Subject: =?UTF-8?Q?Invoice_=E2=82=AC12?=\r\n" +
	"Date: Mon, 03 Mar 2025 10:00:00 +0000\r\n" +
	"Message-ID: <abc@sender.test>\r\n" +
	"\r\n" +
	"Hello\r\n"

func newImporter(t *testing.T) (*importer, *email.Repository, string) {
	t.Helper()
	dir := t.TempDir()
	database, err := db.New("sqlite", "file:"+filepath.Join(dir, "t.db")+"?mode=rwc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	if err := domain.NewRepository(database).Create(context.Background(), &domain.Domain{Name: "example.com", HMACSecret: "s"}); err != nil {
		t.Fatal(err)
	}
	emails := email.NewRepository(database.DB)
	root := filepath.Join(dir, "mailstore")
	return &importer{
		domain:    "example.com",
		mailbox:   "info@example.com",
		maxSize:   1 << 20,
		store:     mailstore.New(root),
		emails:    emails,
		mailboxes: mailbox.NewRepository(database),
		log:       logger.New("error"),
	}, emails, root
}

func writeEML(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "re_1.eml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestImportStoresOnceAndSkipsDuplicate(t *testing.T) {
	imp, emails, root := newImporter(t)
	ctx := context.Background()
	path := writeEML(t, sample)

	if outcome, err := imp.importFile(ctx, path); err != nil || outcome != "" {
		t.Fatalf("first import: outcome %q, err %v", outcome, err)
	}
	outcome, err := imp.importFile(ctx, path)
	if err != nil || !strings.Contains(outcome, "already in mailbox") {
		t.Fatalf("second import: outcome %q, err %v; want duplicate skip", outcome, err)
	}

	list, total, err := emails.List(ctx, email.Filters{Viewer: email.Viewer{All: true}}, 10, 0)
	if err != nil || total != 1 {
		t.Fatalf("listed %d emails, err %v; want 1", total, err)
	}
	got := list[0]
	if got.Subject != "Invoice €12" || got.Mailbox != "info@example.com" || got.MessageID != "<abc@sender.test>" {
		t.Errorf("metadata = %+v", got)
	}
	raw, err := os.ReadFile(filepath.Join(root, got.FilePath))
	if err != nil || string(raw) != sample {
		t.Errorf("stored file differs from source (err %v)", err)
	}
}

func TestImportSkipsOversize(t *testing.T) {
	imp, _, _ := newImporter(t)
	imp.maxSize = 10
	outcome, err := imp.importFile(context.Background(), writeEML(t, sample))
	if err != nil || !strings.Contains(outcome, "max_size_bytes") {
		t.Fatalf("outcome %q, err %v; want size skip", outcome, err)
	}
}

func TestDryRunStoresNothing(t *testing.T) {
	imp, emails, _ := newImporter(t)
	imp.dryRun = true
	ctx := context.Background()
	if _, err := imp.importFile(ctx, writeEML(t, sample)); err != nil {
		t.Fatal(err)
	}
	if _, total, _ := emails.List(ctx, email.Filters{Viewer: email.Viewer{All: true}}, 10, 0); total != 0 {
		t.Fatalf("dry run stored %d emails", total)
	}
}
