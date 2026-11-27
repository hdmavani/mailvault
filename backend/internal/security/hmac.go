package security

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"time"
)

var (
	// ErrInvalidSignature indicates HMAC signature mismatch
	ErrInvalidSignature = errors.New("invalid HMAC signature")

	// ErrExpiredTimestamp indicates timestamp is outside allowed skew
	ErrExpiredTimestamp = errors.New("timestamp outside allowed skew")

	// ErrInvalidTimestamp indicates timestamp format is invalid
	ErrInvalidTimestamp = errors.New("invalid timestamp format")

	// ErrNoSecret indicates the domain has no signing secret. Domains added
	// before secrets existed were stored with ''; an empty HMAC key is public
	// knowledge, so mail for such a domain is refused until a secret is set.
	ErrNoSecret = errors.New("domain has no HMAC secret")
)

// MinSecretLength is the shortest HMAC secret an admin may set (the
// dashboard generates 64 hex characters)
const MinSecretLength = 32

// HMACVerifier handles HMAC signature verification for inbound emails
type HMACVerifier struct {
	timestampSkewSecs int
}

// NewHMACVerifier creates a new HMAC verifier
func NewHMACVerifier(timestampSkewSecs int) *HMACVerifier {
	return &HMACVerifier{
		timestampSkewSecs: timestampSkewSecs,
	}
}

// Verify validates the HMAC signature for an email
// The signature is computed as: HMAC_SHA256(secret, timestamp + '\n' + emailBody)
func (v *HMACVerifier) Verify(secret, timestamp, signature string, emailBody []byte) error {
	if secret == "" {
		return ErrNoSecret
	}

	// Validate timestamp format and skew
	if err := v.validateTimestamp(timestamp); err != nil {
		return err
	}

	// Compute expected signature
	expectedSignature := v.computeSignature(secret, timestamp, emailBody)

	// Constant-time comparison to prevent timing attacks
	if !hmac.Equal([]byte(signature), []byte(expectedSignature)) {
		return ErrInvalidSignature
	}

	return nil
}

// computeSignature generates HMAC-SHA256 signature
func (v *HMACVerifier) computeSignature(secret, timestamp string, emailBody []byte) string {
	// Build message: timestamp + '\n' + emailBody
	message := append([]byte(timestamp+"\n"), emailBody...)

	// Compute HMAC-SHA256
	h := hmac.New(sha256.New, []byte(secret))
	h.Write(message)

	// Return hex-encoded signature
	return hex.EncodeToString(h.Sum(nil))
}

// validateTimestamp checks if timestamp is within allowed skew
func (v *HMACVerifier) validateTimestamp(timestampStr string) error {
	// Parse timestamp as Unix epoch
	timestamp, err := strconv.ParseInt(timestampStr, 10, 64)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidTimestamp, err)
	}

	// Get current time
	now := time.Now().Unix()

	// Check skew: |now - timestamp| <= timestampSkewSecs
	diff := now - timestamp
	if diff < 0 {
		diff = -diff
	}

	if diff > int64(v.timestampSkewSecs) {
		return fmt.Errorf("%w: diff=%ds, allowed=%ds", ErrExpiredTimestamp, diff, v.timestampSkewSecs)
	}

	return nil
}

// GenerateSignature is a helper for testing - generates a valid signature
func GenerateSignature(secret, timestamp string, emailBody []byte) string {
	message := append([]byte(timestamp+"\n"), emailBody...)
	h := hmac.New(sha256.New, []byte(secret))
	h.Write(message)
	return hex.EncodeToString(h.Sum(nil))
}
