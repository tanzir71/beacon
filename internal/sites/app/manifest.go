package app

import "strings"

const (
	manifestName       = "beacon.json"
	legacyManifestName = "dropserve.json"
)

// IsManifestFile identifies a root site control file, not searchable content.
// The legacy name is accepted only as an unchanged compatibility input.
func IsManifestFile(name string) bool {
	return name == manifestName || name == legacyManifestName
}

// IsManifestFileFold excludes every case alias from exported site content.
// Source lookup itself still uses the exact on-disk compatibility filenames.
func IsManifestFileFold(name string) bool {
	return strings.EqualFold(name, manifestName) || strings.EqualFold(name, legacyManifestName)
}
