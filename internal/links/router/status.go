package router

type Snapshot struct {
	Available        bool   `json:"available"`
	Enabled          bool   `json:"enabled"`
	WANAllowed       bool   `json:"wan_allowed"`
	Active           bool   `json:"active"`
	State            string `json:"state"`
	Generation       uint64 `json:"generation"`
	ActiveGeneration uint64 `json:"active_generation"`
	Mappings         int    `json:"mappings"`
	Owned            int    `json:"owned"`
	MappingLimit     int    `json:"mapping_limit"`
	LeaseSeconds     int    `json:"lease_seconds"`
}

func (s Snapshot) Valid() bool {
	if s.MappingLimit != MaxMappings || s.LeaseSeconds != int(LeaseDuration.Seconds()) || s.Mappings < 0 || s.Mappings > s.Owned || s.Owned > MaxMappings || s.Active != (s.Mappings > 0) {
		return false
	}
	switch s.State {
	case "off", "starting", "searching", "active", "paused", "unavailable", "stopping":
	default:
		return false
	}
	if s.Active {
		return s.Available && s.Enabled && s.WANAllowed && s.State == "active" && s.ActiveGeneration == s.Generation && s.Generation > 0
	}
	return s.ActiveGeneration == 0 && s.State != "active"
}
