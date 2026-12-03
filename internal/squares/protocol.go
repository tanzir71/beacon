// Package squares defines public scoped posts and bounded signed forwarding.
package squares

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"fiatjaf.com/nostr"
	"github.com/tanzir71/beacon/internal/app/delivery"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
)

const (
	Domain        = "beacon/squares/v1"
	Endpoint      = "/_beacon/squares/exchange/v1"
	MaxHops       = 3
	MaxScopes     = 8
	MaxFrameBytes = 32768
	Lifetime      = 7 * 24 * time.Hour
	grantKind     = 20081
)

var ErrPost = i18n.Errorf("squares.errorPost")
var ErrScope = i18n.Errorf("squares.errorScope")
var ErrHop = i18n.Errorf("squares.errorHop")

type Frame struct {
	Post   nostr.Event   `json:"post"`
	Grants []nostr.Event `json:"grants"`
}

// A handshake advertises only explicit session joins. At most one post travels
// per exchange; this neither introduces a peer nor grants a new connection.
type Exchange struct {
	Domain string   `json:"domain"`
	Scopes []string `json:"scopes"`
	Frame  *Frame   `json:"frame,omitempty"`
	Ack    string   `json:"ack,omitempty"`
}

type Post struct {
	ID        string `json:"id"`
	Author    string `json:"author"`
	Scope     string `json:"scope"`
	Body      string `json:"body"`
	CreatedAt int64  `json:"created_at"`
	Hops      int    `json:"hops"`
	Site      *Site  `json:"site,omitempty"`
	Copy      *Copy  `json:"copy,omitempty"`
}

