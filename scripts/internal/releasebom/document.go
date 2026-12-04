// Package releasebom checks actual release payloads and their SPDX file bindings.
package releasebom

import (
	"bytes"
	"crypto/sha1" // #nosec G505 -- SPDX compatibility only; SHA-256 is always emitted alongside it.
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"
)

const MaxArtifact = 128 << 20
const MaxDocument = 32 << 20

type Digests struct{ SHA1, SHA256 string }

func CopyInput(source, destination string) (Digests, error) {
	info, err := os.Lstat(source)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > MaxArtifact {
		return Digests{}, errors.New("release input must be a bounded regular file")
	}
	input, err := os.Open(source) // #nosec G304 -- explicit local release input, bounded regular-file check above; never an HTTP path.
	if err != nil {
		return Digests{}, err
	}
	defer func() { _ = input.Close() }()
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600) // #nosec G304 -- one selected basename inside the fresh owned staging directory.
	if err != nil {
		return Digests{}, err
	}
	h1, h256 := sha1.New(), sha256.New() // #nosec G401 -- required SPDX compatibility digest, never used for security decisions.
	n, writeErr := io.Copy(io.MultiWriter(output, h1, h256), io.LimitReader(input, MaxArtifact+1))
	if err := errors.Join(writeErr, output.Close()); err != nil {
		return Digests{}, err
	}
	if n != info.Size() {
		return Digests{}, errors.New("release input changed or exceeded its bound")
	}
	return Digests{hex.EncodeToString(h1.Sum(nil)), hex.EncodeToString(h256.Sum(nil))}, nil
}

func PayloadModules(path, goos, goarch string) ([]string, error) {
	info, err := buildinfo.ReadFile(path)
	if err != nil || info.Main.Path != "github.com/tanzir71/beacon" {
		return nil, errors.New("release payload is not a built Beacon executable")
	}
	settings := map[string]string{}
	for _, setting := range info.Settings {
		settings[setting.Key] = setting.Value
	}
	if settings["GOOS"] != goos || settings["GOARCH"] != goarch || settings["CGO_ENABLED"] != "0" {
		return nil, errors.New("release payload must match the zero-CGO target")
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

func PrepareDocument(raw []byte, stage string, inputs map[string]Digests, modules []string) ([]byte, error) {
	if len(raw) > MaxDocument {
		return nil, errors.New("release SBOM exceeds its bound")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var document map[string]any
	if decoder.Decode(&document) != nil || decoder.Decode(new(any)) != io.EOF || document["spdxVersion"] != "SPDX-2.3" || document["SPDXID"] != "SPDXRef-DOCUMENT" || document["dataLicense"] != "CC0-1.0" {
		return nil, errors.New("release SBOM must be one SPDX 2.3 document")
	}
	packages, ok := document["packages"].([]any)
	if !ok || len(packages) == 0 || len(packages) > 10000 {
		return nil, errors.New("release SBOM has no bounded package inventory")
	}
	names := map[string]bool{}
	identifiers := map[string]bool{"SPDXRef-DOCUMENT": true}
	for _, item := range packages {
		pkg, ok := item.(map[string]any)
		if !ok {
			return nil, errors.New("invalid release SBOM package")
		}
		name, _ := pkg["name"].(string)
		id, _ := pkg["SPDXID"].(string)
		if !strings.HasPrefix(id, "SPDXRef-") || identifiers[id] {
			return nil, errors.New("invalid or duplicate release package identifier")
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
			return nil, fmt.Errorf("release SBOM omitted embedded Go module %q", module)
		}
	}
	scrubStage(document, stage)
	files, _ := document["files"].([]any)
	if len(files) > 256 {
		return nil, errors.New("release SBOM file inventory exceeds its bound")
	}
	byName := map[string]map[string]any{}
	removed := map[string]bool{}
	directories := map[string]bool{"": true, ".": true}
	for name := range inputs {
		if name == "" || path.IsAbs(name) || path.Clean(name) != name || strings.HasPrefix(name, "../") || strings.ContainsAny(name, "\\:\r\n") {
			return nil, errors.New("noncanonical release input path")
		}
		for directory := path.Dir(name); directory != "."; directory = path.Dir(directory) {
			directories[directory] = true
		}
	}
	for _, item := range files {
		file, ok := item.(map[string]any)
		if !ok {
			return nil, errors.New("invalid release SBOM file")
		}
		name, _ := file["fileName"].(string)
		id, _ := file["SPDXID"].(string)
		if !strings.HasPrefix(id, "SPDXRef-") || identifiers[id] {
			return nil, errors.New("invalid or duplicate release file identifier")
		}
		identifiers[id] = true
		name = strings.TrimPrefix(strings.ReplaceAll(name, "\\", "/"), "./")
		name = strings.TrimPrefix(name, "/")
		if directories[strings.TrimSuffix(name, "/")] {
			id, _ := file["SPDXID"].(string)
			removed[id] = true
			continue
		}
		if _, exists := inputs[name]; !exists || byName[name] != nil {
			return nil, errors.New("release SBOM contains an unexpected or duplicate file")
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
			id := fmt.Sprintf("SPDXRef-Release-Input-%d", index)
			if identifiers[id] {
				return nil, errors.New("release input identifier collided with collector output")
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
				return nil, errors.New("invalid release SBOM relationship")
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
	if err != nil || len(wire) > MaxDocument {
		return nil, errors.New("final release SBOM exceeds its bound")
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
