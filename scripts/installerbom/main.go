// installerbom catalogs the exact Windows installer inputs, checks embedded Go
// module coverage, and binds every input to actual SPDX file digests. It does
// not sign, publish or install artifacts, and it never reads signing credentials.
package main

import (
	"bytes"
	"context"
	"crypto/sha1" // #nosec G505 -- SPDX compatibility only; SHA-256 is always emitted alongside it.
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const maximumArtifact = 128 << 20
const maximumDocument = 32 << 20

type digests struct{ SHA1, SHA256 string }

func copyInput(source, destination string) (digests, error) {
	info, err := os.Lstat(source)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maximumArtifact {
		return digests{}, errors.New("installer input must be a bounded regular file")
	}
	input, err := os.Open(source) // #nosec G304 -- explicit local release input, bounded regular-file check above; never an HTTP path.
	if err != nil {
		return digests{}, err
	}
	defer func() { _ = input.Close() }()
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600) // #nosec G304 -- one selected basename inside the fresh owned staging directory.
	if err != nil {
		return digests{}, err
	}
	h1, h256 := sha1.New(), sha256.New() // #nosec G401 -- required SPDX compatibility digest, never used for security decisions.
	n, writeErr := io.Copy(io.MultiWriter(output, h1, h256), io.LimitReader(input, maximumArtifact+1))
	if err := errors.Join(writeErr, output.Close()); err != nil {
		return digests{}, err
	}
	if n != info.Size() {
		return digests{}, errors.New("installer input changed or exceeded its bound")
	}
	return digests{hex.EncodeToString(h1.Sum(nil)), hex.EncodeToString(h256.Sum(nil))}, nil
}

func payloadModules(path string) ([]string, error) {
	info, err := buildinfo.ReadFile(path)
	if err != nil || info.Main.Path != "github.com/tanzir71/beacon" {
		return nil, errors.New("installer payload is not a built Beacon executable")
	}
	settings := map[string]string{}
	for _, setting := range info.Settings {
		settings[setting.Key] = setting.Value
	}
	if settings["GOOS"] != "windows" || settings["GOARCH"] != "amd64" || settings["CGO_ENABLED"] != "0" {
		return nil, errors.New("installer payload must be zero-CGO Windows amd64")
	}
	modules := make([]string, 0, len(info.Deps))
	for _, dep := range info.Deps {
		modules = append(modules, dep.Path)
	}
	return modules, nil
}

func scrubStage(value any, stage string) any {
	switch typed := value.(type) {
	case string:
		if typed == stage {
			return "."
		}
		for _, prefix := range []string{stage + "\\", stage + "/", strings.ReplaceAll(stage, "\\", "/") + "/"} {
			typed = strings.ReplaceAll(typed, prefix, "./")
		}
		return typed
	case []any:
		for index, item := range typed {
			typed[index] = scrubStage(item, stage)
		}
	case map[string]any:
		for key, item := range typed {
			typed[key] = scrubStage(item, stage)
		}
	}
	return value
}

