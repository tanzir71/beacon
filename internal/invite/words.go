package invite

import (
	"crypto/rand"
	_ "embed"
	"math/big"
	"strings"
)

// The BIP-39 English vocabulary is used only for spelling random invitations,
// never for wallet/identity derivation. Source: go-bip39 v1.1.0; see wordlist/LICENSE.
//
//go:embed wordlist/english.txt
var spokenVocabulary string

var spokenWords = strings.Fields(spokenVocabulary)

// GenerateWords chooses three independent uniform words with crypto/rand. The
// first is a public rendezvous slot; the remaining two carry 22 secret bits.
// These short, one-attempt invitations require PAKE, expiry and online limits.
func GenerateWords() (string, error) {
	var words [3]string
	for i := range words {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(spokenWords))))
		if err != nil {
			return "", err
		}
		words[i] = spokenWords[n.Int64()]
	}
	return strings.Join(words[:], " "), nil
}

// NormalizeWords accepts the same three words spoken with spaces or hyphens.
// It never corrects or guesses a word. No hash of the secret words is published.
func NormalizeWords(text string) (string, error) {
	if len(text) > 80 {
		return "", ErrInvalid
	}
	words := strings.Fields(strings.ReplaceAll(strings.ToLower(text), "-", " "))
	if len(words) != 3 {
		return "", ErrInvalid
	}
	for _, word := range words {
		if !ValidSpokenRoom(word) {
			return "", ErrInvalid
		}
	}
	return strings.Join(words, " "), nil
}

// ValidSpokenRoom validates a public slot without accepting the secret words.
func ValidSpokenRoom(room string) bool {
	if len(room) < 3 || len(room) > 8 {
		return false
	}
	// The fixed vocabulary is sorted; this avoids an unbounded input map.
	lo, hi := 0, len(spokenWords)
	for lo < hi {
		mid := (lo + hi) / 2
		if spokenWords[mid] < room {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo < len(spokenWords) && spokenWords[lo] == room
}

func SpokenRoom(words string) (string, error) {
	canonical, err := NormalizeWords(words)
	if err != nil {
		return "", err
	}
	return strings.SplitN(canonical, " ", 2)[0], nil
}
