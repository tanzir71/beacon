// Package invite encodes and validates explicit, expiring Beacon introductions.
// It does not resolve addresses, dial peers or grant human verification.
package invite

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"io"
	"strings"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

// MaxQRText fits the selected QR encoder's byte capacity at medium correction.
const MaxQRText = 2200

const qrPrefix = "beacon:invite:v1:"

var (
	// ErrInvalid means an invitation failed bounded structural validation.
	ErrInvalid = i18n.Errorf("contacts.errorInvalidInvite")
	// ErrTooLarge means a signed introduction exceeds the QR text capacity.
	ErrTooLarge = i18n.Errorf("contacts.errorQRTooLarge")
	// ErrOwn means an installation attempted to accept its own invitation.
	ErrOwn = i18n.Errorf("contacts.errorOwnInvite")
)

// Invitation carries a signed introduction with representation-specific metadata.
type Invitation struct {
	Format     string `json:"format,omitempty"`
	Text       string `json:"text"`
	ExpiresAt  int64  `json:"expires_at"`
	PNG        []byte `json:"qr_png,omitempty"`
	Characters int    `json:"characters,omitempty"`
}

// EncodeQR carries the complete signed record, without a URL lookup or token server.
func EncodeQR(record []byte, now time.Time) (string, error) {
	if _, err := addressbook.Verify(record, now); err != nil {
		return "", err
	}
	// Compress repetitive JSON/identity fields before QR encoding. The complete
	// SDK-signed event is restored and verified, not replaced by a short lookup.
	var compressed bytes.Buffer
	writer, err := zlib.NewWriterLevel(&compressed, zlib.BestCompression)
	if err != nil {
		return "", err
	}
	if _, err := writer.Write(record); err != nil {
		return "", err
	}
	if err := writer.Close(); err != nil {
		return "", err
	}
	text := qrPrefix + base64.RawURLEncoding.EncodeToString(compressed.Bytes())
	if len(text) > MaxQRText {
		return "", ErrTooLarge
	}
	return text, nil
}

// DecodeQR checks the bound, exact prefix, strict encoding, signature and expiry.
func DecodeQR(text string, now time.Time) ([]byte, error) {
	if len(text) > MaxQRText || !strings.HasPrefix(text, qrPrefix) {
		return nil, ErrInvalid
	}
	encoded := strings.TrimPrefix(text, qrPrefix)
	compressed, err := base64.RawURLEncoding.Strict().DecodeString(encoded)
	if err != nil || base64.RawURLEncoding.EncodeToString(compressed) != encoded {
		return nil, ErrInvalid
	}
	input := bytes.NewReader(compressed)
	reader, err := zlib.NewReader(input)
	if err != nil {
		return nil, ErrInvalid
	}
	wire, readErr := io.ReadAll(io.LimitReader(reader, addressbook.MaxRecordBytes+1))
	closeErr := reader.Close()
	if readErr != nil || closeErr != nil || input.Len() != 0 || len(wire) > addressbook.MaxRecordBytes {
		return nil, ErrInvalid
	}
	if _, err := addressbook.Verify(wire, now); err != nil {
		return nil, err
	}
	return wire, nil
}
