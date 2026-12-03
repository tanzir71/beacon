package policy

// PeerHTTP shares the existing native stream/request/traffic owners. These
// additional per-exchange bounds do not grant connections or change their caps.
type HTTPLimits struct{ HeaderBytes, RequestBytes, ResponseBytes int }

func PeerHTTP() HTTPLimits { return HTTPLimits{8 << 10, 64 << 10, 256 << 10} }
