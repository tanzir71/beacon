package policy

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
}

// Internet returns a copy of the fixed admission policy, not caller-editable state.
func Internet() InternetLimits {
	return InternetLimits{OrdinaryConnections: MaxConnections, InternetConnections: 4, DestinationsHour: 20, DestinationsAfterReach: 60, DestinationsDay: 200, HourSeconds: 3600, DaySeconds: 86400, AttemptMillis: 10000, ClockSlackMillis: 1000, RetryTargets: 256}
}
