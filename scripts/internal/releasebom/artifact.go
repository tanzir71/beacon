package releasebom

import (
	"context"
	"crypto/sha1" // #nosec G505 -- SPDX compatibility, always accompanied by SHA-256.
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

const maximumMembers = 64
const maximumPayload = 256 << 20

type member struct {
	original, name string
	directory      bool
}
type limitWriter struct {
	writer    io.Writer
	remaining int64
}

func (w *limitWriter) Write(data []byte) (int, error) {
	if int64(len(data)) > w.remaining {
		return 0, errors.New("release member exceeds its bound")
	}
	n, err := w.writer.Write(data)
	w.remaining -= int64(n)
	return n, err
}

func memberName(value string) (string, error) {
	if len(value) > 512 {
		return "", errors.New("release member name exceeds its bound")
	}
	for _, char := range value {
		if char < 33 || char > 126 || char == '\\' || char == ':' {
			return "", errors.New("nonportable release member name")
		}
	}
	if value == "." || value == "./" {
		return "", nil
	}
	name := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(value, "./"), "/"), "/")
	if name == "" || path.IsAbs(name) || path.Clean(name) != name || strings.HasPrefix(name, "../") {
		return "", errors.New("unsafe release member name")
	}
	return name, nil
}

func listMembers(ctx context.Context, tool, archive string) ([]member, error) {
	outputs := make([][]string, 2)
	for index, flag := range []string{"-tf", "-tvf"} {
		command := exec.CommandContext(ctx, tool, flag, archive) // #nosec G204 -- configured archive reader, separate argv, list only.
		var output, log boundedLog
		command.Stdout, command.Stderr = &output, &log
		if err := command.Run(); err != nil {
			return nil, fmt.Errorf("list release members: %w", err)
		}
		text := strings.TrimSuffix(strings.ReplaceAll(output.String(), "\r\n", "\n"), "\n")
		outputs[index] = strings.Split(text, "\n")
	}
	if len(outputs[0]) == 0 || len(outputs[0]) > maximumMembers || len(outputs[0]) != len(outputs[1]) {
		return nil, errors.New("release archive has an unsupported member inventory")
	}
	result := make([]member, 0, len(outputs[0]))
	seen := map[string]bool{}
	for index, original := range outputs[0] {
		name, err := memberName(original)
		if err != nil {
			return nil, err
		}
		verbose := outputs[1][index]
		if len(verbose) == 0 || strings.Contains(verbose, " -> ") || strings.Contains(verbose, " link to ") || !strings.HasSuffix(verbose, " "+original) || (verbose[0] != '-' && verbose[0] != 'd') {
			return nil, errors.New("release archive contains a link, special entry or ambiguous listing")
		}
		directory := verbose[0] == 'd'
		if name == "" && !directory {
			return nil, errors.New("empty release file name")
		}
		if seen[strings.ToLower(name)] {
			return nil, errors.New("duplicate portable release member")
		}
		seen[strings.ToLower(name)] = true
		result = append(result, member{original, name, directory})
	}
	return result, nil
}

func readMember(ctx context.Context, tool, archive string, item member, destination string) (Digests, int64, error) {
	file, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return Digests{}, 0, err
	}
	h1, h256 := sha1.New(), sha256.New() // #nosec G401 -- SPDX compatibility only; SHA-256 is also bound.
	writer := &limitWriter{writer: io.MultiWriter(file, h1, h256), remaining: MaxArtifact}
	// -O streams one selected member to stdout. No archive-provided name is
	// ever passed to an extraction directory or used as a filesystem target.
	command := exec.CommandContext(ctx, tool, "-xOf", archive, "--", item.original) // #nosec G204 -- configured reader and validated exact member, separate argv; no shell.
	var log boundedLog
	command.Stdout, command.Stderr = writer, &log
	runErr := command.Run()
	if err := errors.Join(runErr, file.Close()); err != nil {
		return Digests{}, 0, err
	}
	size := int64(MaxArtifact) - writer.remaining
	if size <= 0 {
		return Digests{}, 0, errors.New("empty release payload file")
	}
	return Digests{hex.EncodeToString(h1.Sum(nil)), hex.EncodeToString(h256.Sum(nil))}, size, nil
}

