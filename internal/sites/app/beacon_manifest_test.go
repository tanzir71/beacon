package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBeaconManifestWinsWithoutChangingEitherFile(t *testing.T) {
	for _, scenario := range []struct{ name, beacon, legacy, want string }{
		{"beacon", `{"name":"Beacon site","type":"static"}`, "", "Beacon site"},
		{"legacy", "", `{"name":"Existing site","type":"static"}`, "Existing site"},
		{"both", `{"name":"New settings","type":"static"}`, `{"name":"Old settings","type":"command","command":"unwanted"}`, "New settings"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			root := t.TempDir()
			for name, data := range map[string]string{"beacon.json": scenario.beacon, "dropserve.json": scenario.legacy} {
				if data != "" {
					if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			detected, err := Detect(root)
			if err != nil || detected.Name != scenario.want || detected.Kind != KindStatic {
				t.Fatalf("detection = %#v, %v", detected, err)
			}
			for name, want := range map[string]string{"beacon.json": scenario.beacon, "dropserve.json": scenario.legacy} {
				data, err := os.ReadFile(filepath.Join(root, name)) // #nosec G304 -- test-owned fixed manifest paths.
				if want == "" {
					if !os.IsNotExist(err) {
						t.Errorf("created %s: %v", name, err)
					}
					continue
				}
				if err != nil || string(data) != want {
					t.Errorf("modified %s: %q %v", name, data, err)
				}
			}
		})
	}
}
