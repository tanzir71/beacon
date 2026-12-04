package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const abcHash = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"

type producerFixture struct {
	artifacts, recordPath, output string
	record                        map[string]any
	assets                        []map[string]any
}

func newProducerFixture(t *testing.T) producerFixture {
	t.Helper()
	fixture := producerFixture{artifacts: t.TempDir(), recordPath: filepath.Join(t.TempDir(), "release.json"), output: filepath.Join(t.TempDir(), "releases.json")}
	for _, name := range []string{"beacon-0.1.0-windows-amd64-setup.exe", "beacon_0.1.0_windows_arm64.zip", "beacon_0.1.0_linux_amd64.tar.gz", "beacon_0.1.0_linux_arm64.deb", "beacon_0.1.0_linux_amd64.rpm", "beacon_0.1.0_darwin_arm64.tar.gz"} {
		if err := os.WriteFile(filepath.Join(fixture.artifacts, name), []byte("abc"), 0600); err != nil {
			t.Fatal(err)
		}
		fixture.assets = append(fixture.assets, map[string]any{
			"name": name, "size": 3, "state": "uploaded", "digest": "sha256:" + abcHash,
			"browser_download_url": "https://github.com/tanzir71/beacon/releases/download/v0.1.0/" + name,
		})
	}
	fixture.record = map[string]any{"tag_name": "v0.1.0", "draft": false, "prerelease": true, "published_at": "2026-11-25T12:00:00Z", "html_url": "https://github.com/tanzir71/beacon/releases/tag/v0.1.0", "assets": fixture.assets}
	if err := os.WriteFile(fixture.output, []byte("null\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return fixture
}

func (fixture producerFixture) generate(t *testing.T) error {
	t.Helper()
	data, err := json.Marshal(fixture.record)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fixture.recordPath, data, 0600); err != nil {
		t.Fatal(err)
	}
	return run([]string{"--release", fixture.recordPath, "--artifacts", fixture.artifacts, "--repository", "https://github.com/tanzir71/beacon", "--tag", "v0.1.0", "--output", fixture.output})
}

func TestPreflightVerifiesDraftWithoutProducingMetadata(t *testing.T) {
	for _, tc := range []struct {
		name                                                 string
		badBytes, output, unknownDraft, publishedWithoutDate bool
		draftAlias                                           bool
	}{
		{name: "valid draft"},
		{name: "valid opaque draft alias", draftAlias: true},
		{name: "changed bytes", badBytes: true},
		{name: "output prohibited", output: true},
		{name: "unknown draft", unknownDraft: true},
		{name: "published without date", publishedWithoutDate: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newProducerFixture(t)
			fixture.record["draft"], fixture.record["published_at"] = true, nil
			if tc.draftAlias {
				alias := "untagged-0123456789abcdef0123"
				fixture.record["html_url"] = "https://github.com/tanzir71/beacon/releases/tag/" + alias
				for _, asset := range fixture.assets {
					asset["browser_download_url"] = strings.Replace(asset["browser_download_url"].(string), "/download/v0.1.0/", "/download/"+alias+"/", 1)
				}
			}
			if tc.unknownDraft {
				delete(fixture.record, "draft")
			}
			if tc.publishedWithoutDate {
				fixture.record["draft"] = false
			}
			if tc.badBytes {
				if err := os.WriteFile(filepath.Join(fixture.artifacts, fixture.assets[0]["name"].(string)), []byte("bad"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			data, err := json.Marshal(fixture.record)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(fixture.recordPath, data, 0600); err != nil {
				t.Fatal(err)
			}
			args := []string{"--preflight", "--release", fixture.recordPath, "--artifacts", fixture.artifacts, "--repository", "https://github.com/tanzir71/beacon", "--tag", "v0.1.0"}
			if tc.output {
				args = append(args, "--output", fixture.output)
			}
			err = run(args)
			wantError := tc.badBytes || tc.output || tc.unknownDraft || tc.publishedWithoutDate
			if (err != nil) != wantError {
				t.Fatalf("preflight error = %v, want error %v", err, wantError)
			}
			content, err := os.ReadFile(fixture.output)
			if err != nil || string(content) != "null\n" {
				t.Fatalf("preflight changed metadata: %q %v", content, err)
			}
		})
	}
}

func TestProducerHashesPublishedArtifactsDeterministically(t *testing.T) {
	fixture := newProducerFixture(t)
	if err := fixture.generate(t); err != nil {
		t.Fatal(err)
	}
	first, err := os.ReadFile(fixture.output) // #nosec G304 -- test-owned output file.
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Version, Date string
		Assets        []struct {
			OS, Arch, Kind, URL, SHA256 string
			Size                        int64
		}
	}
	if err := json.Unmarshal(first, &document); err != nil {
		t.Fatal(err)
	}
	if document.Version != "0.1.0" || document.Date != "2026-11-25" || len(document.Assets) != 6 {
		t.Fatalf("metadata = %+v", document)
	}
	for _, asset := range document.Assets {
		if asset.SHA256 != abcHash || asset.Size != 3 || asset.OS == "" || asset.Arch == "" || asset.Kind == "" || !strings.HasPrefix(asset.URL, "https://github.com/tanzir71/beacon/releases/download/v0.1.0/") {
			t.Fatalf("artifact fact was not verified: %+v", asset)
		}
	}
	slices.Reverse(fixture.assets)
	if err := fixture.generate(t); err != nil {
		t.Fatal(err)
	}
	second, err := os.ReadFile(fixture.output) // #nosec G304 -- test-owned output file.
	if err != nil || string(first) != string(second) {
		t.Fatalf("API ordering changed the output: %v", err)
	}
	entries, err := os.ReadDir(filepath.Dir(fixture.output))
	if err != nil || len(entries) != 1 {
		t.Fatalf("producer left temporary metadata: %+v %v", entries, err)
	}
}

func TestProducerRefusesUnprovenReleaseWithoutChangingOutput(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*testing.T, producerFixture)
	}{
		{"draft", func(_ *testing.T, f producerFixture) { f.record["draft"] = true }},
		{"unknown draft state", func(_ *testing.T, f producerFixture) { delete(f.record, "draft") }},
		{"unpublished", func(_ *testing.T, f producerFixture) { f.record["published_at"] = nil }},
		{"wrong tag", func(_ *testing.T, f producerFixture) { f.record["tag_name"] = "v9.0.0" }},
		{"published opaque draft URL", func(_ *testing.T, f producerFixture) {
			f.record["html_url"] = "https://github.com/tanzir71/beacon/releases/tag/untagged-0123456789abcdef0123"
		}},
		{"wrong release repository", func(_ *testing.T, f producerFixture) {
			f.record["html_url"] = "https://github.com/other/project/releases/tag/v0.1.0"
		}},
		{"wrong asset repository", func(_ *testing.T, f producerFixture) {
			f.assets[0]["browser_download_url"] = "https://github.com/other/project/releases/download/v0.1.0/fixture.exe"
		}},
		{"pending upload", func(_ *testing.T, f producerFixture) { f.assets[0]["state"] = "new" }},
		{"wrong size", func(_ *testing.T, f producerFixture) { f.assets[0]["size"] = 4 }},
		{"wrong digest", func(_ *testing.T, f producerFixture) { f.assets[0]["digest"] = "sha256:" + strings.Repeat("0", 64) }},
		{"missing digest", func(_ *testing.T, f producerFixture) { delete(f.assets[0], "digest") }},
		{"duplicate", func(_ *testing.T, f producerFixture) { f.record["assets"] = append(f.assets, f.assets[0]) }},
		{"path traversal", func(_ *testing.T, f producerFixture) { f.assets[0]["name"] = "../beacon-0.1.0-windows-amd64-setup.exe" }},
		{"missing file", func(t *testing.T, f producerFixture) {
			if err := os.Remove(filepath.Join(f.artifacts, f.assets[0]["name"].(string))); err != nil {
				t.Fatal(err)
			}
		}},
		{"changed bytes", func(t *testing.T, f producerFixture) {
			if err := os.WriteFile(filepath.Join(f.artifacts, f.assets[0]["name"].(string)), []byte("bad"), 0600); err != nil {
				t.Fatal(err)
			}
		}},
		{"directory", func(t *testing.T, f producerFixture) {
			file := filepath.Join(f.artifacts, f.assets[0]["name"].(string))
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(file, 0700); err != nil {
				t.Fatal(err)
			}
		}},
		{"symlink", func(t *testing.T, f producerFixture) {
			file := filepath.Join(f.artifacts, f.assets[0]["name"].(string))
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
			outside := filepath.Join(t.TempDir(), "outside.exe")
			if err := os.WriteFile(outside, []byte("abc"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, file); err != nil {
				t.Skipf("symlink is unavailable: %v", err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newProducerFixture(t)
			tc.mutate(t, fixture)
			if err := fixture.generate(t); err == nil {
				t.Fatal("unproven release was advertised")
			}
			content, err := os.ReadFile(fixture.output) // #nosec G304 -- test-owned output file.
			if err != nil || string(content) != "null\n" {
				t.Fatalf("failed generation changed the existing metadata: %q %v", content, err)
			}
		})
	}
}

func TestProducerUsesPublishedUTCDate(t *testing.T) {
	fixture := newProducerFixture(t)
	fixture.record["published_at"] = "2026-11-25T01:30:00+06:00"
	if err := fixture.generate(t); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(fixture.output) // #nosec G304 -- test-owned output file.
	if err != nil || !strings.Contains(string(content), `"date": "2026-11-24"`) {
		t.Fatalf("date was inferred from the local calendar: %s %v", content, err)
	}
}

func TestProducerRefusesOutputOverInputs(t *testing.T) {
	fixture := newProducerFixture(t)
	for _, output := range []string{fixture.recordPath, filepath.Join(fixture.artifacts, "releases.json")} {
		candidate := fixture
		candidate.output = output
		if err := candidate.generate(t); err == nil {
			t.Fatalf("producer would replace its input at %s", output)
		}
	}
}

func TestProducerBoundsAndRejectsTrailingReleaseRecords(t *testing.T) {
	fixture := newProducerFixture(t)
	data, err := json.Marshal(fixture.record)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{string(data) + " {}", strings.Repeat(" ", maximumRecordBytes+1)} {
		if err := os.WriteFile(fixture.recordPath, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if err := run([]string{"--release", fixture.recordPath, "--artifacts", fixture.artifacts, "--repository", "https://github.com/tanzir71/beacon", "--tag", "v0.1.0", "--output", fixture.output}); err == nil {
			t.Fatal("ambiguous or oversized record was accepted")
		}
		content, err := os.ReadFile(fixture.output) // #nosec G304 -- test-owned output file.
		if err != nil || string(content) != "null\n" {
			t.Fatalf("bad record replaced output: %q %v", content, err)
		}
	}
}

func TestProducerAllowsOutputOnSeparateVolume(t *testing.T) {
	fixture := newProducerFixture(t)
	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if strings.EqualFold(filepath.VolumeName(workingDirectory), filepath.VolumeName(fixture.artifacts)) {
		t.Skip("this checkout and temporary directory use the same volume")
	}
	if err := os.WriteFile(fixture.recordPath, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	// This checks confinement only; it never writes into the checkout.
	if err := separateOutput(fixture.artifacts, fixture.recordPath, filepath.Join(workingDirectory, "never-written.json")); err != nil {
		t.Fatalf("a separate output volume is safe: %v", err)
	}
}
