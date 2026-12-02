package lighthouse

import "github.com/tanzir71/beacon/internal/links/policy"

// Snapshot separates the requested session role from an installed, published
// handler. Counters describe actual shared ownership, including retiring sockets.
type Snapshot struct {
	Available        bool                  `json:"available"`
	Role             string                `json:"role"`
	Enabled          bool                  `json:"enabled"`
	Active           bool                  `json:"active"`
	WANAllowed       bool                  `json:"wan_allowed"`
	Generation       uint64                `json:"generation"`
	ActiveGeneration uint64                `json:"active_generation"`
	ConnectionLimit  int                   `json:"connection_limit"`
	Connections      int                   `json:"connections"`
	WANConnections   int                   `json:"wan_connections"`
	Records          policy.RecordSnapshot `json:"records"`
}
