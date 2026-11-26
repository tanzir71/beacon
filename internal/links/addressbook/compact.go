package addressbook

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"net/netip"
	"strconv"
	"time"

	"fiatjaf.com/nostr"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/tanzir71/beacon/internal/i18n"
)

// MaxCompactBytes includes the complete existing 64-byte event signature.
const MaxCompactBytes = 121

// ErrCompact means signed fields cannot be represented without losing data.
var ErrCompact = i18n.Errorf("contacts.errorSMSUnrepresentable")

// PackCompact losslessly encodes a signed event with one direct IP endpoint,
// empty roles/bucket and a 24-hour lifetime. It does not sign or change fields.
func PackCompact(wire []byte, now time.Time) ([]byte, error) {
	v, err := decodeRecord(wire)
	if err != nil {
		return nil, err
	}
	if err := validAt(v.record, now); err != nil {
		return nil, err
	}
	r := v.record
	if len(r.Addresses) != 1 || len(r.Roles) != 0 || r.NetworkBucket != "" || r.ExpiresAt-r.IssuedAt != int64(MaxLifetime/time.Second) || r.IssuedAt > math.MaxUint32 {
		return nil, ErrCompact
	}
	addr, err := ma.NewMultiaddr(r.Addresses[0])
	if err != nil {
		return nil, ErrCompact
	}
	var parts []ma.Component
	ma.ForEach(addr, func(c ma.Component) bool { parts = append(parts, c); return true })
	if len(parts) != 3 && len(parts) != 4 {
		return nil, ErrCompact
	}
	if parts[0].Protocol().Code != ma.P_IP4 && parts[0].Protocol().Code != ma.P_IP6 {
		return nil, ErrCompact
	}
	ip, err := netip.ParseAddr(parts[0].Value())
	if err != nil {
		return nil, ErrCompact
	}
	flags := byte(0)
	if ip.Is6() {
		flags |= 1
	}
	if parts[1].Protocol().Code == ma.P_UDP {
		flags |= 2
	}
	port, err := strconv.ParseUint(parts[1].Value(), 10, 16)
	if err != nil || port == 0 {
		return nil, ErrCompact
	}
	id, err := peer.Decode(r.PeerID)
	if err != nil {
		return nil, ErrRecord
	}
	key, err := id.ExtractPublicKey()
	if err != nil {
		return nil, ErrRecord
	}
	compressed, err := key.Raw()
	if err != nil || len(compressed) != 33 {
		return nil, ErrRecord
	}
	result := make([]byte, 6, MaxCompactBytes)
	result[0], result[1] = 1, flags
	binary.BigEndian.PutUint32(result[2:6], uint32(r.IssuedAt)) // #nosec G115 -- positive and at most MaxUint32, checked above and by decodeRecord.
	result = append(result, compressed...)
	if ip.Is4() {
		value := ip.As4()
		result = append(result, value[:]...)
	} else {
		value := ip.As16()
		result = append(result, value[:]...)
	}
	result = binary.BigEndian.AppendUint16(result, uint16(port)) // #nosec G115 -- ParseUint above enforces a 16-bit port.
	result = append(result, v.event.Sig[:]...)
	return result, nil
}

// ExpandCompact reconstructs the canonical Nostr event and verifies its original
// signature and expiry. Both compressed-key parities retain the exact peer ID.
func ExpandCompact(frame []byte, now time.Time) ([]byte, error) {
	if len(frame) < 2 || frame[0] != 1 || frame[1]&^byte(3) != 0 {
		return nil, ErrRecord
	}
	v6 := frame[1]&1 != 0
	size := 109
	if v6 {
		size = MaxCompactBytes
	}
	if len(frame) != size {
		return nil, ErrRecord
	}
	key, err := crypto.UnmarshalSecp256k1PublicKey(frame[6:39])
	if err != nil {
		return nil, ErrRecord
	}
	id, err := peer.IDFromPublicKey(key)
	if err != nil {
		return nil, ErrRecord
	}
	var pub nostr.PubKey
	copy(pub[:], frame[7:39])
	cursor := 39
	var ip netip.Addr
	if v6 {
		ip = netip.AddrFrom16([16]byte(frame[cursor : cursor+16]))
		cursor += 16
	} else {
		ip = netip.AddrFrom4([4]byte(frame[cursor : cursor+4]))
		cursor += 4
	}
	port := binary.BigEndian.Uint16(frame[cursor : cursor+2])
	cursor += 2
	protocol, host := "/tcp/", "/ip4/"
	if v6 {
		host = "/ip6/"
	}
	endpoint := host + ip.String() + protocol + strconv.Itoa(int(port))
	if frame[1]&2 != 0 {
		endpoint = host + ip.String() + "/udp/" + strconv.Itoa(int(port)) + "/quic-v1"
	}
	issued := int64(binary.BigEndian.Uint32(frame[2:6]))
	r := Record{PublicKey: pub.Hex(), PeerID: id.String(), Addresses: []string{endpoint + "/p2p/" + id.String()}, Roles: []string{}, IssuedAt: issued, ExpiresAt: issued + int64(MaxLifetime/time.Second)}
	content, err := json.Marshal(r)
	if err != nil {
		return nil, ErrRecord
	}
	event := nostr.Event{PubKey: pub, CreatedAt: nostr.Timestamp(issued), Kind: 30078, Tags: nostr.Tags{{"d", recordDomain}}, Content: string(content)}
	copy(event.Sig[:], frame[cursor:])
	event.ID = event.GetID()
	wire, err := json.Marshal(event)
	if err != nil {
		return nil, ErrRecord
	}
	if _, err := Verify(wire, now); err != nil {
		return nil, err
	}
	return wire, nil
}
