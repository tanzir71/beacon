package lighthouse

import "github.com/tanzir71/beacon/internal/links/policy"

// RelaySnapshot contains only local aggregate service facts, never identities,
// reservation vouchers or evidence that a recipient received a message.
// Bytes counts SDK payload copied, not socket allowance or recipient commits.
type RelaySnapshot struct {
	Available    bool        `json:"available"`
	Reservations int         `json:"reservations"`
	Circuits     int         `json:"circuits"`
	Refused      uint64      `json:"refused"`
	Bytes        uint64      `json:"bytes"`
	Limits       RelayLimits `json:"limits"`
}

type RelayLimits struct {
	Reservations      int   `json:"reservations"`
	ReservationsIP    int   `json:"reservations_per_ip"`
	ReservationsASN   int   `json:"reservations_per_asn"`
	ReservationSecs   int64 `json:"reservation_seconds"`
	CircuitsPerPeer   int   `json:"circuits_per_peer"`
	CircuitSecs       int64 `json:"circuit_seconds"`
	BytesPerDirection int64 `json:"bytes_per_direction"`
	BufferBytes       int   `json:"buffer_bytes"`
}

// RelayClientSnapshot reports this node's own reserved path and owned circuits.
// It does not imply permission to serve as a relay or geographic reachability.
type RelayClientSnapshot struct {
	Available bool  `json:"available"`
	Reserved  bool  `json:"reserved"`
	ExpiresAt int64 `json:"expires_at"`
	Circuits  int   `json:"circuits"`
}

// ConnectionUpgradeSnapshot reports standard transport coordination outcomes,
// not geographic reach, private-message permission or recipient commits.
type ConnectionUpgradeSnapshot struct {
	Available  bool   `json:"available"`
	Active     int    `json:"active"`
	Attempts   uint64 `json:"attempts"`
	Successful uint64 `json:"successful"`
	Refused    uint64 `json:"refused"`
}

func (s ConnectionUpgradeSnapshot) Valid() bool {
	return s.Active >= 0 && s.Active <= policy.MaxRequests && s.Successful <= s.Attempts
}

func (s RelayClientSnapshot) Valid() bool {
	return s.Circuits >= 0 && s.Circuits <= policy.LighthouseConnections &&
		(s.Reserved && s.Available && s.ExpiresAt > 0 || !s.Reserved && s.ExpiresAt == 0)
}

func (s RelaySnapshot) Valid() bool {
	if s.Reservations < 0 || s.Reservations > policy.LighthouseConnections || s.Circuits < 0 || s.Circuits > policy.MaxStreams {
		return false
	}
	if !s.Available {
		return true
	}
	l := s.Limits
	return l.Reservations > 0 && l.Reservations <= policy.LighthouseConnections && s.Reservations <= l.Reservations &&
		l.ReservationsIP > 0 && l.ReservationsIP <= 8 && l.ReservationsASN > 0 && l.ReservationsASN <= 32 &&
		l.ReservationSecs > 0 && l.ReservationSecs <= 3600 && l.CircuitsPerPeer > 0 && l.CircuitsPerPeer <= 16 &&
		l.CircuitSecs > 0 && l.CircuitSecs <= policy.RelayTransfers().LifetimeMillis/1000 && l.BytesPerDirection > 0 && l.BytesPerDirection <= policy.RelayTransfers().BytesPerDirection &&
		l.BufferBytes > 0 && l.BufferBytes <= 2048
}
