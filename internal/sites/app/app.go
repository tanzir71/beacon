// Package app defines the immutable description of a discovered Beacon app.
package app

import "github.com/tanzir71/beacon/internal/i18n"

// Kind identifies how an app is served.
type Kind string

const (
	// KindStatic serves files directly from the app path.
	KindStatic Kind = "static"
	// KindCommand runs a supervised loopback HTTP process.
	KindCommand Kind = "command"
	// KindPHP serves PHP scripts through an optional FastCGI runtime pack.
	KindPHP Kind = "php"
)

// App is the read-only result of scanning one app folder or loose HTML file.
type App struct {
	Slug             string
	Name             string
	Description      string
	Icon             string
	Tags             []string
	Path             string
	Kind             Kind
	Index            string
	SPA              bool
	LooseFile        bool
	DirectoryListing bool
	FileCount        int64
	Command          []string
	Runtime          string
	Detection        string
	DetectionCopy    i18n.Copy `json:"-"`
	HealthPath       string
	PortEnv          string
	Environment      map[string]string
	BaseHref         string
	Autostart        bool
	Visibility       string
	Pinned           bool
	Hidden           bool
	Status           string
	Port             int
	PrefersOwnPort   bool
	Databases        []string
}

// DetectionNotice retains owned explanation bindings through reports/indexing.
func (application App) DetectionNotice() i18n.Notice {
	return i18n.Notice{Message: application.Detection, Copy: application.DetectionCopy.Clone()}
}