func ValidScope(scope string) bool {
	kind, name, found := strings.Cut(scope, ":")
	if !found || (kind != "network" && kind != "provider" && kind != "area") || len(name) < 1 || len(name) > 48 || name[0] == '-' || name[len(name)-1] == '-' {
		return false
	}
	for _, c := range name {
		if c != '-' && (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

func ValidPublic(value string) bool {
	public, err := nostr.PubKeyFromHex(value)
	return err == nil && public.Hex() == value && public != (nostr.PubKey{})
}
func ValidID(value string) bool {
	data, err := hex.DecodeString(value)
	return err == nil && len(data) == 32 && hex.EncodeToString(data) == value
}

func (f Frame) Scope() string {
	if len(f.Post.Tags) == 2 && len(f.Post.Tags[1]) == 2 {
		return f.Post.Tags[1][1]
	}
	return ""
}
func (f Frame) View() Post {
	return Post{ID: f.Post.ID.Hex(), Author: f.Post.PubKey.Hex(), Scope: f.Scope(), Body: f.Post.Content, CreatedAt: int64(f.Post.CreatedAt), Hops: len(f.Grants), Site: parseSite(f.Post.Content, f.Scope(), int64(f.Post.CreatedAt)), Copy: parseCopy(f.Post.Content, f.Scope(), int64(f.Post.CreatedAt))}
}

func New(ctx context.Context, id *identity.Identity, scope, body string, now time.Time) (Frame, error) {
	if id == nil || !ValidScope(scope) {
		return Frame{}, ErrScope
	}
	if !validBody(body) {
		return Frame{}, ErrPost
	}
	f := Frame{Post: nostr.Event{Kind: 1, CreatedAt: nostr.Timestamp(now.Unix()), Tags: nostr.Tags{{"d", Domain}, {"s", scope}}, Content: body}, Grants: []nostr.Event{}}
	if err := id.Signer().SignEvent(ctx, &f.Post); err != nil {
		return Frame{}, err
	}
	return f, nil
}

func validBody(body string) bool {
	return len(body) > 0 && len(body) <= delivery.MaxBodyBytes && utf8.ValidString(body) && strings.TrimSpace(body) != ""
}
func signed(event nostr.Event) bool { return event.CheckID() && event.VerifySignature() }
func tag(tags nostr.Tags, index int, key, value string) bool {
	return index < len(tags) && len(tags[index]) == 2 && tags[index][0] == key && tags[index][1] == value
}

// Validate proves the complete delegation chain ending at recipient. A received
// frame must additionally bind its final grant's signer to the secured sender.
// Authors can always publish new content; these grants bound this signed post's
// admission, not what another person can copy into a different post.
func (f Frame) Validate(recipient string, now time.Time) error {
	post := f.Post
	created := int64(post.CreatedAt)
	if post.Kind != 1 || len(post.Tags) != 2 || !tag(post.Tags, 0, "d", Domain) || !tag(post.Tags, 1, "s", f.Scope()) || !ValidScope(f.Scope()) || !validBody(post.Content) || created <= 0 || created > now.Unix()+120 || created <= now.Unix()-int64(Lifetime/time.Second) || !signed(post) || len(f.Grants) > MaxHops {
		return ErrPost
	}
	owner, previous := post.PubKey.Hex(), post.ID.Hex()
	visited := map[string]bool{owner: true}
	for index, grant := range f.Grants {
		if len(grant.Tags) != 5 || grant.Kind != grantKind || grant.Content != "" || grant.PubKey.Hex() != owner || !tag(grant.Tags, 0, "d", Domain+"/hop") || !tag(grant.Tags, 1, "e", post.ID.Hex()) || len(grant.Tags[2]) != 2 || grant.Tags[2][0] != "p" || !tag(grant.Tags, 3, "prev", previous) || !tag(grant.Tags, 4, "hop", strconv.Itoa(index+1)) || !signed(grant) || grant.CreatedAt < post.CreatedAt || time.Unix(int64(grant.CreatedAt), 0).After(now.Add(2*time.Minute)) {
			return ErrHop
		}
		owner = grant.Tags[2][1]
		if !ValidPublic(owner) || visited[owner] {
			return ErrHop
		}
		visited[owner] = true
		previous = grant.ID.Hex()
	}
	if owner != recipient {
		return ErrHop
	}
	return nil
}

func (f Frame) Receive(sender, recipient string, now time.Time) error {
	if len(f.Grants) == 0 || f.Validate(recipient, now) != nil || f.Grants[len(f.Grants)-1].PubKey.Hex() != sender {
		return ErrHop
	}
	return nil
}

func (f Frame) Forward(ctx context.Context, id *identity.Identity, recipient string, now time.Time) (Frame, error) {
	if id == nil || f.Validate(id.NostrPublicKey().Hex(), now) != nil || len(f.Grants) >= MaxHops || !ValidPublic(recipient) {
		return Frame{}, ErrHop
	}
	previous := f.Post.ID.Hex()
	if len(f.Grants) > 0 {
		previous = f.Grants[len(f.Grants)-1].ID.Hex()
	}
	grant := nostr.Event{Kind: grantKind, CreatedAt: nostr.Timestamp(now.Unix()), Tags: nostr.Tags{{"d", Domain + "/hop"}, {"e", f.Post.ID.Hex()}, {"p", recipient}, {"prev", previous}, {"hop", strconv.Itoa(len(f.Grants) + 1)}}, Content: ""}
	if err := id.Signer().SignEvent(ctx, &grant); err != nil {
		return Frame{}, err
	}
	result := Frame{Post: f.Post, Grants: append(append([]nostr.Event{}, f.Grants...), grant)}
	if err := result.Validate(recipient, now); err != nil {
		return Frame{}, err
	}
	return result, nil
}

func Encode(value Exchange) ([]byte, error) {
	if value.Domain != Domain || len(value.Scopes) > MaxScopes {
		return nil, ErrScope
	}
	if value.Ack != "" {
		decoded, err := hex.DecodeString(value.Ack)
		if err != nil || len(decoded) != 32 || hex.EncodeToString(decoded) != value.Ack {
			return nil, ErrPost
		}
	}
	seen := make(map[string]bool, len(value.Scopes))
	for _, scope := range value.Scopes {
		if !ValidScope(scope) || seen[scope] {
			return nil, ErrScope
		}
		seen[scope] = true
	}
	wire, err := json.Marshal(value)
	if err != nil || len(wire) > MaxFrameBytes {
		return nil, ErrPost
	}
	return wire, nil
}

// Fixed canonical wire objects reject duplicate/aliased/unknown nested fields,
// including fields inside SDK events, before any state or forwarding changes.
func Decode(wire []byte) (Exchange, error) {
	var value Exchange
	if len(wire) > MaxFrameBytes || json.Unmarshal(wire, &value) != nil {
		return value, ErrPost
	}
	canonical, err := Encode(value)
	if err != nil || !bytes.Equal(wire, canonical) {
		return Exchange{}, ErrPost
	}
	return value, nil
}
