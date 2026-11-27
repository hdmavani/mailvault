package security

import (
	"errors"
	"strconv"
	"testing"
	"time"
)

func TestVerifyRejectsEmptySecret(t *testing.T) {
	v := NewHMACVerifier(300)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	body := []byte("Subject: hi\r\n\r\nhello")

	// Anyone can sign with an empty key, so a domain stored without a
	// secret must not accept mail, even with a "matching" signature
	forged := v.computeSignature("", ts, body)
	if err := v.Verify("", ts, forged, body); !errors.Is(err, ErrNoSecret) {
		t.Fatalf("empty secret: err = %v, want ErrNoSecret", err)
	}

	secret := "0123456789abcdef0123456789abcdef"
	if err := v.Verify(secret, ts, v.computeSignature(secret, ts, body), body); err != nil {
		t.Fatalf("valid signature: %v", err)
	}
	if err := v.Verify(secret, ts, forged, body); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("empty-key signature against a real secret: err = %v, want ErrInvalidSignature", err)
	}
}
