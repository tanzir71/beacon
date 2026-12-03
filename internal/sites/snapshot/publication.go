package snapshot

// Publication is bounded progress for a capture inside a current site grant.
// IDs locate no artifact unless the same private contact/site authority remains.
type Publication struct {
	Job           string `json:"job"`
	State         string `json:"state"`
	ID            string `json:"id,omitempty"`
	ManifestBytes int    `json:"manifest_bytes,omitempty"`
	ContentBytes  int64  `json:"content_bytes,omitempty"`
	Error         string `json:"error,omitempty"`
}
