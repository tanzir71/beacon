package invite

import (
	"encoding/base64"
	"encoding/binary"
	"hash/crc32"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tanzir71/beacon/internal/links/addressbook"
)

// MaxSMSCharacters is one message using single-septet GSM7 characters.
const MaxSMSCharacters = 160

const smsPrefix = "BS1:"

// Every alphabet symbol is a single character in the GSM7 default table.
// Space, ESC and extension-table symbols are deliberately absent.
var smsAlphabet = func() []rune {
	var out []rune
	for c := rune('!'); c <= '~'; c++ {
		if !strings.ContainsRune("^{}\\[~]|`'", c) {
			out = append(out, c)
		}
	}
	return append(out, []rune("£¥èéùìòÇØøÅåÉäÄÖ")...)
}()

var smsIndexes = func() map[rune]byte {
	out := make(map[rune]byte, len(smsAlphabet))
	for i, c := range smsAlphabet {
		out[c] = byte(i)
	} // #nosec G115 -- the alphabet contains exactly 100 symbols.
	return out
}()

var smsCRCTable = crc32.MakeTable(crc32.Castagnoli)

// EncodeSMS retains the complete signed introduction in a compact text code.
// The checksum detects character errors; the SDK signature authenticates content.
func EncodeSMS(wire []byte, now time.Time) (string, error) {
	frame, err := addressbook.PackCompact(wire, now)
	if err != nil {
		return "", err
	}
	code := encodeSMSFrame(frame)
	if utf8.RuneCountInString(code) > MaxSMSCharacters {
		return "", ErrTooLarge
	}
	return code, nil
}

func encodeSMSFrame(frame []byte) string {
	number := new(big.Int).SetBytes(frame)
	radix := big.NewInt(100)
	var digits []byte
	for number.Sign() > 0 {
		remainder := new(big.Int)
		number.QuoRem(number, radix, remainder)
		digits = append(digits, byte(remainder.Uint64())) // #nosec G115 -- remainder is less than the radix, 100.
	}
	var body strings.Builder
	indexes := make([]byte, len(digits))
	for i := range digits {
		index := digits[len(digits)-1-i]
		indexes[i] = index
		body.WriteRune(smsAlphabet[index])
	}
	var checksum [4]byte
	binary.BigEndian.PutUint32(checksum[:], crc32.Checksum(indexes, smsCRCTable))
	return smsPrefix + body.String() + "." + base64.RawURLEncoding.EncodeToString(checksum[:])
}

// DecodeSMS validates canonical text/checksum before bounded reconstruction and
// SDK signature/expiry verification. It performs no lookup or network operation.
func DecodeSMS(code string, now time.Time) ([]byte, error) {
	if len(code) > 4*MaxSMSCharacters || !utf8.ValidString(code) || utf8.RuneCountInString(code) > MaxSMSCharacters || !strings.HasPrefix(code, smsPrefix) {
		return nil, ErrInvalid
	}
	separator := strings.LastIndexByte(code, '.')
	if separator <= len(smsPrefix) || len(code)-separator-1 != 6 {
		return nil, ErrInvalid
	}
	encodedChecksum := code[separator+1:]
	checksum, err := base64.RawURLEncoding.Strict().DecodeString(encodedChecksum)
	if err != nil || len(checksum) != 4 || base64.RawURLEncoding.EncodeToString(checksum) != encodedChecksum {
		return nil, ErrInvalid
	}
	var indexes []byte
	for _, c := range code[len(smsPrefix):separator] {
		i, ok := smsIndexes[c]
		if !ok {
			return nil, ErrInvalid
		}
		indexes = append(indexes, i)
	}
	if len(indexes) == 0 || indexes[0] == 0 || crc32.Checksum(indexes, smsCRCTable) != binary.BigEndian.Uint32(checksum) {
		return nil, ErrInvalid
	}
	number, radix := new(big.Int), big.NewInt(100)
	for _, index := range indexes {
		number.Mul(number, radix)
		number.Add(number, big.NewInt(int64(index)))
	}
	frame := number.Bytes()
	if len(frame) > addressbook.MaxCompactBytes {
		return nil, ErrInvalid
	}
	return addressbook.ExpandCompact(frame, now)
}

// Decode accepts either supported introduction format without changing trust.
func Decode(text string, now time.Time) ([]byte, error) {
	if strings.HasPrefix(text, smsPrefix) {
		return DecodeSMS(text, now)
	}
	return DecodeQR(text, now)
}
