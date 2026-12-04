package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

type windowsFixture struct {
	input, output string
	mode          string
	calls         []string
}

func fixtureHash(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }

func fixtureZip(t *testing.T, path, prefix, bad string) {
	t.Helper()
	file, err := os.Create(path) // #nosec G304 -- fixture-owned archive path.
	if err != nil {
		t.Fatal(err)
	}
	archive := zip.NewWriter(file)
	for _, base := range []string{"beacon.exe", "beacon-cli.exe", "LICENSE", "README.md"} {
		name := prefix + "/" + base
		if bad == "traversal" && base == "beacon.exe" {
			name = "../beacon.exe"
		}
		if bad == "missing wrapper" && base == "beacon.exe" {
			name = "beacon.exe"
		}
		if bad == "unexpected executable" && base == "LICENSE" {
			name = prefix + "/extra.exe"
		}
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetMode(0644)
		if bad == "symlink" && base == "beacon.exe" {
			header.SetMode(os.ModeSymlink | 0777)
		}
		entry, err := archive.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(entry, "unsigned "+base); err != nil {
			t.Fatal(err)
		}
		if bad == "duplicate" && base == "beacon.exe" {
			entry, err := archive.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(entry, "duplicate"); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := errors.Join(archive.Close(), file.Close()); err != nil {
		t.Fatal(err)
	}
}

func newWindowsFixture(t *testing.T, mode string) *windowsFixture {
	t.Helper()
	f := &windowsFixture{input: t.TempDir(), output: filepath.Join(t.TempDir(), "final"), mode: mode}
	var checksums []string
	for _, arch := range []string{"amd64", "arm64"} {
		name := "beacon_0.1.0-b0_windows_" + arch + ".zip"
		fixtureZip(t, filepath.Join(f.input, name), strings.TrimSuffix(name, ".zip"), mode)
		if err := os.WriteFile(filepath.Join(f.input, name+".sbom.json"), []byte("old sbom"), 0600); err != nil {
			t.Fatal(err)
		}
		for _, base := range []string{name, name + ".sbom.json"} {
			data, err := os.ReadFile(filepath.Join(f.input, base)) // #nosec G304 -- fixed fixture archive/SBOM basenames.
			if err != nil {
				t.Fatal(err)
			}
			checksums = append(checksums, fixtureHash(data)+"  "+base)
		}
	}
	if err := os.WriteFile(filepath.Join(f.input, "beacon_0.1.0-b0_linux_amd64.tar.gz"), []byte("unchanged Linux archive"), 0600); err != nil {
		t.Fatal(err)
	}
	checksums = append(checksums, fixtureHash([]byte("unchanged Linux archive"))+"  beacon_0.1.0-b0_linux_amd64.tar.gz")
	if mode == "duplicate checksum" {
		checksums = append(checksums, checksums[0])
	}
	if mode == "path checksum" {
		checksums = append(checksums, fixtureHash(nil)+"  ../escape")
	}
	if mode == "missing checksum" {
		checksums = checksums[1:]
	}
	if mode == "bad checksum" {
		checksums[0] = strings.Repeat("0", 64) + checksums[0][64:]
	}
	if err := os.WriteFile(filepath.Join(f.input, "checksums.txt"), []byte(strings.Join(checksums, "\n")+"\n"), 0600); err != nil { // #nosec G703 -- test-owned directory; tainted checksum content is intentionally a negative fixture.
		t.Fatal(err)
	}
	return f
}

func (f *windowsFixture) command(_ context.Context, name string, args ...string) error {
	f.calls = append(f.calls, name)
	switch name {
	case "pwsh":
		if f.mode == "signer failure" {
			return errors.New("fixture signer failed")
		}
		var paths []string
		if err := json.Unmarshal(mustFixtureRead(args[len(args)-1]), &paths); err != nil {
			return err
		}
		if len(paths) != 4 {
			return errors.New("expected both EXEs for both architectures")
		}
		for _, path := range paths {
			if !strings.HasSuffix(path, ".exe") {
				return errors.New("unexpected signing input")
			}
			if err := os.WriteFile(path, append(mustFixtureRead(path), []byte(" fixture signature")...), 0600); err != nil {
				return err
			}
		}
		if f.mode == "changed readme" {
			return os.WriteFile(filepath.Join(filepath.Dir(paths[0]), "README.md"), []byte("changed"), 0600)
		}
		return nil
	case "beacon-artifactbom":
		if len(args) != 8 || args[0] != "--artifact" || args[2] != "--output" || args[4] != "--version" || args[5] != "0.1.0-b0" || args[6] != "--syft" || args[7] != "syft" {
			return errors.New("unexpected exact-payload producer arguments")
		}
		if f.mode == "sbom failure" {
			return errors.New("fixture syft failed")
		}
		output := args[3]
		data, err := json.Marshal(map[string]string{"spdxVersion": "SPDX-2.3", "SPDXID": "SPDXRef-DOCUMENT", "dataLicense": "CC0-1.0", "fixtureArchiveSHA256": fixtureHash(mustFixtureRead(args[1]))})
		if err != nil {
			return err
		}
		if f.mode == "invalid sbom" {
			data = []byte("null")
		}
		return os.WriteFile(output, data, 0600)
	}
	return fmt.Errorf("unexpected tool %s", name)
}

func mustFixtureRead(path string) []byte {
	data, err := os.ReadFile(path) // #nosec G304 -- fixture/staging paths owned by each test.
	if err != nil {
		panic(err)
	}
	return data
}

func (f *windowsFixture) finalize() error {
	return finalize(context.Background(), f.input, f.output, "0.1.0-b0", "fixture-sign.ps1", "fixture.pfx", "syft", f.command)
}

func TestWindowsFinalizationUsesSignedBytesEverywhere(t *testing.T) {
	f := newWindowsFixture(t, "")
	before := fixtureHash(mustFixtureRead(filepath.Join(f.input, "checksums.txt")))
	if err := f.finalize(); err != nil {
		t.Fatal(err)
	}
	if strings.Join(f.calls, ",") != "pwsh,beacon-artifactbom,beacon-artifactbom" {
		t.Fatalf("tool order: %v", f.calls)
	}
	for _, arch := range []string{"amd64", "arm64"} {
		base := "beacon_0.1.0-b0_windows_" + arch + ".zip"
		reader, err := zip.OpenReader(filepath.Join(f.output, base))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range reader.File {
			stream, err := file.Open()
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(stream)
			if err := errors.Join(err, stream.Close()); err != nil {
				t.Fatal(err)
			}
			name := filepath.Base(file.Name)
			want := "unsigned " + name
			if strings.HasSuffix(name, ".exe") {
				want += " fixture signature"
			}
			if string(body) != want {
				t.Fatalf("repacked %s = %q", file.Name, body)
			}
			if arch == "amd64" && strings.HasSuffix(name, ".exe") && string(mustFixtureRead(filepath.Join(f.output, "bin", name))) != want {
				t.Fatal("installer source differs from signed ZIP")
			}
		}
		if err := reader.Close(); err != nil {
			t.Fatal(err)
		}
		var sbom map[string]string
		if err := json.Unmarshal(mustFixtureRead(filepath.Join(f.output, base+".sbom.json")), &sbom); err != nil {
			t.Fatal(err)
		}
		if sbom["fixtureArchiveSHA256"] != fixtureHash(mustFixtureRead(filepath.Join(f.output, base))) {
			t.Fatal("SBOM describes unsigned ZIP")
		}
	}
	lines := strings.Split(strings.TrimSpace(string(mustFixtureRead(filepath.Join(f.output, "checksums.txt")))), "\n")
	if len(lines) != 5 || !sort.StringsAreSorted(checksumNames(lines)) {
		t.Fatalf("final checksums: %v", lines)
	}
	for _, line := range lines {
		path := filepath.Join(f.output, line[66:])
		if strings.Contains(line, "linux") {
			path = filepath.Join(f.input, line[66:])
		}
		if fixtureHash(mustFixtureRead(path)) != line[:64] {
			t.Fatal("final checksum has stale bytes")
		}
	}
	if fixtureHash(mustFixtureRead(filepath.Join(f.input, "checksums.txt"))) != before {
		t.Fatal("finalization changed source assets")
	}
	if err := f.finalize(); err == nil {
		t.Fatal("existing finalized output replaced")
	}
}

func checksumNames(lines []string) []string {
	names := make([]string, len(lines))
	for i, line := range lines {
		names[i] = line[66:]
	}
	return names
}

func TestWindowsFinalizationFailsBeforeReplacingOutput(t *testing.T) {
	for _, mode := range []string{"traversal", "missing wrapper", "unexpected executable", "symlink", "duplicate", "duplicate checksum", "path checksum", "missing checksum", "bad checksum", "signer failure", "changed readme", "sbom failure", "invalid sbom"} {
		t.Run(mode, func(t *testing.T) {
			f := newWindowsFixture(t, mode)
			if err := f.finalize(); err == nil {
				t.Fatal("invalid finalization succeeded")
			}
			if _, err := os.Stat(f.output); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("failure created output: %v", err)
			}
			entries, err := os.ReadDir(filepath.Dir(f.output))
			if err != nil || len(entries) != 0 {
				t.Fatalf("staging directory leaked: %v %v", entries, err)
			}
		})
	}
}

func TestSigningManifestRejectsUnsafeInputsBeforeCertificateAccess(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("native PowerShell signing interface")
	}
	file := filepath.Join(t.TempDir(), "fixture.exe")
	if err := os.WriteFile(file, []byte("fixture validation only"), 0600); err != nil {
		t.Fatal(err)
	}
	valid, err := json.Marshal([]string{file})
	if err != nil {
		t.Fatal(err)
	}
	duplicate, err := json.Marshal([]string{file, file})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, document, want string }{{"not array", `"file.exe"`, "manifest must be a JSON array"}, {"empty array", `[]`, "requires 1 to 32 files"}, {"relative path", `["relative.exe"]`, "absolute .exe paths"}} {
		t.Run(tc.name, func(t *testing.T) {
			manifest := filepath.Join(t.TempDir(), "files.json")
			if err := os.WriteFile(manifest, []byte(tc.document), 0600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(context.Background(), "pwsh", "-NoProfile", "-NonInteractive", "-File", "../release/sign-windows.ps1", "-Pfx", "never-opened.pfx", "-FilesManifest", manifest) // #nosec G204 -- fixed signing script and test-owned file; rejects before any certificate or trust access.
			cmd.Env = append(os.Environ(), "SIGNING_PASSWORD=fixture")
			data, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(data), tc.want) {
				t.Fatalf("manifest rejection: %s %v; want %q", data, err, tc.want)
			}
		})
	}
	for _, tc := range []struct{ document, want string }{{string(valid), "never-opened.pfx"}, {string(duplicate), "distinct regular .exe files"}} {
		manifest := filepath.Join(t.TempDir(), "files.json")
		if err := os.WriteFile(manifest, []byte(tc.document), 0600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(context.Background(), "pwsh", "-NoProfile", "-NonInteractive", "-File", "../release/sign-windows.ps1", "-Pfx", "never-opened.pfx", "-FilesManifest", manifest) // #nosec G204 -- validation-only fixture, certificate path does not exist; no import or trust access.
		cmd.Env = append(os.Environ(), "SIGNING_PASSWORD=fixture")
		data, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(data), tc.want) {
			t.Fatalf("manifest validation: %s %v; want %q", data, err, tc.want)
		}
	}
}

