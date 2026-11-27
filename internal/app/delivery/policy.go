// Package delivery defines shared message limits and allowed path families.
package delivery

// Policy is independent of path availability or evidence of an arrival.
type Policy struct {
	Mode        string `json:"mode"`
	Cautious    bool   `json:"cautious"`
	MailboxOnly bool   `json:"mailbox_only"`
	// InternetPaused is a temporary restrictive overlay, never a saved mode.
	InternetPaused bool `json:"internet_paused"`
}

// Valid rejects unknown modes and inconsistent cautious settings.
func (policy Policy) Valid() bool {
	known := policy.Mode == "automatic" || policy.Mode == "internet" || policy.Mode == "beacon"
	return known && (!policy.Cautious || policy.Mode == "beacon" && policy.MailboxOnly)
}

// Allows selects a family and delivery kind; it never asserts that it exists.
func (policy Policy) Allows(family string, mailbox bool) bool {
	if family == "internet" && policy.InternetPaused {
		return false
	}
	if !policy.Valid() || policy.MailboxOnly && !mailbox || policy.Cautious && (family != "beacon" || !mailbox) {
		return false
	}
	if family != "internet" && family != "beacon" {
		return false
	}
	return policy.Mode == "automatic" || policy.Mode == family
}
