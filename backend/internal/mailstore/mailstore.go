package mailstore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Store handles persistent storage of raw email files
type Store struct {
	rootPath string
}

// New creates a new mailstore instance
func New(rootPath string) *Store {
	return &Store{rootPath: rootPath}
}

// StoreResult contains the result of storing an email
type StoreResult struct {
	ID       string // UUID
	FilePath string // Relative path to .eml file
	Size     int64  // Size in bytes
}

// ErrInvalidPath is returned for a domain or mailbox that can't be used as a directory name
var ErrInvalidPath = errors.New("domain and mailbox must be plain directory names")

// safeComponent reports whether s can be joined into a path without escaping the store root.
func safeComponent(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.ContainsAny(s, "/\\\x00")
}

// Store saves an email stream to disk with deterministic path
// Path format: {domain}/{mailbox}/YYYY/MM/{uuid}.eml
func (s *Store) Store(ctx context.Context, domain, mailbox string, emailStream io.Reader) (*StoreResult, error) {
	if !safeComponent(domain) || !safeComponent(mailbox) {
		return nil, ErrInvalidPath
	}

	// Generate UUID for this email
	emailID := uuid.New().String()

	// Build deterministic path
	now := time.Now()
	year := now.Format("2006")
	month := now.Format("01")

	// Relative path (for database storage)
	relativePath := filepath.Join(domain, mailbox, year, month, emailID+".eml")

	// Absolute path (for file operations)
	absolutePath := filepath.Join(s.rootPath, relativePath)

	// Belt and braces: whatever the inputs, the file must land inside the root
	if rel, err := filepath.Rel(s.rootPath, absolutePath); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, ErrInvalidPath
	}

	// Create directories if they don't exist
	dir := filepath.Dir(absolutePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create directory %s: %w", dir, err)
	}

	// Create temporary file in the same directory (for atomic rename)
	tempFile, err := os.CreateTemp(dir, ".eml-temp-*")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp file: %w", err)
	}
	tempPath := tempFile.Name()

	// Cleanup temp file on error
	defer func() {
		if tempFile != nil {
			tempFile.Close()
			os.Remove(tempPath)
		}
	}()

	// Stream email to temp file
	bytesWritten, err := io.Copy(tempFile, emailStream)
	if err != nil {
		return nil, fmt.Errorf("failed to write email to disk: %w", err)
	}

	// Sync to ensure data is written to disk
	if err := tempFile.Sync(); err != nil {
		return nil, fmt.Errorf("failed to sync file: %w", err)
	}

	// Close temp file before rename
	if err := tempFile.Close(); err != nil {
		return nil, fmt.Errorf("failed to close temp file: %w", err)
	}
	tempFile = nil // Prevent deferred cleanup

	// Atomic rename to final location
	if err := os.Rename(tempPath, absolutePath); err != nil {
		return nil, fmt.Errorf("failed to rename temp file: %w", err)
	}

	return &StoreResult{
		ID:       emailID,
		FilePath: relativePath,
		Size:     bytesWritten,
	}, nil
}

// Get retrieves the absolute path for an email file
func (s *Store) Get(relativePath string) string {
	return filepath.Join(s.rootPath, relativePath)
}

// Exists checks if an email file exists
func (s *Store) Exists(relativePath string) bool {
	absolutePath := s.Get(relativePath)
	_, err := os.Stat(absolutePath)
	return err == nil
}

// Delete removes an email file from disk (use carefully!)
func (s *Store) Delete(relativePath string) error {
	absolutePath := s.Get(relativePath)
	return os.Remove(absolutePath)
}

// Open opens an email file for reading
func (s *Store) Open(relativePath string) (*os.File, error) {
	absolutePath := s.Get(relativePath)
	return os.Open(absolutePath)
}
