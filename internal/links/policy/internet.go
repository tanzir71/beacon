package policy

import (
	"math/rand/v2"
	"time"
)

const (
	trafficWindowSeconds = 61
	internetConnections  = 4
)

// InternetLimits defines admission limits; it does not install a WAN transport.
type InternetLimits struct {
	OrdinaryConnections          int   `json:"ordinary_connections"`
	InternetConnections          int   `json:"internet_connections"`
	DestinationsHour             int   `json:"destinations_hour"`
	DestinationsAfterReach       int   `json:"destinations_after_reach"`
	DestinationsDay              int   `json:"destinations_day"`
	HourSeconds                  int64 `json:"hour_seconds"`
	DaySeconds                   int64 `json:"day_seconds"`
	AttemptMillis                int64 `json:"attempt_millis"`
	ClockSlackMillis             int64 `json:"clock_slack_millis"`
	RetryTargets                 int   `json:"retry_targets"`
	DNSSockets                   int   `json:"dns_sockets"`
	DNSAnswers                   int   `json:"dns_answers"`
	SocketBytesMinute            int   `json:"socket_bytes_minute"`
	SocketChunkBytes             int   `json:"socket_chunk_bytes"`
	PeerReadBytes                int   `json:"peer_read_bytes"`
	TrafficWindowSeconds         int64 `json:"traffic_window_seconds"`
	ResponseHeaderBytes          int64 `json:"response_header_bytes"`
	DNSServers                   int   `json:"dns_servers"`
	DNSConfigBytes               int64 `json:"dns_config_bytes"`
	DNSMessageBytes              int   `json:"dns_message_bytes"`
	DNSUDPPayloadBytes           int   `json:"dns_udp_payload_bytes"`
	DNSSocketMillis              int64 `json:"dns_socket_millis"`
	DNSAdapters                  int   `json:"dns_adapters"`
	DNSConfigAttempts            int   `json:"dns_config_attempts"`
	TLSCertificates              int   `json:"tls_certificates"`
	TLSCertificateBytes          int   `json:"tls_certificate_bytes"`
	WSMessageBytes               int64 `json:"ws_message_bytes"`
	WSIncoming                   int   `json:"ws_incoming"`
	WSPending                    int   `json:"ws_pending"`
	WSUserPublications           int   `json:"ws_user_publications"`
	WSChallengeBytes             int   `json:"ws_challenge_bytes"`
	OperationMillis              int64 `json:"operation_millis"`
	KeepaliveMinMillis           int64 `json:"keepalive_min_millis"`
	KeepaliveMaxMillis           int64 `json:"keepalive_max_millis"`
	ActivityIdleMillis           int64 `json:"activity_idle_millis"`
	ActivityPollMillis           int64 `json:"activity_poll_millis"`
	ActivityFreshMillis          int64 `json:"activity_fresh_millis"`
	ActivityProbeMillis          int64 `json:"activity_probe_millis"`
	ActivityOutputBytes          int   `json:"activity_output_bytes"`
	WSExchangePaddingBytes       int   `json:"ws_exchange_padding_bytes"`
	WSAllowanceUnitBytes         int   `json:"ws_allowance_unit_bytes"`
	WSAllowanceUnitOverheadBytes int   `json:"ws_allowance_unit_overhead_bytes"`
}

// Internet returns a copy of the fixed admission policy, not caller-editable state.
func Internet() InternetLimits {
	return InternetLimits{
		OrdinaryConnections: MaxConnections, InternetConnections: internetConnections,
		DestinationsHour: 20, DestinationsAfterReach: 60, DestinationsDay: 200,
		HourSeconds: 3600, DaySeconds: 86400,
		AttemptMillis: 10000, ClockSlackMillis: 1000, RetryTargets: 256,
		DNSSockets: 8, DNSAnswers: 8, DNSServers: 3,
		DNSConfigBytes: 65536, DNSMessageBytes: 8192, DNSUDPPayloadBytes: 512,
		DNSSocketMillis: 1000,
		DNSAdapters:     128, DNSConfigAttempts: 3,
		TLSCertificates: 16, TLSCertificateBytes: 65536,
		WSMessageBytes: 65536, WSIncoming: 8, WSPending: 2, WSUserPublications: 1, WSChallengeBytes: 1024,
		OperationMillis: 2000, KeepaliveMinMillis: 25000, KeepaliveMaxMillis: 30000,
		ActivityIdleMillis: 300000, ActivityPollMillis: 5000, ActivityFreshMillis: 10000,
		ActivityProbeMillis: 1000, ActivityOutputBytes: 65536,
		WSExchangePaddingBytes: 4096, WSAllowanceUnitBytes: 512, WSAllowanceUnitOverheadBytes: 64,
		SocketBytesMinute: 59000, SocketChunkBytes: 2048, PeerReadBytes: 64,
		TrafficWindowSeconds: trafficWindowSeconds, ResponseHeaderBytes: 16384,
	}
}

// InternetKeepaliveDelay supplies non-secret scheduling jitter within policy.
func InternetKeepaliveDelay() time.Duration {
	limits := Internet()
	return time.Duration(limits.KeepaliveMinMillis+rand.Int64N(limits.KeepaliveMaxMillis-limits.KeepaliveMinMillis+1)) * time.Millisecond // #nosec G404 -- public, non-secret keepalive scheduling jitter; not keys, tokens or protocol nonces.
}