func artifactProfile(name, version string) (goos, arch, format string, expected map[string]bool, executables []string, err error) {
	if version == "" || len(version) > 64 {
		err = errors.New("invalid release version")
		return
	}
	pattern := regexp.MustCompile(`^beacon_` + regexp.QuoteMeta(version) + `_(linux|darwin|windows)_(amd64|arm64)\.(tar\.gz|zip|deb|rpm)$`)
	match := pattern.FindStringSubmatch(name)
	if match == nil {
		err = errors.New("artifact does not match planned version/platform")
		return
	}
	goos, arch, format = match[1], match[2], match[3]
	expected = map[string]bool{}
	if format == "deb" || format == "rpm" {
		if goos != "linux" {
			err = errors.New("package must be Linux")
			return
		}
		for _, file := range []string{"usr/bin/beacon", "usr/share/applications/dev.beacon.Beacon.desktop", "usr/share/icons/hicolor/scalable/apps/beacon.svg"} {
			expected[file] = true
		}
		executables = []string{"usr/bin/beacon"}
		return
	}
	if format == "zip" && goos != "windows" || format == "tar.gz" && goos == "windows" {
		err = errors.New("archive format does not match platform")
		return
	}
	prefix := strings.TrimSuffix(name, "."+format) + "/"
	expected[prefix+"LICENSE"], expected[prefix+"README.md"] = true, true
	switch goos {
	case "linux":
		executables = []string{prefix + "beacon"}
	case "windows":
		executables = []string{prefix + "beacon.exe", prefix + "beacon-cli.exe"}
	case "darwin":
		executables = []string{prefix + "Beacon.app/Contents/MacOS/beacon"}
		expected[prefix+"Beacon.app/Contents/Info.plist"], expected[prefix+"Beacon.app/Contents/Resources/beacon.icns"] = true, true
	}
	for _, file := range executables {
		expected[file] = true
	}
	return
}

func GenerateArtifact(ctx context.Context, artifact, output, version, syft, archiveTool string) error {
	name := filepath.Base(artifact)
	goos, arch, format, expected, executables, err := artifactProfile(name, version)
	if err != nil {
		return err
	}
	work, err := NewWorkspace(output)
	if err != nil {
		return err
	}
	defer func() { _ = work.Close() }()
	snapshot := filepath.Join(work.Directory, "artifact")
	subject, err := CopyInput(artifact, snapshot)
	if err != nil {
		return err
	}
	inputs := map[string]Digests{name: subject}
	payload := snapshot
	if format == "deb" {
		outer, err := listMembers(ctx, archiveTool, snapshot)
		if err != nil {
			return err
		}
		if len(outer) != 3 {
			return errors.New("unsupported Debian container inventory")
		}
		dataFound, versionFound, controlFound := false, false, false
		for index, item := range outer {
			if item.directory {
				return errors.New("unexpected Debian container directory")
			}
			switch {
			case item.name == "debian-binary":
				versionFound = true
			case strings.HasPrefix(item.name, "control.tar."):
				controlFound = true
			case strings.HasPrefix(item.name, "data.tar."):
				if dataFound {
					return errors.New("duplicate Debian payload")
				}
				dataFound = true
			default:
				return errors.New("unexpected Debian container entry")
			}
			memberPath := filepath.Join(work.Directory, fmt.Sprintf("debian-member-%d", index))
			digest, _, err := readMember(ctx, archiveTool, snapshot, item, memberPath)
			if err != nil {
				return err
			}
			inputs["container/"+item.name] = digest
			if strings.HasPrefix(item.name, "data.tar.") {
				payload = memberPath
			}
		}
		if !dataFound || !versionFound || !controlFound {
			return errors.New("incomplete Debian container")
		}
	}
	members, err := listMembers(ctx, archiveTool, payload)
	if err != nil {
		return err
	}
	remaining := int64(maximumPayload)
	found := map[string]bool{}
	directories := map[string]bool{"": true}
	for name := range expected {
		for directory := path.Dir(name); directory != "."; directory = path.Dir(directory) {
			directories[directory] = true
		}
	}
	for _, item := range members {
		if item.directory {
			if !directories[item.name] {
				return errors.New("unexpected packaged payload directory")
			}
			continue
		}
		if !expected[item.name] || found[item.name] {
			return errors.New("unexpected packaged payload file")
		}
		found[item.name] = true
		key := "payload/" + item.name
		destination := filepath.Join(work.Inputs, filepath.FromSlash(key))
		if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
			return err
		}
		digest, size, err := readMember(ctx, archiveTool, payload, item, destination)
		if err != nil {
			return err
		}
		remaining -= size
		if remaining < 0 {
			return errors.New("release payload exceeds total bound")
		}
		inputs[key] = digest
	}
	if len(found) != len(expected) {
		return errors.New("release payload omitted required files")
	}
	var modules []string
	for _, file := range executables {
		values, err := PayloadModules(filepath.Join(work.Inputs, "payload", filepath.FromSlash(file)), goos, arch)
		if err != nil {
			return err
		}
		modules = append(modules, values...)
	}
	data, err := work.Catalog(ctx, syft, name, version, inputs, modules)
	if err != nil {
		return err
	}
	return work.Publish(data)
}