func prepareDocument(raw []byte, stage string, inputs map[string]digests, modules []string) ([]byte, error) {
	if len(raw) > maximumDocument {
		return nil, errors.New("installer SBOM exceeds its bound")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var document map[string]any
	if decoder.Decode(&document) != nil || decoder.Decode(new(any)) != io.EOF || document["spdxVersion"] != "SPDX-2.3" || document["SPDXID"] != "SPDXRef-DOCUMENT" || document["dataLicense"] != "CC0-1.0" {
		return nil, errors.New("installer SBOM must be one SPDX 2.3 document")
	}
	packages, ok := document["packages"].([]any)
	if !ok || len(packages) == 0 || len(packages) > 10000 {
		return nil, errors.New("installer SBOM has no bounded package inventory")
	}
	names := map[string]bool{}
	identifiers := map[string]bool{"SPDXRef-DOCUMENT": true}
	for _, item := range packages {
		pkg, ok := item.(map[string]any)
		if !ok {
			return nil, errors.New("invalid installer SBOM package")
		}
		name, _ := pkg["name"].(string)
		id, _ := pkg["SPDXID"].(string)
		if !strings.HasPrefix(id, "SPDXRef-") || identifiers[id] {
			return nil, errors.New("invalid or duplicate installer package identifier")
		}
		identifiers[id] = true
		names[name] = true
		// The pinned collector describes modules/build inputs, not a complete
		// extracted installation. Do not preserve a different verification-code
		// claim while replacing file digests from exact known input bytes.
		if pkg["filesAnalyzed"] == true {
			return nil, errors.New("unsupported complete-package file-analysis claim")
		}
	}
	for _, module := range modules {
		if !names[module] {
			return nil, fmt.Errorf("installer SBOM omitted embedded Go module %q", module)
		}
	}
	scrubStage(document, stage)
	files, _ := document["files"].([]any)
	if len(files) > 256 {
		return nil, errors.New("installer SBOM file inventory exceeds its bound")
	}
	byName := map[string]map[string]any{}
	removed := map[string]bool{}
	for _, item := range files {
		file, ok := item.(map[string]any)
		if !ok {
			return nil, errors.New("invalid installer SBOM file")
		}
		name, _ := file["fileName"].(string)
		id, _ := file["SPDXID"].(string)
		if !strings.HasPrefix(id, "SPDXRef-") || identifiers[id] {
			return nil, errors.New("invalid or duplicate installer file identifier")
		}
		identifiers[id] = true
		name = strings.TrimPrefix(strings.ReplaceAll(name, "\\", "/"), "./")
		name = strings.TrimPrefix(name, "/")
		if name == "" || name == "." {
			id, _ := file["SPDXID"].(string)
			removed[id] = true
			continue
		}
		if _, exists := inputs[name]; !exists || byName[name] != nil {
			return nil, errors.New("installer SBOM contains an unexpected or duplicate file")
		}
		byName[name] = file
	}
	ordered := make([]string, 0, len(inputs))
	for name := range inputs {
		ordered = append(ordered, name)
	}
	sort.Strings(ordered)
	result := make([]any, 0, len(ordered))
	for index, name := range ordered {
		file := byName[name]
		if file == nil {
			id := fmt.Sprintf("SPDXRef-Installer-Input-%d", index)
			if identifiers[id] {
				return nil, errors.New("installer input identifier collided with collector output")
			}
			identifiers[id] = true
			file = map[string]any{"SPDXID": id, "licenseConcluded": "NOASSERTION", "copyrightText": "NOASSERTION"}
		}
		file["fileName"] = "./" + name
		digest := inputs[name]
		file["checksums"] = []any{map[string]any{"algorithm": "SHA1", "checksumValue": digest.SHA1}, map[string]any{"algorithm": "SHA256", "checksumValue": digest.SHA256}}
		result = append(result, file)
	}
	document["files"] = result
	if relationships, ok := document["relationships"].([]any); ok {
		kept := make([]any, 0, len(relationships))
		for _, item := range relationships {
			relationship, ok := item.(map[string]any)
			if !ok {
				return nil, errors.New("invalid installer SBOM relationship")
			}
			from, _ := relationship["spdxElementId"].(string)
			to, _ := relationship["relatedSpdxElement"].(string)
			if !removed[from] && !removed[to] {
				kept = append(kept, item)
			}
		}
		document["relationships"] = kept
	}
	wire, err := json.MarshalIndent(document, "", "  ")
	if err != nil || len(wire) > maximumDocument {
		return nil, errors.New("final installer SBOM exceeds its bound")
	}
	return append(wire, '\n'), nil
}

type boundedLog struct{ bytes.Buffer }

func (value *boundedLog) Write(data []byte) (int, error) {
	if len(data) > 1<<20-value.Len() {
		return 0, errors.New("SBOM tool output exceeds its bound")
	}
	return value.Buffer.Write(data)
}

func run(ctx context.Context, arguments []string) error {
	flags := flag.NewFlagSet("installerbom", flag.ContinueOnError)
	installer := flags.String("installer", "", "compiled installer, read only")
	payload := flags.String("payload", "", "exact Inno SourceDir containing the two signed payload executables")
	output := flags.String("output", "", "new SPDX document beside release artifacts")
	version := flags.String("version", "", "planned installer version")
	syft := flags.String("syft", "syft", "pinned Syft executable")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	if flags.NArg() != 0 || *installer == "" || *payload == "" || *output == "" || *version == "" || len(*version) > 64 || *syft == "" {
		return errors.New("require --installer, --payload, --output, --version and --syft")
	}
	installerName := filepath.Base(*installer)
	if installerName != "beacon-"+*version+"-windows-amd64-setup.exe" {
		return errors.New("installer name does not match the planned version/platform")
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(*output))
	if err != nil {
		return err
	}
	parent, err = filepath.Abs(parent)
	if err != nil {
		return err
	}
	destination := filepath.Join(parent, filepath.Base(*output))
	if _, err := os.Lstat(destination); !errors.Is(err, os.ErrNotExist) {
		return errors.New("installer SBOM output must be new")
	}
	stage, err := os.MkdirTemp(parent, ".installer-sbom-")
	if err != nil {
		return err
	}
	// stage is the freshly created direct child of this resolved local output
	// parent, never a caller's existing source or installation directory.
	defer func() {
		if filepath.Dir(stage) == parent {
			_ = os.RemoveAll(stage)
		}
	}()
	inputDirectory := filepath.Join(stage, "inputs")
	if err := os.Mkdir(inputDirectory, 0700); err != nil {
		return err
	}
	sources := map[string]string{"beacon.exe": filepath.Join(*payload, "beacon.exe"), "beacon-cli.exe": filepath.Join(*payload, "beacon-cli.exe"), "README.md": "README.md", "LICENSE": "LICENSE", installerName: *installer}
	inputs := map[string]digests{}
	for name, source := range sources {
		digest, err := copyInput(source, filepath.Join(inputDirectory, name))
		if err != nil {
			return err
		}
		inputs[name] = digest
	}
	var modules []string
	for _, name := range []string{"beacon.exe", "beacon-cli.exe"} {
		values, err := payloadModules(filepath.Join(inputDirectory, name))
		if err != nil {
			return err
		}
		modules = append(modules, values...)
	}
	rawPath := filepath.Join(stage, "collector.spdx.json")
	command := exec.CommandContext(ctx, *syft, "dir:"+inputDirectory, "--source-name", installerName, "--source-version", *version, "--output", "spdx-json="+rawPath) // #nosec G204 -- explicitly configured development tool, separate argv; no shell or HTTP input.
	command.Env = append(os.Environ(), "SYFT_CHECK_FOR_APP_UPDATE=false", "SYFT_FILE_METADATA_SELECTION=all")
	var log boundedLog
	command.Stdout, command.Stderr = &log, &log
	if err := command.Run(); err != nil {
		return fmt.Errorf("installer payload catalog failed: %w", err)
	}
	file, err := os.Open(rawPath) // #nosec G304 -- fixed collector output inside the fresh owned staging directory.
	if err != nil {
		return err
	}
	raw, readErr := io.ReadAll(io.LimitReader(file, maximumDocument+1))
	if err := errors.Join(readErr, file.Close()); err != nil {
		return err
	}
	wire, err := prepareDocument(raw, inputDirectory, inputs, modules)
	if err != nil {
		return err
	}
	prepared := filepath.Join(stage, "verified.spdx.json")
	if err := os.WriteFile(prepared, wire, 0600); err != nil {
		return err
	}
	// Same-volume exclusive publication refuses to overwrite even a competing
	// creator. The temporary inputs and collector output are never published.
	return os.Link(prepared, destination)
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := run(ctx, os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
