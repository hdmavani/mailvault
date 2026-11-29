// Command import-eml copies .eml files from another provider (Resend, a
// backup, an old server) into one mailbox, the way inbound mail is stored:
// the file goes to the mailstore first, then its metadata to the database.
//
// It runs on the server, next to maild, with maild's config. It never goes
// through /api/inbound/email, so the Cloudflare IP and HMAC checks stay as
// they are for everything arriving over the network.
//
//	import-eml -config /etc/maild/maild.yaml -mailbox info@example.com ./resend-export/info@example.com
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/hdmavani/mailvault/internal/cftoken"
	"github.com/hdmavani/mailvault/internal/config"
	"github.com/hdmavani/mailvault/internal/db"
	"github.com/hdmavani/mailvault/internal/domain"
	"github.com/hdmavani/mailvault/internal/email"
	"github.com/hdmavani/mailvault/internal/mailbox"
	"github.com/hdmavani/mailvault/internal/mailstore"
	"github.com/hdmavani/mailvault/internal/parser"
	"github.com/hdmavani/mailvault/pkg/logger"
)

func main() {
	configPath := flag.String("config", "configs/maild.yaml", "Path to maild's config file")
	address := flag.String("mailbox", "", "Address that received these messages, e.g. info@example.com (required)")
	dryRun := flag.Bool("dry-run", false, "Report what would be imported without storing anything")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: import-eml -mailbox <address> [-config <path>] [-dry-run] <file.eml|dir>...\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *address == "" || flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}
	mbox, err := mailbox.Normalize(*address)
	if err != nil {
		log.Fatalf("invalid -mailbox %q: %v", *address, err)
	}

	files, err := collect(flag.Args())
	if err != nil {
		log.Fatal(err)
	}
	if len(files) == 0 {
		log.Fatal("no .eml files found")
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}
	database, err := db.New(cfg.Database.Type, cfg.Database.DSN)
	if err != nil {
		log.Fatalf("failed to open database: %v", err)
	}
	defer database.Close()

	ctx := context.Background()
	domainRepo := domain.NewRepository(database)
	if cfg.Cloudflare.TokenKey != "" {
		sealer, err := cftoken.NewSealer(cfg.Cloudflare.TokenKey)
		if err != nil {
			log.Fatalf("invalid cloudflare.token_key: %v", err)
		}
		domainRepo.SetSealer(sealer)
	}

	// The mailbox must sit on a domain this server hosts, exactly as inbound requires
	d, err := domainRepo.GetByName(ctx, mailbox.DomainOf(mbox))
	if err != nil {
		log.Fatalf("failed to look up domain: %v", err)
	}
	if d == nil {
		log.Fatalf("domain %q is not configured; add it in Settings → Domains first", mailbox.DomainOf(mbox))
	}

	imp := &importer{
		domain:    d.Name,
		mailbox:   mbox,
		maxSize:   cfg.Storage.MaxSizeBytes,
		dryRun:    *dryRun,
		store:     mailstore.New(cfg.Storage.Root),
		emails:    email.NewRepository(database.DB),
		mailboxes: mailbox.NewRepository(database),
		log:       logger.New(cfg.Logger.Level),
	}

	var stored, skipped, failed int
	for _, path := range files {
		outcome, err := imp.importFile(ctx, path)
		switch {
		case err != nil:
			failed++
			fmt.Printf("FAIL  %s: %v\n", path, err)
		case outcome != "":
			skipped++
			fmt.Printf("skip  %s: %s\n", path, outcome)
		default:
			stored++
			fmt.Printf("ok    %s\n", path)
		}
	}

	verb := "imported"
	if *dryRun {
		verb = "would import"
	}
	fmt.Printf("\n%s %d, skipped %d, failed %d (mailbox %s)\n", verb, stored, skipped, failed, mbox)
	if failed > 0 {
		os.Exit(1)
	}
}

// collect expands the arguments into .eml files: files as given, directories
// walked for *.eml. Sorted by walk order, which is lexical.
func collect(args []string) ([]string, error) {
	var files []string
	for _, arg := range args {
		info, err := os.Stat(arg)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			files = append(files, arg)
			continue
		}
		err = filepath.WalkDir(arg, func(path string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if e.Type().IsRegular() && strings.EqualFold(filepath.Ext(path), ".eml") {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}

type importer struct {
	domain, mailbox string
	maxSize         int64
	dryRun          bool
	store           *mailstore.Store
	emails          *email.Repository
	mailboxes       *mailbox.Repository
	log             *logger.Logger
}

// importFile stores one message. A non-empty outcome says why it was
// skipped; an error means it could not be imported.
func (imp *importer) importFile(ctx context.Context, path string) (outcome string, err error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "not a regular file", nil
	}
	if imp.maxSize > 0 && info.Size() > imp.maxSize {
		return fmt.Sprintf("%d bytes, over storage.max_size_bytes (%d)", info.Size(), imp.maxSize), nil
	}

	// Headers come from the source file, so a duplicate is caught before
	// anything is written
	headers, err := parser.ParseHeaders(path)
	if err != nil {
		return "", fmt.Errorf("not a readable email: %w", err)
	}
	if headers.MessageID != "" {
		dup, err := imp.emails.HasMessageID(ctx, imp.mailbox, headers.MessageID)
		if err != nil {
			return "", err
		}
		if dup {
			return "already in mailbox (Message-ID " + headers.MessageID + ")", nil
		}
	}
	if imp.dryRun {
		return "", nil
	}

	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	res, err := imp.store.Store(ctx, imp.domain, imp.mailbox, f)
	if err != nil {
		return "", fmt.Errorf("failed to store: %w", err)
	}

	// Who reads this address now; unassigned mail is kept for admins
	owner, err := imp.mailboxes.OwnerOf(ctx, imp.mailbox)
	if err != nil {
		imp.log.Error("failed to look up mailbox owner; storing unassigned", "mailbox", imp.mailbox, "error", err)
		owner = ""
	}

	rec := &email.Email{
		ID:         res.ID,
		OwnerID:    owner,
		Domain:     imp.domain,
		Mailbox:    imp.mailbox,
		MessageID:  headers.MessageID,
		Sender:     headers.From,
		Recipients: headers.To,
		Subject:    headers.Subject,
		FilePath:   res.FilePath,
		SizeBytes:  res.Size,
		Flags:      []string{},
		ReceivedAt: importedAt(headers, info.ModTime()),
	}
	if err := imp.emails.Insert(ctx, rec); err != nil {
		// Disk before database, but an orphan .eml with no row would be
		// imported again on the next run; take it back out
		if rmErr := imp.store.Delete(res.FilePath); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
			imp.log.Error("failed to remove stored file after insert error", "file_path", res.FilePath, "error", rmErr)
		}
		return "", fmt.Errorf("failed to save metadata: %w", err)
	}

	imp.log.AuditInbound(ctx, res.ID, imp.domain, imp.mailbox, rec.Sender, res.Size)
	return "", nil
}
