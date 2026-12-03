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
