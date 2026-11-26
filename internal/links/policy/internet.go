package policy

const trafficWindowSeconds = 61

// InternetLimits defines admission limits; it does not install a WAN transport.
type InternetLimits struct {
	OrdinaryConnections    int   `json:"ordinary_connections"`
	InternetConnections    int   `json:"internet_connections"`
	DestinationsHour       int   `json:"destinations_hour"`
	DestinationsAfterReach int   `json:"destinations_after_reach"`
	DestinationsDay        int   `json:"destinations_day"`
	HourSeconds            int64 `json:"hour_seconds"`
	DaySeconds             int64 `json:"day_seconds"`
	AttemptMillis          int64 `json:"attempt_millis"`
	ClockSlackMillis       int64 `json:"clock_slack_millis"`
	RetryTargets           int   `json:"retry_targets"`
	DNSSockets             int   `json:"dns_sockets"`
	DNSAnswers             int   `json:"dns_answers"`
	SocketBytesMinute      int   `json:"socket_bytes_minute"`
	SocketChunkBytes       int   `json:"socket_chunk_bytes"`
	TrafficWindowSeconds   int64 `json:"traffic_window_seconds"`
	ResponseHeaderBytes    int64 `json:"response_header_bytes"`
	DNSServers             int   `json:"dns_servers"`
	DNSConfigBytes         int64 `json:"dns_config_bytes"`
	DNSMessageBytes        int   `json:"dns_message_bytes"`
	DNSUDPPayloadBytes     int   `json:"dns_udp_payload_bytes"`
	DNSSocketMillis        int64 `json:"dns_socket_millis"`
	DNSAdapters            int   `json:"dns_adapters"`
	DNSConfigAttempts      int   `json:"dns_config_attempts"`
	TLSCertificates        int   `json:"tls_certificates"`
	TLSCertificateBytes    int   `json:"tls_certificate_bytes"`
}

// Internet returns a copy of the fixed admission policy, not caller-editable state.
func Internet() InternetLimits {
	return InternetLimits{
		OrdinaryConnections: MaxConnections, InternetConnections: 4,
		DestinationsHour: 20, DestinationsAfterReach: 60, DestinationsDay: 200,
		HourSeconds: 3600, DaySeconds: 86400,
		AttemptMillis: 10000, ClockSlackMillis: 1000, RetryTargets: 256,
		DNSSockets: 8, DNSAnswers: 8, DNSServers: 3,
		DNSConfigBytes: 65536, DNSMessageBytes: 8192, DNSUDPPayloadBytes: 512,
		DNSSocketMillis: 1000,
		DNSAdapters:     128, DNSConfigAttempts: 3,
		TLSCertificates: 16, TLSCertificateBytes: 65536,
		SocketBytesMinute: 59000, SocketChunkBytes: 2048,
		TrafficWindowSeconds: trafficWindowSeconds, ResponseHeaderBytes: 16384,
	}
}
