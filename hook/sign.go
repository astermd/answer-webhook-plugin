// Package hook sends the plugin's webhooks: signing, numbering, the send queue and pings. It
// doesn't import Answer, so it's tested on its own, and receivers written in Go can use Verify.
package hook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"time"
)

const (
	TimestampHeader = "X-Answer-Webhook-Timestamp"
	SignatureHeader = "X-Answer-Webhook-Signature"
	EventHeader     = "X-Answer-Webhook-Event"

	// DefaultTolerance is how far a receiver should accept a timestamp from its own clock.
	DefaultTolerance = 5 * time.Minute
)

// Sign returns the X-Answer-Webhook-Signature value: "v1=" + hex HMAC-SHA256 of
// "<timestamp>.<body>", keyed with the shared secret.
func Sign(secret string, timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(timestamp, 10)))
	mac.Write([]byte("."))
	mac.Write(body)
	return "v1=" + hex.EncodeToString(mac.Sum(nil))
}

var (
	ErrBadTimestamp = errors.New("webhook: missing or malformed timestamp")
	ErrStale        = errors.New("webhook: timestamp outside the tolerance")
	ErrBadSignature = errors.New("webhook: signature mismatch")
)

// Verify checks a received request: timestamp and signature are the header values, body the raw
// request body (before any JSON decoding). A tolerance of 0 means DefaultTolerance.
func Verify(secret, timestamp, signature string, body []byte, tolerance time.Duration) error {
	return verifyAt(time.Now(), secret, timestamp, signature, body, tolerance)
}

func verifyAt(now time.Time, secret, timestamp, signature string, body []byte, tolerance time.Duration) error {
	if tolerance <= 0 {
		tolerance = DefaultTolerance
	}
	stamp, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return ErrBadTimestamp
	}
	if age := now.Sub(time.Unix(stamp, 0)); age > tolerance || age < -tolerance {
		return ErrStale
	}
	if !hmac.Equal([]byte(Sign(secret, stamp, body)), []byte(signature)) {
		return ErrBadSignature
	}
	return nil
}
