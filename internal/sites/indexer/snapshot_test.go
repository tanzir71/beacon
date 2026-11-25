package indexer

import (
	"testing"

	"github.com/tanzir71/beacon/internal/i18n"
)

func TestSnapshotCloneOwnsAllMutableData(t *testing.T) {
	original := Snapshot{
		Entries:  []Entry{{Slug: "notes", Tags: []string{"tag"}, Databases: []string{"data.db"}, fileNames: []string{"page.html"}}},
		Warnings: []i18n.Notice{{Message: "warning", Copy: i18n.Copy{Key: "notice.rootMissing", Arguments: []string{"folder"}}}}, AppWarnings: map[string][]i18n.Notice{"notes": {{Message: "site warning", Copy: i18n.Copy{Key: "notice.manifestUnknownKey", Arguments: []string{"key"}}}}},
		Databases: map[string]map[string]string{"notes": {"data.db": "/allowed/data.db"}},
	}
	cloned := original.Clone()
	cloned.Entries[0].Slug = "changed"
	cloned.Entries[0].Tags[0] = "changed"
	cloned.Entries[0].Databases[0] = "changed"
	cloned.Entries[0].fileNames[0] = "changed"
	cloned.Warnings[0].Message = "changed"
	cloned.Warnings[0].Copy.Arguments[0] = "changed"
	cloned.AppWarnings["notes"][0].Message = "changed"
	cloned.AppWarnings["notes"][0].Copy.Arguments[0] = "changed"
	cloned.Databases["notes"]["data.db"] = "/outside/data.db"
	if original.Entries[0].Slug != "notes" || original.Entries[0].Tags[0] != "tag" ||
		original.Entries[0].Databases[0] != "data.db" || original.Entries[0].fileNames[0] != "page.html" ||
		original.Warnings[0].Message != "warning" || original.AppWarnings["notes"][0].Message != "site warning" || original.Warnings[0].Copy.Arguments[0] != "folder" || original.AppWarnings["notes"][0].Copy.Arguments[0] != "key" ||
		original.Databases["notes"]["data.db"] != "/allowed/data.db" {
		t.Fatalf("snapshot clone changed its source: %#v", original)
	}
}