// The workflow merge/upload tests replace only the external producer. The
// producer's real module/file checks have separate SDK/actual-artifact smokes.
const installerProducerFixture = `
$env:BEACON_RELEASE_VERSION='0.1.0'
function go {
  if ($args.Count -ne 12 -or $args[0] -ne 'run' -or $args[1] -ne './scripts/installerbom' -or $args[2] -ne '--installer' -or $args[4] -ne '--payload' -or $args[5] -ne './dist/windows/bin' -or $args[6] -ne '--output' -or $args[8] -ne '--version' -or $args[9] -ne '0.1.0' -or $args[10] -ne '--syft' -or $args[11] -ne 'SyftFixture') { throw 'unexpected installer producer invocation' }
  SyftFixture $args[3] '--output' ('spdx-json='+$args[7])
}
`

func TestWorkflowChecksumMergeReplacesInstallerRowsOnRerun(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("native PowerShell checksum workflow")
	}
	body := installerProducerFixture + strings.ReplaceAll(workflowScript(t, "Generate installer SBOM and finalize release checksums"), "${{ steps.syft-installer.outputs.cmd }}", "SyftFixture")
	working := t.TempDir()
	windows := filepath.Join(working, "dist", "windows")
	installer := filepath.Join(working, "dist", "installer")
	for _, dir := range []string{windows, installer} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	name := "beacon-0.1.0-windows-amd64-setup.exe"
	if err := os.WriteFile(filepath.Join(installer, name), []byte("new signed installer fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	archiveName := "beacon_0.1.0_windows_amd64.zip"
	unchangedHash := fixtureHash([]byte("signed archive fixture"))
	input := unchangedHash + "  " + archiveName + "\n" + strings.Repeat("0", 64) + "  " + name + "\n" + strings.Repeat("0", 64) + "  " + name + ".sbom.json\n"
	if err := os.WriteFile(filepath.Join(windows, "checksums.txt"), []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	prelude := `$ErrorActionPreference='Stop'
function SyftFixture {
  param($Artifact,$Flag,$OutputSpec)
  [System.IO.File]::WriteAllText($OutputSpec.Substring(10), '{"spdxVersion":"SPDX-2.3","SPDXID":"SPDXRef-DOCUMENT","dataLicense":"CC0-1.0"}')
  $global:LASTEXITCODE=0
}

`
	script := filepath.Join(t.TempDir(), "workflow.ps1")
	if err := os.WriteFile(script, []byte(prelude+body), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(context.Background(), "pwsh", "-NoProfile", "-NonInteractive", "-File", script) // #nosec G204 -- actual checksum workflow with fake Syft, owned files and no network/signing commands.
	cmd.Dir = working
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("workflow checksum merge: %s %v", output, err)
	}
	result := strings.Split(strings.TrimSpace(string(mustFixtureRead(filepath.Join(installer, "checksums.txt")))), "\n")
	if len(result) != 3 {
		t.Fatalf("installer checksum rows duplicated: %v", result)
	}
	for _, line := range result {
		want := unchangedHash
		if line[66:] != archiveName {
			want = fixtureHash(mustFixtureRead(filepath.Join(installer, line[66:])))
		}
		if line[:64] != want {
			t.Fatalf("stale installer/unchanged archive checksum: %s", line)
		}
	}
}

func workflowScript(t *testing.T, name string) string {
	t.Helper()
	workflow, err := os.ReadFile("../../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(workflow), "\r\n", "\n")
	marker := "      - name: " + name + "\n"
	start := strings.Index(text, marker)
	if start < 0 {
		t.Fatalf("missing workflow step %s", name)
	}
	step := text[start+len(marker):]
	if end := strings.Index(step, "      - "); end >= 0 {
		step = step[:end]
	}
	start = strings.Index(step, "        run: |\n")
	if start < 0 {
		t.Fatal("missing PowerShell body")
	}
	var lines []string
	for _, line := range strings.Split(step[start+len("        run: |\n"):], "\n") {
		lines = append(lines, strings.TrimPrefix(line, "          "))
	}
	return strings.Join(lines, "\n")
}

func TestWorkflowUploadsCompleteFinalInventoryOnlyWhileDraft(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("native PowerShell artifact workflow")
	}
	for _, draft := range []string{"true", "false"} {
		t.Run(draft, func(t *testing.T) {
			working := t.TempDir()
			if err := os.Mkdir(filepath.Join(working, "dist"), 0700); err != nil {
				t.Fatal(err)
			}
			f := newWindowsFixture(t, "")
			f.output = filepath.Join(working, "dist", "windows")
			if err := f.finalize(); err != nil {
				t.Fatal(err)
			}
			installer := filepath.Join(working, "dist", "installer")
			if err := os.Mkdir(installer, 0700); err != nil {
				t.Fatal(err)
			}
			for _, base := range []string{"beacon-0.1.0-windows-amd64-setup.exe", "beacon-0.1.0-windows-amd64-setup.exe.sha256"} {
				if err := os.WriteFile(filepath.Join(installer, base), []byte("fixture installer"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			prelude := `$ErrorActionPreference='Stop'
function SyftFixture {
  param($Artifact,$Flag,$OutputSpec)
  [System.IO.File]::WriteAllText($OutputSpec.Substring(10), '{"spdxVersion":"SPDX-2.3","SPDXID":"SPDXRef-DOCUMENT","dataLicense":"CC0-1.0"}')
  $global:LASTEXITCODE=0
}
function cosign {
  $bundle=@($args | Where-Object { $_ -like '--bundle=*' })
  if ($bundle.Count -ne 1) { throw 'fixture expected one Sigstore bundle path' }
  [System.IO.File]::WriteAllText($bundle[0].Substring(9), '{}')
  $global:LASTEXITCODE=0
}
function gh {
  $global:LASTEXITCODE=0
  if ($args[0] -eq 'release' -and $args[1] -eq 'view') { return $env:BEACON_FIXTURE_DRAFT }
  if ($args[0] -ne 'release' -or $args[1] -ne 'upload') { throw 'unexpected fixture GitHub operation' }
  [System.IO.File]::WriteAllText($env:BEACON_FIXTURE_LOG, (ConvertTo-Json -InputObject @($args) -Compress))
}
`
			body := installerProducerFixture + strings.ReplaceAll(workflowScript(t, "Generate installer SBOM and finalize release checksums"), "${{ steps.syft-installer.outputs.cmd }}", "SyftFixture")
			body += "\n" + workflowScript(t, "Keylessly sign all changed Windows artifacts") + "\n" + workflowScript(t, "Upload signed Windows artifacts and final checksums")
			script := filepath.Join(t.TempDir(), "workflow.ps1")
			if err := os.WriteFile(script, []byte(prelude+body), 0600); err != nil {
				t.Fatal(err)
			}
			log := filepath.Join(working, "upload.json")
			cmd := exec.CommandContext(context.Background(), "pwsh", "-NoProfile", "-NonInteractive", "-File", script) // #nosec G204 -- actual local workflow bodies; external tools replaced by in-process fixture functions.
			cmd.Dir = working
			cmd.Env = append(os.Environ(), "BEACON_FIXTURE_DRAFT="+draft, "BEACON_FIXTURE_LOG="+log, "GITHUB_REF_NAME=v0.1.0", "GITHUB_REPOSITORY=fixture/beacon")
			output, err := cmd.CombinedOutput()
			if draft == "false" {
				if err == nil || !strings.Contains(string(output), "refusing to overwrite") {
					t.Fatalf("public upload not refused: %s %v", output, err)
				}
				if _, err := os.Stat(log); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("published release reached upload")
				}
				return
			}
			if err != nil {
				t.Fatalf("workflow final artifact inventory: %s %v", output, err)
			}
			var args []string
			if err := json.Unmarshal(mustFixtureRead(log), &args); err != nil {
				t.Fatal(err)
			}
			files, bundles := 0, 0
			for _, arg := range args {
				if filepath.IsAbs(arg) {
					files++
					if strings.HasSuffix(arg, ".sigstore.json") {
						bundles++
					}
					if strings.HasSuffix(arg, "checksums.txt") && filepath.Dir(arg) != installer {
						t.Fatal("uploaded intermediate checksums")
					}
				}
			}
			if files != 15 || bundles != 7 {
				t.Fatalf("uploaded files %d, bundles %d: %v", files, bundles, args)
			}
		})
	}
}
