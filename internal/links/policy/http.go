package policy

// PeerHTTP shares the existing native stream/request/traffic owners. These
// additional per-exchange bounds do not grant connections or change their caps.
type HTTPLimits struct{ HeaderBytes, RequestBytes, ResponseBytes int }

func PeerHTTP() HTTPLimits { return HTTPLimits{8 << 10, 64 << 10, 256 << 10} }

// Site streams are admitted only by an exact session site grant. Control
// exchanges retain PeerHTTP's smaller buffered limits. These are finite total
// payload/lifetime limits, not permission to dial or bypass native byte owners.
type SiteHTTPLimits struct {
	ResponseBytes, TunnelBytes int64
	BufferBytes                int
	IdleMillis, LifetimeMillis int64
}

func SiteHTTP() SiteHTTPLimits {
	return SiteHTTPLimits{64 << 20, 64 << 20, 32 << 10, 30000, 300000}
}

// Raw native traffic includes both directions, encryption, acknowledgements and
// retransmission. Closed owners retain pending I/O until native completion: at
// most one read and one write per admitted connection, plus live requests.
type SiteTransferLimits struct {
	WireBytes      int64 `json:"wire_bytes"`
	ActiveOwners   int   `json:"active_owners"`
	ResponseBytes  int64 `json:"response_bytes"`
	TunnelBytes    int64 `json:"tunnel_bytes"`
	LifetimeMillis int64 `json:"lifetime_millis"`
}

func SiteTransfers() SiteTransferLimits {
	limits := SiteHTTP()
	return SiteTransferLimits{WireBytes: 4 * limits.TunnelBytes, ActiveOwners: nativeTransferOwners, ResponseBytes: limits.ResponseBytes, TunnelBytes: limits.TunnelBytes, LifetimeMillis: limits.LifetimeMillis}
}

// Existing admitted relay streams join the live HTTP owners and at most one
// draining raw read/write per physical connection. This is not new concurrency.
const nativeTransferOwners = 2*LighthouseConnections + MaxRequests + MaxStreams

type RelayTransferLimits struct {
	BytesPerDirection int64 `json:"bytes_per_direction"`
	LifetimeMillis    int64 `json:"lifetime_millis"`
	OverheadBytes     int64 `json:"overhead_bytes"`
	ActiveOwners      int   `json:"active_owners"`
}

func RelayTransfers() RelayTransferLimits {
	return RelayTransferLimits{2 * SiteHTTP().TunnelBytes, 120000, 64 << 10, nativeTransferOwners}
}

// File objects use their authenticated manifest/chunk size, never a site-sized
// allowance. The native owner ceiling is shared with site operations.
type FileTransferLimits struct {
	ResponseBytes  int64 `json:"response_bytes"`
	OverheadBytes  int64 `json:"overhead_bytes"`
	LifetimeMillis int64 `json:"lifetime_millis"`
	ActiveOwners   int   `json:"active_owners"`
}

func FileTransfers() FileTransferLimits {
	return FileTransferLimits{int64(PeerHTTP().ResponseBytes), 64 << 10, 30000, SiteTransfers().ActiveOwners}
}

const MaxResourceBodyBytes int64 = 1 << 30

// Resource transfers require an explicit runtime action and an exact signed
// artifact. These finite active limits never enlarge the ordinary/idle budget.
type ResourceHTTPLimits struct {
	BodyBytes       int64 `json:"body_bytes"`
	OverheadBytes   int64 `json:"overhead_bytes"`
	LifetimeMillis  int64 `json:"lifetime_millis"`
	ActiveTransfers int   `json:"active_transfers"`
	Redirects       int   `json:"redirects"`
}

func ResourceHTTP() ResourceHTTPLimits {
	return ResourceHTTPLimits{MaxResourceBodyBytes, 64 << 10, 300000, internetConnections, 3}
}
