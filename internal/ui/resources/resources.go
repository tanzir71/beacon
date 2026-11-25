// Package resources owns the bundled fonts, theme and mark shared by app screens.
package resources

import (
	"embed"
	"html/template"
	"io/fs"
	"regexp"
)

//go:embed fonts/* theme.css beam.svg
var bundled embed.FS

//go:embed theme.css
var themeCSS string

var fontFaces = regexp.MustCompile(`(?s)@font-face\s*\{[^}]*\}`)

// InlineThemeCSS shares the bundled palette with standalone pages. Font faces
// are omitted so locked pages need no asset requests or access-policy exception.
func InlineThemeCSS() template.CSS {
	// #nosec G203 -- only the fixed embedded theme enters this trusted CSS value.
	return template.CSS(fontFaces.ReplaceAllString(themeCSS, ""))
}

// Read returns a bundled resource, never a file from a site's folder.
func Read(name string) ([]byte, error) { return bundled.ReadFile(name) }

// Files returns the read-only bundle for aggregate size and provenance checks.
func Files() fs.FS { return bundled }
