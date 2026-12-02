package invite

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/bytemare/opaque"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/links/addressbook"
)

const SpokenLifetime = 2 * time.Minute
const SpokenFrameBytes = 8 << 10

var ErrSpoken = i18n.Errorf("contacts.spokenError")

// Only one password stretching operation may allocate its 16 MiB workspace at
// once in this process. Inputs never choose the KSF, parameters or allocation.
var spokenStretch = make(chan struct{}, 1)

func stretch(ctx context.Context, fn func() error) error {
	select {
	case spokenStretch <- struct{}{}:
		defer func() { <-spokenStretch }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := fn(); err != nil {
		return ErrSpoken
	}
	return ctx.Err()
}

func spokenOptions() *opaque.ClientOptions {
	return &opaque.ClientOptions{KSFParameters: []uint64{3, 16 * 1024, 1}}
}

func spokenConfiguration(words, lighthouse string) (*opaque.Configuration, []byte, error) {
	room, err := SpokenRoom(words)
	key, keyErr := hex.DecodeString(lighthouse)
	if err != nil || keyErr != nil || len(key) != 32 || hex.EncodeToString(key) != lighthouse {
		return nil, nil, ErrSpoken
	}
	binding := []byte("beacon/spoken-invite/opaque/v1\x00" + lighthouse + "\x00" + room)
	conf := opaque.DefaultConfiguration()
	conf.Context = bytes.Clone(binding)
	return conf, binding, nil
}

var spokenClientID = []byte("beacon/spoken/joiner/v1")
var spokenServerID = []byte("beacon/spoken/inviter/v1")

// SpokenSender holds the PAKE verifier and signed invitation only on the
// inviting device. Its owner serializes calls and closes it on every exit.
// No registration record, key material or phrase goes to the lighthouse.
type SpokenSender struct {
	server        *opaque.Server
	record        *opaque.ClientRecord
	output        *opaque.ServerOutput
	binding, wire []byte
	expires       time.Time
	started       bool
}

func NewSpokenSender(ctx context.Context, words, lighthouse string, wire []byte, now time.Time) (*SpokenSender, error) {
	canonical, err := NormalizeWords(words)
	if err != nil {
		return nil, ErrSpoken
	}
	r, err := addressbook.Verify(wire, now)
	if err != nil {
		return nil, err
	}
	conf, binding, err := spokenConfiguration(canonical, lighthouse)
	if err != nil {
		return nil, err
	}
	server, err := conf.Server()
	if err != nil {
		return nil, err
	}
	private, public := conf.KeyGen()
	material := &opaque.ServerKeyMaterial{Identity: bytes.Clone(spokenServerID), PrivateKey: private, PublicKeyBytes: public.Encode(), OPRFGlobalSeed: conf.GenerateOPRFSeed()}
	if err := server.SetKeyMaterial(material); err != nil {
		private.Zero()
		clear(material.OPRFGlobalSeed)
		return nil, err
	}
	s := &SpokenSender{server: server, binding: binding, wire: bytes.Clone(wire), expires: now.Add(SpokenLifetime)}
	if deadline := time.Unix(r.ExpiresAt, 0); deadline.Before(s.expires) {
		s.expires = deadline
	}
	client, err := conf.Client()
	if err != nil {
		s.Close()
		return nil, err
	}
	defer client.ClearState()
	password := []byte(canonical)
	defer clear(password)
	credential := make([]byte, 32)
	if _, err := rand.Read(credential); err != nil {
		s.Close()
		return nil, err
	}
	request, err := client.RegistrationInit(password)
	if err == nil {
		response, responseErr := server.RegistrationResponse(request, credential, nil)
		err = responseErr
		if err == nil {
			err = stretch(ctx, func() error {
				record, export, finishErr := client.RegistrationFinalize(response, spokenClientID, spokenServerID, spokenOptions())
				clear(export)
				if finishErr == nil {
					s.record = &opaque.ClientRecord{CredentialIdentifier: credential, ClientIdentity: bytes.Clone(spokenClientID), RegistrationRecord: record}
				}
				return finishErr
			})
		}
	}
	if err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *SpokenSender) ExpiresAt() time.Time { return s.expires }

func (s *SpokenSender) Challenge(ke1 []byte, now time.Time) ([]byte, error) {
	if s.server == nil || s.started || !now.Before(s.expires) || len(ke1) > SpokenFrameBytes {
		return nil, ErrSpoken
	}
	s.started = true // Malformed input consumes this one-use attempt too.
	message, err := s.server.Deserialize.KE1(ke1)
	if err != nil {
		return nil, ErrSpoken
	}
	response, output, err := s.server.GenerateKE2(message, s.record)
	if err != nil {
		return nil, ErrSpoken
	}
	s.output = output
	return response.Serialize(), nil
}

// Seal cannot release the invitation until the library verifies KE3. A wrong
// word, malformed confirmation or replay consumes the attempt without a body.
func (s *SpokenSender) Seal(ke3 []byte, now time.Time) ([]byte, error) {
	defer s.Close()
	if s.server == nil || s.output == nil || !now.Before(s.expires) || len(ke3) > SpokenFrameBytes {
		return nil, ErrSpoken
	}
	message, err := s.server.Deserialize.KE3(ke3)
	if err != nil || s.server.LoginFinish(message, s.output.ClientMAC) != nil {
		return nil, ErrSpoken
	}
	if _, err := addressbook.Verify(s.wire, now); err != nil {
		return nil, err
	}
	aead, err := spokenAEAD(s.output.SessionSecret, s.binding)
	if err != nil {
		return nil, err
	}
	sealed := aead.Seal(nil, nil, s.wire, s.binding)
	if len(sealed) > SpokenFrameBytes {
		return nil, ErrTooLarge
	}
	return sealed, nil
}

func (s *SpokenSender) Close() {
	if s.output != nil {
		clear(s.output.ClientMAC)
		clear(s.output.SessionSecret)
		s.output = nil
	}
	if s.server != nil {
		s.server.ServerKeyMaterial.PrivateKey.Zero()
		clear(s.server.ServerKeyMaterial.OPRFGlobalSeed)
		s.server = nil
	}
	clear(s.wire)
	s.wire = nil
	if s.record != nil {
		clear(s.record.CredentialIdentifier)
		clear(s.record.MaskingKey)
		clear(s.record.Envelope)
	}
	s.record = nil
}

type SpokenReceiver struct {
	client          *opaque.Client
	binding, secret []byte
	confirmed       bool
}

func NewSpokenReceiver(words, lighthouse string) (*SpokenReceiver, []byte, error) {
	canonical, err := NormalizeWords(words)
	if err != nil {
		return nil, nil, ErrSpoken
	}
	conf, binding, err := spokenConfiguration(canonical, lighthouse)
	if err != nil {
		return nil, nil, err
	}
	client, err := conf.Client()
	if err != nil {
		return nil, nil, err
	}
	password := []byte(canonical)
	defer clear(password)
	ke1, err := client.GenerateKE1(password)
	if err != nil {
		client.ClearState()
		return nil, nil, ErrSpoken
	}
	return &SpokenReceiver{client: client, binding: binding}, ke1.Serialize(), nil
}

func (r *SpokenReceiver) Confirm(ctx context.Context, ke2 []byte) ([]byte, error) {
	if r.client == nil || r.confirmed || len(ke2) > SpokenFrameBytes {
		return nil, ErrSpoken
	}
	r.confirmed = true
	message, err := r.client.Deserialize.KE2(ke2)
	if err != nil {
		r.Close()
		return nil, ErrSpoken
	}
	var confirmation []byte
	err = stretch(ctx, func() error {
		ke3, secret, export, err := r.client.GenerateKE3(message, spokenClientID, spokenServerID, spokenOptions())
		clear(export)
		if err == nil {
			r.secret = secret
			confirmation = ke3.Serialize()
		} else {
			clear(secret)
		}
		return err
	})
	if err != nil {
		r.Close()
		return nil, ErrSpoken
	}
	return confirmation, nil
}

func (r *SpokenReceiver) Open(sealed []byte, now time.Time) ([]byte, error) {
	defer r.Close()
	if len(r.secret) == 0 || len(sealed) > SpokenFrameBytes {
		return nil, ErrSpoken
	}
	aead, err := spokenAEAD(r.secret, r.binding)
	if err != nil {
		return nil, err
	}
	wire, err := aead.Open(nil, nil, sealed, r.binding)
	if err != nil {
		return nil, ErrSpoken
	}
	if _, err := addressbook.Verify(wire, now); err != nil {
		clear(wire)
		return nil, err
	}
	return wire, nil
}

func (r *SpokenReceiver) Close() {
	if r.client != nil {
		r.client.ClearState()
		r.client = nil
	}
	clear(r.secret)
	r.secret = nil
}

func spokenAEAD(secret, binding []byte) (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, secret, nil, string(binding)+"\x00invite-body", 32)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}
