// Package resources owns the bundled fonts, theme and mark shared by app screens.
package resources

import (
	"embed"
	"io/fs"
)

//go:embed fonts/* theme.css beam.svg
var bundled embed.FS

// Read returns a bundled resource, never a file from a site's folder.
func Read(name string) ([]byte, error) { return bundled.ReadFile(name) }

// Files returns the read-only bundle for aggregate size and provenance checks.
func Files() fs.FS { return bundled }
