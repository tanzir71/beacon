package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"text/template"
)

func TestSnapshotVersionUsesPlanAndKeepsLocalDefault(t *testing.T) {
	config, err := os.ReadFile("../.goreleaser.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var source string
	for _, line := range strings.Split(string(config), "\n") {
		if strings.HasPrefix(line, "  version_template: '") {
			source = strings.TrimSuffix(strings.TrimPrefix(line, "  version_template: '"), "'")
		}
	}
	if source == "" {
		t.Fatal("missing snapshot version template")
	}
	parsed, err := template.New("version").Option("missingkey=error").Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		environment map[string]string
		want        string
	}{{map[string]string{}, "0.0.0-next"}, {map[string]string{"BEACON_RELEASE_VERSION": "0.1.0-b0"}, "0.1.0-b0"}} {
		var result bytes.Buffer
		if err := parsed.Execute(&result, map[string]any{"Env": tc.environment}); err != nil || result.String() != tc.want {
			t.Fatalf("snapshot version = %q, %v; want %q", result.String(), err, tc.want)
		}
	}
}

func TestGoReleaserProducesLinuxPackagesAndSBOMs(t *testing.T) {
	t.Parallel()
	config, err := os.ReadFile("../.goreleaser.yaml") // #nosec G304 -- fixed checked-in release config.
	if err != nil {
		t.Fatalf("read GoReleaser config: %v", err)
	}
	text := string(config)
	for _, marker := range []string{
		"nfpms:",
		"formats:\n      - deb\n      - rpm",
		"sboms:",
		"artifacts: archive",
		"artifacts: package",
	} {
		if !strings.Contains(text, marker) {
			t.Errorf("GoReleaser config is missing %q", marker)
		}
	}
}

func TestReleaseWorkflowSignsEveryArtifactKeylessly(t *testing.T) {
	t.Parallel()
	workflow, err := os.ReadFile("../.github/workflows/release.yml") // #nosec G304 -- fixed checked-in workflow.
	if err != nil {
		t.Fatalf("read release workflow: %v", err)
	}
	text := string(workflow)
	for _, marker := range []string{
		"cosign-installer",
		"cosign sign-blob",
		"--yes",
		"*.sbom.json",
		"*.deb",
		"*.rpm",
		"@($installer.FullName, $sbom)",
		"Get-FileHash -LiteralPath $artifact",
		"checksums.txt.sigstore.json",
	} {
		if !strings.Contains(text, marker) {
			t.Errorf("release workflow is missing %q", marker)
		}
	}
}

func TestWindowsWorkflowFinalizesArchivesBeforeInstallerAndUpload(t *testing.T) {
	data, err := os.ReadFile("../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	workflow := string(data)
	for _, pair := range [][2]string{{"go run ./scripts/releasewindows", "Compile installer"}, {"dist/windows/bin", "Generate installer SBOM"}, {"dist/windows/*.zip", "Upload signed Windows artifacts"}} {
		a, b := strings.Index(workflow, pair[0]), strings.Index(workflow, pair[1])
		if a < 0 || b < 0 || a >= b {
			t.Fatalf("missing or unordered Windows finalization %v", pair)
		}
	}
	if strings.Contains(workflow, "go run ./scripts/gate.go build") {
		t.Fatal("installer independently rebuilds binaries instead of consuming signed archive bytes")
	}
}

func TestReleaseWorkflowGuardsUploadsAndPublishesOnlyAfterWindows(t *testing.T) {
	data, err := os.ReadFile("../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	workflow := string(data)
	start, end := strings.Index(workflow, "  archives:\n"), strings.Index(workflow, "  windows-installer:\n")
	if start < 0 || end < start {
		t.Fatal("missing archive job")
	}
	archives := workflow[start:end]
	if !strings.Contains(archives, "args: release --skip=publish --clean") || strings.Contains(archives, "gh release create") || strings.Count(archives, "go run ./scripts/releasedraft") != 3 {
		t.Fatal("archive publishing bypasses the draft guard")
	}
	start = strings.Index(workflow, "  publish:\n")
	if start < end {
		t.Fatal("missing final publication job")
	}
	publication := workflow[start:]
	for _, marker := range []string{"needs: [windows-installer, plan-and-check]", "contents: write", "pages: write", "go build -o \"$RUNNER_TEMP/beacon-release-tools/releases\" ./scripts/releases", "go run ./scripts/releasepublish --metadata-tool"} {
		if !strings.Contains(publication, marker) {
			t.Fatalf("publication job missing %q", marker)
		}
	}
}

func TestWindowsUninstallerRemovesOnlyBeaconOwnedData(t *testing.T) {
	t.Parallel()
	installer, err := os.ReadFile("../packaging/windows/beacon.iss") // #nosec G304 -- fixed checked-in installer definition.
	if err != nil {
		t.Fatalf("read Windows installer definition: %v", err)
	}
	text := string(installer)
	if strings.Contains(strings.ToLower(text), "taskkill") || strings.Contains(strings.ToLower(text), "/im beacon") {
		t.Error("Windows uninstall must not stop processes by an unscoped image name")
	}
	if !strings.Contains(text, `Filename: "{app}\beacon-cli.exe"; Parameters: "_stop-installation"`) {
		t.Error("Windows uninstall is missing its installation-scoped stop helper")
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "advfirewall firewall delete rule") && !strings.Contains(line, `program=""{app}\beacon.exe""`) {
			t.Error("Windows installer may delete another installation's firewall rule", line)
		}
	}
	for _, marker := range []string{
		"[UninstallDelete]",
		`Type: filesandordirs; Name: "{localappdata}\Beacon"`,
		`Type: filesandordirs; Name: "{userappdata}\Beacon"`,
	} {
		if !strings.Contains(text, marker) {
			t.Errorf("Windows uninstaller is missing %q", marker)
		}
	}
	uninstallDelete := text
	if index := strings.Index(text, "[UninstallDelete]"); index >= 0 {
		uninstallDelete = text[index:]
	}
	for _, line := range strings.Split(uninstallDelete, "\n") {
		entry := strings.TrimSpace(line)
		if !strings.HasPrefix(entry, "Type:") {
			continue
		}
		for _, forbidden := range []string{"{userprofile}", `\Apps`} {
			if strings.Contains(entry, forbidden) {
				t.Errorf("Windows uninstaller may delete user-owned app data via %q in %q", forbidden, entry)
			}
		}
	}

	smoke, err := os.ReadFile("release/m10-installer.ps1") // #nosec G304 -- fixed checked-in installer smoke.
	if err != nil {
		t.Fatalf("read Windows installer smoke: %v", err)
	}
	smokeText := string(smoke)
	for _, marker := range []string{
		"ownedLocalDataDirectory",
		"ownedRoamingDataDirectory",
		"installer smoke requires a clean runner",
		"uninstaller left Beacon-owned data",
		"uninstaller removed the user's Apps folder or its contents",
	} {
		if !strings.Contains(smokeText, marker) {
			t.Errorf("Windows installer smoke is missing %q", marker)
		}
	}
}
