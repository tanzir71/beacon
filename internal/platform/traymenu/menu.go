// Package traymenu defines Beacon's optional system-tray presentation.
package traymenu

import (
	"strings"

	"github.com/tanzir71/beacon/internal/i18n"
)

// State is an application state, not evidence of network reach.
type State uint8

const (
	// Running means the application is running.
	Running State = iota
	// Warning means a local service or integration needs attention.
	Warning
	// Sharing means a public sharing path is active.
	Sharing
	// Paused means the application was intentionally stopped.
	Paused
)

// CurrentState gives a stopped application priority over its last sharing fact.
func CurrentState(running, publicSharing bool) State {
	if !running {
		return Paused
	}
	if publicSharing {
		return Sharing
	}
	return Running
}

func locale(languages []string) string {
	if len(languages) != 0 {
		return languages[0]
	}
	return "en"
}

// Labels returns the actionable menu items in display order.
func Labels(languages ...string) []string {
	result := make([]string, 0, 7)
	for _, key := range []string{"open", "folder", "copy", "pause", "autostart", "doctor", "quit"} {
		result = append(result, i18n.Text(locale(languages), "tray."+key))
	}
	return result
}

// Tooltip pairs the icon's state shape with words in the selected language.
func Tooltip(language string, state State) string {
	key := "running"
	switch state {
	case Warning:
		key = "warning"
	case Sharing:
		key = "sharing"
	case Paused:
		key = "paused"
	}
	return i18n.Text(language, "tray."+key)
}

// UpdateLabel returns the conditional release-link label, preserving version data.
func UpdateLabel(version string, languages ...string) string {
	version = strings.TrimSpace(version)
	if version == "" {
		return i18n.Text(locale(languages), "tray.latestRelease")
	}
	return i18n.Text(locale(languages), "tray.versionRelease", version)
}
