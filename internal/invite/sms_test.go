package invite

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

// ETSI TS 123 038 v19 section 6.2.1; ESC needs a second septet and is excluded.
const gsmDefaultTest = "@£$¥èéùìòÇ\nØø\rÅåΔ_ΦΓΛΩΠΨΣΘΞ\x1bÆæßÉ !\"#¤%&'()*+,-./0123456789:;<=>?¡ABCDEFGHIJKLMNOPQRSTUVWXYZÄÖÑÜ§¿abcdefghijklmnopqrstuvwxyzäöñüà"

func smsRecord(t testing.TB, endpoint string) ([]byte, time.Time) {
	t.Helper()
	id, err := identity.Open(filepath.Join(t.TempDir(), "identity.key"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1806000000, 0)
	r := addressbook.Record{PublicKey: id.NostrPublicKey().Hex(), PeerID: id.PeerID().String(), Addresses: []string{endpoint + "/p2p/" + id.PeerID().String()}, Roles: []string{}, IssuedAt: now.Unix(), ExpiresAt: now.Add(addressbook.MaxLifetime).Unix()}
	wire, err := addressbook.Sign(context.Background(), id, r, now)
	if err != nil {
		t.Fatal(err)
	}
	return wire, now
}

func FuzzDecodeSMS(f *testing.F) {
	wire, now := smsRecord(f, "/ip6/2001:db8::1/udp/65535/quic-v1")
	code, err := EncodeSMS(wire, now)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(code)
	f.Add("BS1:.")
	f.Add(strings.Repeat("£", 161))
	f.Add("BS1:\xff.______")
	f.Fuzz(func(t *testing.T, text string) {
		decoded, err := DecodeSMS(text, now)
		if err != nil {
			return
		}
		if len(decoded) > addressbook.MaxRecordBytes {
			t.Fatal("unbounded decoded record")
		}
		if _, err := addressbook.Verify(decoded, now); err != nil {
			t.Fatal("decoder returned an unauthenticated record", err)
		}
		canonical, err := EncodeSMS(decoded, now)
		if err != nil || canonical != text {
			t.Fatal("accepted a noncanonical SMS", err)
		}
	})
}

func TestSMSRoundTripUsesOneGSM7MessageAndExistingSignature(t *testing.T) {
	for _, endpoint := range []string{"/ip4/192.168.1.2/tcp/4001", "/ip4/192.168.1.2/udp/4001/quic-v1", "/ip6/2001:db8:1234:5678:90ab:cdef:ffff:1/tcp/65535", "/ip6/2001:db8:1234:5678:90ab:cdef:ffff:1/udp/65535/quic-v1"} {
		t.Run(endpoint, func(t *testing.T) {
			wire, now := smsRecord(t, endpoint)
			code, err := EncodeSMS(wire, now)
			if err != nil || utf8.RuneCountInString(code) > 160 {
				t.Fatal("not one SMS", utf8.RuneCountInString(code), err)
			}
			for _, c := range code {
				if c == '\x1b' || !strings.ContainsRune(gsmDefaultTest, c) {
					t.Fatalf("not single-septet GSM7: %q", c)
				}
			}
			decoded, err := DecodeSMS(code, now)
			if err != nil || !bytes.Equal(decoded, wire) {
				t.Fatal("SMS changed signed introduction", err)
			}
			if _, err := DecodeSMS(code, now.Add(addressbook.MaxLifetime)); !errors.Is(err, addressbook.ErrExpired) {
				t.Fatal("expiry boundary accepted", err)
			}
		})
	}
}

func TestSMSDetectsEverySingleCharacterSubstitution(t *testing.T) {
	wire, now := smsRecord(t, "/ip6/2001:db8::ffff/tcp/65535")
	code, err := EncodeSMS(wire, now)
	if err != nil {
		t.Fatal(err)
	}
	runes := []rune(code)
	for i, original := range runes {
		for _, replacement := range gsmDefaultTest + "^{}\\[~]|€`🙂" {
			if replacement == original {
				continue
			}
			runes[i] = replacement
			if _, err := DecodeSMS(string(runes), now); err == nil {
				t.Fatalf("single-character error accepted at %d: %q to %q", i, original, replacement)
			}
		}
		runes[i] = original
	}
}

func TestSMSDetectsSingleCharacterInsertionDeletionAndAdjacentSwap(t *testing.T) {
	wire, now := smsRecord(t, "/ip6/2001:db8::ffff/udp/65535/quic-v1")
	code, err := EncodeSMS(wire, now)
	if err != nil {
		t.Fatal(err)
	}
	runes := []rune(code)
	for i := range runes {
		deleted := append(append([]rune{}, runes[:i]...), runes[i+1:]...)
		if _, err := DecodeSMS(string(deleted), now); err == nil {
			t.Fatalf("deletion accepted at %d", i)
		}
		if i+1 < len(runes) && runes[i] != runes[i+1] {
			swapped := slices.Clone(runes)
			swapped[i], swapped[i+1] = swapped[i+1], swapped[i]
			if _, err := DecodeSMS(string(swapped), now); err == nil {
				t.Fatalf("adjacent swap accepted at %d", i)
			}
		}
	}
	for i := 0; i <= len(runes); i++ {
		for _, c := range gsmDefaultTest + "^{}\\[~]|€`🙂" {
			inserted := append(append(append([]rune{}, runes[:i]...), c), runes[i:]...)
			if _, err := DecodeSMS(string(inserted), now); err == nil {
				t.Fatalf("insertion %q accepted at %d", c, i)
			}
		}
	}
}

func TestSMSChecksumCannotReplaceSignatureValidation(t *testing.T) {
	wire, now := smsRecord(t, "/ip4/192.168.1.2/tcp/4001")
	frame, err := addressbook.PackCompact(wire, now)
	if err != nil {
		t.Fatal(err)
	}
	frame[len(frame)-1] ^= 1
	code := encodeSMSFrame(frame)
	if _, err := DecodeSMS(code, now); !errors.Is(err, addressbook.ErrRecord) {
		t.Fatal("checksum alone authenticated corrupted signature", err)
	}
	for _, bad := range []string{"", code + "!", strings.Repeat("A", 161), "BS2:" + code[4:]} {
		if _, err := DecodeSMS(bad, now); err == nil {
			t.Fatal("invalid SMS accepted")
		}
	}
}

func TestSMSAlphabetAndAbsoluteSizeBound(t *testing.T) {
	if len(smsAlphabet) != 100 || len(smsIndexes) != 100 {
		t.Fatal("alphabet is not 100 distinct symbols")
	}
	for _, c := range smsAlphabet {
		if c == '\x1b' || c == ' ' || c == '\'' || !strings.ContainsRune(gsmDefaultTest, c) {
			t.Fatalf("unsupported transport symbol %q", c)
		}
	}
	if size := utf8.RuneCountInString(encodeSMSFrame(bytes.Repeat([]byte{255}, addressbook.MaxCompactBytes))); size > MaxSMSCharacters {
		t.Fatalf("maximum compact frame is %d septets", size)
	}
}
