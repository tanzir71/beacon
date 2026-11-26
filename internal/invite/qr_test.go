package invite

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/base64"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

func TestQRRoundTripBindsSignedIdentityAndExpiry(t *testing.T) {
	id, err := identity.Open(filepath.Join(t.TempDir(), "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Truncate(time.Second)
	record := addressbook.Record{PublicKey: id.NostrPublicKey().Hex(), PeerID: id.PeerID().String(), Addresses: []string{"/ip4/192.168.1.2/tcp/4001/p2p/" + id.PeerID().String()}, Roles: []string{}, IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix()}
	wire, err := addressbook.Sign(context.Background(), id, record, now)
	if err != nil {
		t.Fatal(err)
	}
	text, err := EncodeQR(wire, now)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeQR(text, now)
	if err != nil || string(got) != string(wire) {
		t.Fatal("QR round trip", err)
	}
	compressed, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(text, qrPrefix))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeQR(qrPrefix+base64.RawURLEncoding.EncodeToString(append(compressed, '!')), now); err == nil {
		t.Fatal("trailing data on valid record accepted")
	}
	if _, err := DecodeQR(text, now.Add(time.Hour)); !errors.Is(err, addressbook.ErrExpired) {
		t.Fatal("expired invite accepted", err)
	}
	for _, invalid := range []string{"", "https://example.invalid", text + "=", text + "!", strings.Repeat("a", MaxQRText+1), strings.Replace(text, "beacon:", "other:", 1)} {
		if _, err := DecodeQR(invalid, now); err == nil {
			t.Fatal("invalid invite accepted")
		}
	}
}

func FuzzDecodeQR(f *testing.F) {
	now := time.Unix(1806000000, 0)
	id, err := identity.Open(filepath.Join(f.TempDir(), "identity.key"))
	if err != nil {
		f.Fatal(err)
	}
	r := addressbook.Record{PublicKey: id.NostrPublicKey().Hex(), PeerID: id.PeerID().String(), Addresses: []string{"/ip4/192.168.1.2/tcp/4001/p2p/" + id.PeerID().String()}, Roles: []string{}, IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix()}
	wire, err := addressbook.Sign(context.Background(), id, r, now)
	if err != nil {
		f.Fatal(err)
	}
	text, err := EncodeQR(wire, now)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(text)
	f.Add("")
	f.Add(qrPrefix + "bad")
	f.Add(strings.Repeat("a", MaxQRText+1))
	f.Fuzz(func(_ *testing.T, text string) { _, _ = DecodeQR(text, now) })
}

func TestQRDecompressionIsBoundedAndRejectsTrailingData(t *testing.T) {
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	if _, err := w.Write(bytes.Repeat([]byte("a"), addressbook.MaxRecordBytes+1)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{buf.Bytes(), append(bytes.Clone(buf.Bytes()), []byte("trailing")...), []byte("not zlib")} {
		if _, err := DecodeQR(qrPrefix+base64.RawURLEncoding.EncodeToString(data), time.Now()); err == nil {
			t.Fatal("invalid compressed payload accepted")
		}
	}
}
