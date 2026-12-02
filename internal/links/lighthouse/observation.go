package lighthouse

// AddressObservation is current local address evidence, not geographic reach,
// a delivery receipt or proof that an arbitrary remote network can connect.
// Reading this snapshot performs no network or store work.
type AddressObservation struct {
	Available       bool   `json:"available"`
	State           string `json:"state"`
	ObservedAddress string `json:"observed_address,omitempty"`
	ObservedAt      int64  `json:"observed_at,omitempty"`
	Address         string `json:"address,omitempty"`
	Observer        string `json:"observer,omitempty"`
	CheckedAt       int64  `json:"checked_at,omitempty"`
	ValidUntil      int64  `json:"valid_until,omitempty"`
}
