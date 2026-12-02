package lighthouse

import "github.com/tanzir71/beacon/internal/links/policy"

// Snapshot separates the requested session role from an installed, published
// handler. Counters describe actual shared ownership, including retiring sockets.
type Snapshot struct {
	Available          bool                      `json:"available"`
	Role               string                    `json:"role"` // Legacy rendezvous identifier; Roles/ActiveRoles are authoritative.
	Roles              []string                  `json:"roles"`
	ActiveRoles        []string                  `json:"active_roles"`
	Enabled            bool                      `json:"enabled"`
	Active             bool                      `json:"active"`
	WANAllowed         bool                      `json:"wan_allowed"`
	MailboxAvailable   bool                      `json:"mailbox_available"`
	MailboxWANAllowed  bool                      `json:"mailbox_wan_allowed"`
	Generation         uint64                    `json:"generation"`
	ActiveGeneration   uint64                    `json:"active_generation"`
	ConnectionLimit    int                       `json:"connection_limit"`
	Connections        int                       `json:"connections"`
	WANConnections     int                       `json:"wan_connections"`
	Records            policy.RecordSnapshot     `json:"records"`
	Observation        AddressObservation        `json:"observation"`
	Relay              RelaySnapshot             `json:"relay"`
	RelayClient        RelayClientSnapshot       `json:"relay_client"`
	ConnectionUpgrades ConnectionUpgradeSnapshot `json:"connection_upgrades"`
}

// Valid checks the private API's bounded, internally consistent role evidence.
func (s Snapshot) Valid() bool {
	validRoles := func(roles []string) bool {
		if len(roles) > 4 {
			return false
		}
		for i, role := range roles {
			if !SupportedRole(role) || i > 0 && role <= roles[i-1] {
				return false
			}
		}
		return true
	}
	if s.Role != Rendezvous || !validRoles(s.Roles) || !validRoles(s.ActiveRoles) || !s.Relay.Valid() || !s.RelayClient.Valid() || !s.ConnectionUpgrades.Valid() || s.Enabled != (len(s.Roles) > 0) || s.Active != (len(s.ActiveRoles) > 0) {
		return false
	}
	if s.ConnectionLimit != policy.MaxConnections && s.ConnectionLimit != policy.LighthouseConnections || s.Connections < 0 || s.Connections > policy.LighthouseConnections || s.WANConnections < 0 || s.WANConnections > s.Connections {
		return false
	}
	for _, active := range s.ActiveRoles {
		if active == Mailbox && !s.MailboxAvailable {
			return false
		}
		found := false
		for _, wanted := range s.Roles {
			found = found || wanted == active
		}
		if !found {
			return false
		}
	}
	if s.Active {
		return s.Available && s.Enabled && s.Generation > 0 && s.ActiveGeneration == s.Generation && s.ConnectionLimit == policy.LighthouseConnections && s.Records.Available
	}
	return s.ActiveGeneration == 0
}
