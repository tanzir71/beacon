package snapshot

type KeepJob struct {
	ID       string `json:"id"`
	Peer     string `json:"peer"`
	Slug     string `json:"slug"`
	Provider string `json:"provider,omitempty"`
	Scope    string `json:"scope,omitempty"`
	Listing  string `json:"listing,omitempty"`
	State    string `json:"state"`
	Phase    string `json:"phase"`
	CopyID   string `json:"copy_id,omitempty"`
	Done     int64  `json:"done"`
	Total    int64  `json:"total"`
}

type KeptState struct {
	Available bool          `json:"available"`
	Sites     []SavedSite   `json:"sites"`
	Pending   []PendingSite `json:"pending"`
	Job       *KeepJob      `json:"job,omitempty"`
}
