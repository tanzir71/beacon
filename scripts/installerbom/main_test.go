package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/scripts/internal/releasebom"
)

func TestInstallerBOMRejectsWrapperOnlyAndBindsPayloadBytesSmoke(t *testing.T) {
	stage := `D:\owned\temporary\inputs`
	header := map[string]any{"spdxVersion": "SPDX-2.3", "SPDXID": "SPDXRef-DOCUMENT", "dataLicense": "CC0-1.0", "name": "beacon-installer", "packages": []any{map[string]any{"SPDXID": "SPDXRef-Wrapper", "name": "Beacon", "filesAnalyzed": false}}}
	wrapper, _ := json.Marshal(header)
	inputs := map[string]releasebom.Digests{"beacon.exe": {SHA1: strings.Repeat("1", 40), SHA256: strings.Repeat("2", 64)}, "LICENSE": {SHA1: strings.Repeat("3", 40), SHA256: strings.Repeat("4", 64)}}
	modules := []string{"fiatjaf.com/nostr", "github.com/libp2p/go-libp2p"}
	if _, err := releasebom.PrepareDocument(wrapper, stage, inputs, modules); err == nil {
		t.Fatal("wrapper-only SPDX claimed installer module coverage")
	}
	header["packages"] = append(header["packages"].([]any), map[string]any{"SPDXID": "SPDXRef-Nostr", "name": modules[0]}, map[string]any{"SPDXID": "SPDXRef-Links", "name": modules[1]})
	header["files"] = []any{
		map[string]any{"SPDXID": "SPDXRef-Directory", "fileName": "", "checksums": []any{map[string]any{"algorithm": "SHA1", "checksumValue": strings.Repeat("0", 40)}}},
		map[string]any{"SPDXID": "SPDXRef-Binary", "fileName": stage + `\beacon.exe`, "checksums": []any{map[string]any{"algorithm": "SHA1", "checksumValue": strings.Repeat("0", 40)}}},
	}
	header["relationships"] = []any{map[string]any{"spdxElementId": "SPDXRef-Wrapper", "relationshipType": "CONTAINS", "relatedSpdxElement": "SPDXRef-Directory"}, map[string]any{"spdxElementId": "SPDXRef-Wrapper", "relationshipType": "CONTAINS", "relatedSpdxElement": "SPDXRef-Binary"}}
	raw, _ := json.Marshal(header)
	wire, err := releasebom.PrepareDocument(raw, stage, inputs, modules)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(wire), "temporary") || strings.Contains(string(wire), strings.Repeat("0", 40)) {
		t.Fatal("private stage path or placeholder digest survived")
	}
	var document struct {
		Files []struct {
			ID        string `json:"SPDXID"`
			Name      string `json:"fileName"`
			Checksums []struct {
				Algorithm string `json:"algorithm"`
				Value     string `json:"checksumValue"`
			} `json:"checksums"`
		} `json:"files"`
		Relationships []struct {
			Target string `json:"relatedSpdxElement"`
		} `json:"relationships"`
	}
	if err := json.Unmarshal(wire, &document); err != nil {
		t.Fatal(err)
	}
	if len(document.Files) != 2 || len(document.Relationships) != 1 || document.Relationships[0].Target != "SPDXRef-Binary" {
		t.Fatal("input/relationship inventory is inconsistent")
	}
	for _, file := range document.Files {
		expected, ok := inputs[strings.TrimPrefix(file.Name, "./")]
		if !ok || len(file.Checksums) != 2 || file.Checksums[0].Algorithm != "SHA1" || file.Checksums[0].Value != expected.SHA1 || file.Checksums[1].Algorithm != "SHA256" || file.Checksums[1].Value != expected.SHA256 {
			t.Fatal("SPDX digests do not bind known input bytes")
		}
	}
	header["files"] = []any{map[string]any{"SPDXID": "SPDXRef-Foreign", "fileName": "unselected.exe"}}
	foreign, _ := json.Marshal(header)
	if _, err := releasebom.PrepareDocument(foreign, stage, inputs, modules); err == nil {
		t.Fatal("unexpected executable entered installer SBOM")
	}
}
