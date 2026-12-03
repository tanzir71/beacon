package snapshot

import "github.com/tanzir71/beacon/internal/links/peerhttp"

type KeepJob struct {
	ID        string `json:"id"`
	Peer      string `json:"peer"`
	Slug      string `json:"slug"`
	Provider  string `json:"provider,omitempty"`
	Scope     string `json:"scope,omitempty"`
	Listing   string `json:"listing,omitempty"`
	Automatic bool   `json:"automatic,omitempty"`
	State     string `json:"state"`
	Phase     string `json:"phase"`
	CopyID    string `json:"copy_id,omitempty"`
	Done      int64  `json:"done"`
	Total     int64  `json:"total"`
}

// OpenResult advertises a browser origin only after it is live or locally
// verified. A pending fallback has a job ID and no speculative gateway URL.
type OpenResult struct {
	Site *peerhttp.RemoteSite
	Job  *KeepJob
}

type KeptState struct {
	Available bool          `json:"available"`
	Sites     []SavedSite   `json:"sites"`
	Pending   []PendingSite `json:"pending"`
	Job       *KeepJob      `json:"job,omitempty"`
}
