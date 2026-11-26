package identity

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"math/big"
	"strings"

	"github.com/btcsuite/btcd/btcec/v2/schnorr"
	"github.com/tanzir71/beacon/internal/i18n"
)

// SafetyNumber fingerprints both event keys using the standard library's SHA-256.
// The full digest is displayed as 78 decimal digits, in thirteen six-digit groups.
// Both parties get the same number; names, addresses and arrival order cannot
// change it. Comparing it is a human step, never an authentication protocol.
func SafetyNumber(local, remote string) (string, error) {
	decode := func(text string) ([]byte, error) {
		key, err := hex.DecodeString(text)
		if err != nil || len(key) != 32 || hex.EncodeToString(key) != text {
			return nil, i18n.Errorf("contacts.errorSafetyKeys")
		}
		if _, err := schnorr.ParsePubKey(key); err != nil {
			return nil, i18n.Errorf("contacts.errorSafetyKeys")
		}
		return key, nil
	}
	a, err := decode(local)
	if err != nil {
		return "", err
	}
	b, err := decode(remote)
	if err != nil {
		return "", err
	}
	if bytes.Equal(a, b) {
		return "", i18n.Errorf("contacts.errorSafetyKeys")
	}
	if bytes.Compare(a, b) > 0 {
		a, b = b, a
	}
	input := append([]byte("beacon/safety-number/v1\x00"), a...)
	input = append(input, b...)
	digest := sha256.Sum256(input)
	digits := new(big.Int).SetBytes(digest[:]).Text(10)
	digits = strings.Repeat("0", 78-len(digits)) + digits
	groups := make([]string, 0, 13)
	for i := 0; i < len(digits); i += 6 {
		groups = append(groups, digits[i:i+6])
	}
	return strings.Join(groups, " "), nil
}
