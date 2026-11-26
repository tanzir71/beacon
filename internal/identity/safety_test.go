package identity

import (
	"strings"
	"testing"

	"fiatjaf.com/nostr"
)

func TestSafetyNumberIsSymmetricIdentityBoundAndUnambiguous(t *testing.T) {
	// The SDK derives the actual public points from three small valid scalars.
	a := (nostr.SecretKey{31: 1}).Public().Hex()
	b := (nostr.SecretKey{31: 2}).Public().Hex()
	c := (nostr.SecretKey{31: 3}).Public().Hex()
	ab, err := SafetyNumber(a, b)
	if err != nil {
		t.Fatal(err)
	}
	// Independent Python cryptography point derivation + hashlib SHA-256 vector.
	if ab != "010846 663522 112260 650970 878882 493519 247527 778259 061565 531669 198479 149446 168137" {
		t.Fatalf("fingerprint format changed: %s", ab)
	}
	ba, err := SafetyNumber(b, a)
	if err != nil || ab != ba {
		t.Fatal("comparison differs by side", ab, ba, err)
	}
	ac, err := SafetyNumber(a, c)
	if err != nil || ac == ab {
		t.Fatal("identity change retained number", err)
	}
	groups := strings.Split(ab, " ")
	if len(groups) != 13 {
		t.Fatalf("groups: %q", ab)
	}
	for _, group := range groups {
		if len(group) != 6 || strings.Trim(group, "0123456789") != "" {
			t.Fatalf("not six digits: %q", group)
		}
	}
	for _, invalid := range []string{"", strings.Repeat("0", 64), strings.Repeat("f", 64), strings.ToUpper(b), a} {
		if _, err := SafetyNumber(a, invalid); err == nil {
			t.Fatalf("invalid/same identity accepted: %q", invalid)
		}
	}
}
