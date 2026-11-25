package app

const (
	manifestName       = "beacon.json"
	legacyManifestName = "dropserve.json"
)

// IsManifestFile identifies a root site control file, not searchable content.
// The legacy name is accepted only as an unchanged compatibility input.
func IsManifestFile(name string) bool {
	return name == manifestName || name == legacyManifestName
}
