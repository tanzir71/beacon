package indexer

import "github.com/tanzir71/beacon/internal/i18n"

// Snapshot is site data published independently of interface rendering.
// Database paths are internal read-only capabilities, never browser-supplied.
type Snapshot struct {
	Entries     []Entry
	Warnings    []i18n.Notice
	AppWarnings map[string][]i18n.Notice
	Databases   map[string]map[string]string
}

// Clone gives a consumer exclusive ownership of every mutable collection.
func (snapshot Snapshot) Clone() Snapshot {
	cloned := Snapshot{
		Entries:     CloneEntries(snapshot.Entries),
		Warnings:    i18n.CloneNotices(snapshot.Warnings),
		AppWarnings: make(map[string][]i18n.Notice, len(snapshot.AppWarnings)),
		Databases:   make(map[string]map[string]string, len(snapshot.Databases)),
	}
	for slug, warnings := range snapshot.AppWarnings {
		cloned.AppWarnings[slug] = i18n.CloneNotices(warnings)
	}
	for slug, paths := range snapshot.Databases {
		cloned.Databases[slug] = make(map[string]string, len(paths))
		for name, path := range paths {
			cloned.Databases[slug][name] = path
		}
	}
	return cloned
}

// CloneEntries gives a consumer its own metadata, including detection arguments.
func CloneEntries(source []Entry) []Entry {
	if source == nil {
		return nil
	}
	cloned := make([]Entry, len(source))
	copy(cloned, source)
	for index := range cloned {
		cloned[index].DetectionCopy = source[index].DetectionCopy.Clone()
		cloned[index].Tags = append([]string(nil), source[index].Tags...)
		cloned[index].Databases = append([]string(nil), source[index].Databases...)
		cloned[index].fileNames = append([]string(nil), source[index].fileNames...)
	}
	return cloned
}
