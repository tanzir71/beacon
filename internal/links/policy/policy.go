// Package policy holds fixed admission limits shared by routing and transport.
// WAN transport is not enabled by these LAN limits.
package policy

import (
	"math/rand/v2"
	"time"
)

// Fixed LAN admission caps preserve the existing B1 defaults.
const (
	MaxConnections       = 32
	MaxStreams           = 64
	MaxRequests          = 16
	MaxPeers             = 256
	MaxAddresses         = 8
	MaxPublicAddresses   = 4
	LANAttemptsPerSecond = 8
)

// Limits is the current implemented LAN policy, not permission to use a path.
type Limits struct {
	Connections          int      `json:"connections"`
	Streams              int      `json:"streams"`
	Requests             int      `json:"requests"`
	Peers                int      `json:"peers"`
	Addresses            int      `json:"addresses"`
	LANAttemptsPerSecond int      `json:"lan_attempts_per_second"`
	RetrySeconds         [4]int64 `json:"retry_seconds"`
	RetryJitterPercent   int      `json:"retry_jitter_percent"`
}

// LAN returns a value copy; callers cannot edit the enforced defaults.
func LAN() Limits {
	return Limits{Connections: MaxConnections, Streams: MaxStreams, Requests: MaxRequests,
		Peers: MaxPeers, Addresses: MaxAddresses, LANAttemptsPerSecond: LANAttemptsPerSecond,
		RetrySeconds: [4]int64{30, 120, 600, 3600}, RetryJitterPercent: 20}
}

// Lighthouse is the fixed profile owned only by an explicitly enabled Run.
// Byte, destination, retry, stream and request ceilings remain shared/unchanged.
func Lighthouse() Limits {
	limits := LAN()
	limits.Connections = LighthouseConnections
	limits.Peers = LighthouseConnections
	return limits
}

// RetryDelay draws bounded non-secret jitter, with millisecond precision.
func RetryDelay(step int) time.Duration {
	limits := LAN()
	step = max(0, min(step, len(limits.RetrySeconds)-1))
	base := limits.RetrySeconds[step] * 1000
	jitter := int64(limits.RetryJitterPercent)
	minimum, spread := base*(100-jitter)/100, base*2*jitter/100
	return time.Duration(minimum+rand.Int64N(spread+1)) * time.Millisecond // #nosec G404 -- public retry jitter is not a secret, key or cryptographic value.
}

// Counts counts actual transport calls, separated from candidate filtering.
type Counts struct {
	ApprovedSeed        uint64 `json:"approved_seed"`
	SignedRecord        uint64 `json:"signed_record"`
	LANDiscovery        uint64 `json:"lan_discovery"`
	Explicit            uint64 `json:"explicit"`
	UnintroducedRefused uint64 `json:"unintroduced_refused"`
}

// Snapshot exposes no addresses, keys, record contents or human trust.
type Snapshot struct {
	Available      bool            `json:"available"`
	ConnectedPeers int             `json:"connected_peers"`
	LANPeers       int             `json:"lan_peers"`
	InternetPeers  int             `json:"internet_peers"`
	Limits         Limits          `json:"limits"`
	Counts         Counts          `json:"counts"`
	Records        *RecordSnapshot `json:"records,omitempty"`
}
