package peerhttp

// Site is deliberately independent of local scanner/index data. Private paths,
// command lines, environment variables and contact petnames never travel here.
type Site struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	Type string `json:"type"`
}

type Catalog struct {
	Sites []Site `json:"sites"`
	Next  string `json:"next,omitempty"`
}

const CatalogPage = 32

// RemoteSite is a local gateway and locally observed evidence. Catalog metadata
// alone creates no URL or live claim. These facts never travel over the peer wire.
type RemoteSite struct {
	Peer string `json:"peer"`
	Site
	GatewayURL  string `json:"gateway_url"`
	LauncherURL string `json:"launcher_url"`
	ObservedAt  int64  `json:"observed_at,omitempty"`
	ExpiresAt   int64  `json:"expires_at,omitempty"`
	Live        bool   `json:"live"`
	Saved       bool   `json:"saved"`
	SavedID     string `json:"saved_id,omitempty"`
	SavedAt     int64  `json:"saved_at,omitempty"`
	Scope       string `json:"scope,omitempty"`
	Listing     string `json:"listing,omitempty"`
}
