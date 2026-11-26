package policy

// ExchangeFrameBytes bounds the complete length-prefixed application frame.
const ExchangeFrameBytes = 64 << 10

// ExchangeLimits bounds authenticated public-record traffic independently of
// the unchanged transport connection/request/dial caps. Values are per minute.
type ExchangeLimits struct {
	RequestsPerPeer     int `json:"requests_per_peer"`
	RequestsGlobal      int `json:"requests_global"`
	BytesPerPeer        int `json:"bytes_per_peer"`
	BytesGlobal         int `json:"bytes_global"`
	RecordsPerPeer      int `json:"records_per_peer"`
	RecordsGlobal       int `json:"records_global"`
	RecordsPerFrame     int `json:"records_per_frame"`
	FrameBytes          int `json:"frame_bytes"`
	WindowSeconds       int `json:"window_seconds"`
	PublishSeconds      int `json:"publish_seconds"`
	AddressCheckSeconds int `json:"address_check_seconds"`
}

// Exchange returns an independent copy of the implemented LAN exchange limits.
func Exchange() ExchangeLimits {
	return ExchangeLimits{RequestsPerPeer: 4, RequestsGlobal: 16, BytesPerPeer: 128 << 10,
		BytesGlobal: 512 << 10, RecordsPerPeer: 32, RecordsGlobal: 128, RecordsPerFrame: 8,
		FrameBytes: ExchangeFrameBytes, WindowSeconds: 60, PublishSeconds: 6 * 60 * 60, AddressCheckSeconds: 5}
}

// RecordSnapshot contains current publication times and aggregate exchange facts,
// never local names, verified flags, signed records or private contact identities.
type RecordSnapshot struct {
	Available bool           `json:"available"`
	IssuedAt  int64          `json:"issued_at"`
	ExpiresAt int64          `json:"expires_at"`
	Completed uint64         `json:"completed"`
	Imported  uint64         `json:"imported"`
	Refused   uint64         `json:"refused"`
	Limits    ExchangeLimits `json:"limits"`
}
