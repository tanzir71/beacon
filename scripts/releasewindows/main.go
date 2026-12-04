// Command releasewindows signs and repacks the Windows archives locally. It
// performs no release upload; callers must separately prove draft-only mutation.
package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const maximumArtifact = 1 << 30

type commandFunc func(context.Context, string, ...string) error

func main() {
	if err := run(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("releasewindows", flag.ContinueOnError)
	input := flags.String("artifacts", "", "downloaded original assets and checksums.txt")
	output := flags.String("output", "", "new output directory outside artifacts")
	version := flags.String("version", "", "planned build version")
	signer := flags.String("sign-script", "scripts/release/sign-windows.ps1", "Authenticode signing script")
	pfx := flags.String("pfx", "", "project signing certificate path; password comes from SIGNING_PASSWORD")
	syft := flags.String("syft", "syft", "Syft executable")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *input == "" || *output == "" || *pfx == "" || *syft == "" || *signer == "" {
		return errors.New("require --artifacts, --output, --version and --pfx")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	return finalize(ctx, *input, *output, *version, *signer, *pfx, *syft, execute)
}

func finalize(ctx context.Context, input, output, version, signer, pfx, syft string, command commandFunc) (result error) {
	if len(version) > 64 || !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:[-+][0-9A-Za-z.+-]+)?$`).MatchString(version) {
		return errors.New("invalid planned build version")
	}
	input, err := filepath.EvalSymlinks(input)
	if err != nil {
		return err
	}
	input, err = filepath.Abs(input)
	if err != nil {
		return err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(output))
	if err != nil {
		return err
	}
	parent, err = filepath.Abs(parent)
	if err != nil {
		return err
	}
	output = filepath.Join(parent, filepath.Base(output))
	if strings.EqualFold(filepath.VolumeName(input), filepath.VolumeName(output)) {
		relative, err := filepath.Rel(input, output)
		if err != nil {
			return err
		}
		if relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return errors.New("output must be outside downloaded artifacts")
		}
	}
	if _, err := os.Lstat(output); !errors.Is(err, os.ErrNotExist) {
		return errors.New("output directory must not already exist")
	}
	root, err := os.OpenRoot(input)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	checksums, err := readChecksums(root)
	if err != nil {
		return err
	}
	stage, err := os.MkdirTemp(parent, ".beacon-windows-")
	if err != nil {
		return err
	}
	if filepath.Dir(stage) != parent || !strings.HasPrefix(filepath.Base(stage), ".beacon-windows-") {
		return errors.New("staging directory escaped the output parent")
	}
	defer func() { result = errors.Join(result, os.RemoveAll(stage)) }()
	work := filepath.Join(stage, "work")
	if err := os.Mkdir(work, 0700); err != nil {
		return err
	}
	var archives []*zip.ReadCloser
	defer func() {
		for _, archive := range archives {
			result = errors.Join(result, archive.Close())
		}
	}()
	var signingFiles []string
	for _, arch := range []string{"amd64", "arm64"} {
		name := "beacon_" + version + "_windows_" + arch + ".zip"
		if checksums[name] == "" || checksums[name+".sbom.json"] == "" {
			return errors.New("both Windows archives and their SBOMs must have verified source checksums")
		}
		archive, err := zip.OpenReader(filepath.Join(input, name))
		if err != nil {
			return err
		}
		archives = append(archives, archive)
		dir := filepath.Join(work, arch)
		if err := os.Mkdir(dir, 0700); err != nil {
			return err
		}
		if err := extractArchive(archive, strings.TrimSuffix(name, ".zip"), dir); err != nil {
			return err
		}
		for _, base := range []string{"beacon.exe", "beacon-cli.exe"} {
			signingFiles = append(signingFiles, filepath.Join(dir, base))
		}
	}
	manifest, err := json.Marshal(signingFiles)
	if err != nil {
		return err
	}
	manifestPath := filepath.Join(work, "signing-files.json")
	if err := os.WriteFile(manifestPath, manifest, 0600); err != nil {
		return err
	}
	if err := command(ctx, "pwsh", "-NoProfile", "-NonInteractive", "-File", signer, "-Pfx", pfx, "-FilesManifest", manifestPath); err != nil {
		return fmt.Errorf("sign both Windows architectures: %w", err)
	}
	if err := os.Mkdir(filepath.Join(stage, "bin"), 0700); err != nil {
		return err
	}
	for i, arch := range []string{"amd64", "arm64"} {
		name := "beacon_" + version + "_windows_" + arch + ".zip"
		if err := repackArchive(archives[i], filepath.Join(work, arch), filepath.Join(stage, name)); err != nil {
			return err
		}
		if arch == "amd64" {
			for _, base := range []string{"beacon.exe", "beacon-cli.exe"} {
				if err := copyRegular(filepath.Join(work, arch, base), filepath.Join(stage, "bin", base)); err != nil {
					return err
				}
			}
		}
		sbomPath := filepath.Join(stage, name+".sbom.json")
		if err := command(ctx, "beacon-artifactbom", "--artifact", filepath.Join(stage, name), "--output", sbomPath, "--version", version, "--syft", syft); err != nil {
			return fmt.Errorf("regenerate signed archive SBOM: %w", err)
		}
		if err := verifySBOM(sbomPath); err != nil {
			return err
		}
		for _, base := range []string{name, name + ".sbom.json"} {
			hash, err := hashRegularPath(filepath.Join(stage, base))
			if err != nil {
				return err
			}
			checksums[base] = hash
		}
	}
	var names []string
	for name := range checksums {
		names = append(names, name)
	}
	sort.Strings(names)
	var lines strings.Builder
	for _, name := range names {
		fmt.Fprintf(&lines, "%s  %s\n", checksums[name], name)
	}
	if err := os.WriteFile(filepath.Join(stage, "checksums.txt"), []byte(lines.String()), 0600); err != nil {
		return err
	}
	// Work contains only extracted originals and signer sidecars. It is owned by
	// this invocation and verified inside stage before recursive removal.
	if filepath.Dir(work) != stage || filepath.Base(work) != "work" {
		return errors.New("work directory escaped staging")
	}
	if err := os.RemoveAll(work); err != nil {
		return err
	}
	return os.Rename(stage, output)
}

func readChecksums(root *os.Root) (map[string]string, error) {
	info, err := root.Lstat("checksums.txt")
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 128*1024 {
		return nil, errors.New("source checksums must be a regular file of at most 128 KiB")
	}
	file, err := root.Open("checksums.txt")
	if err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(io.LimitReader(file, 128*1024+1))
	if err := errors.Join(readErr, file.Close()); err != nil {
		return nil, err
	}
	if len(data) > 128*1024 {
		return nil, errors.New("source checksums exceed 128 KiB")
	}
	result := make(map[string]string)
	seen := make(map[string]bool)
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if len(line) < 67 || line[64:66] != "  " {
			return nil, errors.New("invalid source checksum line")
		}
		name := line[66:]
		if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]*$`).MatchString(name) || name == "checksums.txt" || seen[strings.ToLower(name)] || len(result) >= 256 {
			return nil, errors.New("source checksum name is unsafe, duplicate or exceeds limits")
		}
		seen[strings.ToLower(name)] = true
		hash, err := hashRegular(root, name)
		if err != nil {
			return nil, err
		}
		if !strings.EqualFold(hash, line[:64]) {
			return nil, fmt.Errorf("source checksum mismatch for %q", name)
		}
		result[name] = hash
	}
	return result, nil
}

func hashRegular(root *os.Root, name string) (string, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maximumArtifact {
		return "", errors.New("artifact must be regular, nonempty and at most 1 GiB")
	}
	file, err := root.Open(name)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	count, copyErr := io.Copy(hash, io.LimitReader(file, info.Size()+1))
	if err := errors.Join(copyErr, file.Close()); err != nil {
		return "", err
	}
	if count != info.Size() {
		return "", errors.New("artifact changed during hashing")
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func hashRegularPath(path string) (string, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	return hashRegular(root, filepath.Base(path))
}

func extractArchive(archive *zip.ReadCloser, prefix, directory string) error {
	if len(archive.File) > 8 {
		return errors.New("too many Windows archive entries")
	}
	seen := make(map[string]bool)
	var total uint64
	for _, entry := range archive.File {
		if entry.Name == prefix+"/" && entry.Mode()&os.ModeType == os.ModeDir {
			continue
		}
		if !strings.HasPrefix(entry.Name, prefix+"/") {
			return errors.New("windows archive is missing its expected wrapper directory")
		}
		base := strings.TrimPrefix(entry.Name, prefix+"/")
		if base != "beacon.exe" && base != "beacon-cli.exe" && base != "README.md" && base != "LICENSE" {
			return errors.New("unexpected Windows archive path")
		}
		if seen[base] || !entry.Mode().IsRegular() {
			return errors.New("duplicate or non-regular Windows archive entry")
		}
		seen[base] = true
		total += entry.UncompressedSize64
		if entry.UncompressedSize64 > 512*1024*1024 || total > 512*1024*1024 {
			return errors.New("windows archive exceeds its extraction limit")
		}
		stream, err := entry.Open()
		if err != nil {
			return err
		}
		file, err := os.OpenFile(filepath.Join(directory, base), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600) // #nosec G304 -- one of four fixed basenames in owned staging directory.
		if err != nil {
			return errors.Join(err, stream.Close())
		}
		count, copyErr := io.Copy(file, io.LimitReader(stream, int64(entry.UncompressedSize64)+1))
		if err := errors.Join(copyErr, file.Close(), stream.Close()); err != nil {
			return err
		}
		if count != int64(entry.UncompressedSize64) {
			return errors.New("archive entry size changed while extracting")
		}
	}
	if len(seen) != 4 {
		return errors.New("windows archive is missing required files")
	}
	return nil
}

func repackArchive(original *zip.ReadCloser, directory, output string) error {
	file, err := os.OpenFile(output, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600) // #nosec G304 -- owned staging output.
	if err != nil {
		return err
	}
	archive := zip.NewWriter(file)
	for _, entry := range original.File {
		header := entry.FileHeader
		writer, err := archive.CreateHeader(&header)
		if err != nil {
			return errors.Join(err, archive.Close(), file.Close())
		}
		if entry.Mode().IsDir() {
			continue
		}
		base := filepath.Base(entry.Name)
		if entry.UncompressedSize64 > 512*1024*1024 {
			return errors.Join(errors.New("archive entry exceeds its extraction limit"), archive.Close(), file.Close())
		}
		if !strings.HasSuffix(base, ".exe") {
			currentHash, err := hashRegularPath(filepath.Join(directory, base))
			if err != nil {
				return errors.Join(err, archive.Close(), file.Close())
			}
			stream, err := entry.Open()
			if err != nil {
				return errors.Join(err, archive.Close(), file.Close())
			}
			hash := sha256.New()
			count, copyErr := io.Copy(hash, io.LimitReader(stream, int64(entry.UncompressedSize64)+1))
			if err := errors.Join(copyErr, stream.Close()); err != nil {
				return errors.Join(err, archive.Close(), file.Close())
			}
			if count != int64(entry.UncompressedSize64) {
				return errors.Join(errors.New("archive document size changed"), archive.Close(), file.Close())
			}
			if hex.EncodeToString(hash.Sum(nil)) != currentHash {
				return errors.Join(errors.New("signer changed a non-executable archive file"), archive.Close(), file.Close())
			}
		}
		if _, err := hashRegularPath(filepath.Join(directory, base)); err != nil {
			return errors.Join(err, archive.Close(), file.Close())
		}
		input, err := os.Open(filepath.Join(directory, base)) // #nosec G304 -- validated archive basename in owned directory.
		if err != nil {
			return errors.Join(err, archive.Close(), file.Close())
		}
		_, copyErr := io.Copy(writer, io.LimitReader(input, maximumArtifact+1))
		if err := errors.Join(copyErr, input.Close()); err != nil {
			return errors.Join(err, archive.Close(), file.Close())
		}
	}
	return errors.Join(archive.Close(), file.Close())
}

func copyRegular(input, output string) error {
	if _, err := hashRegularPath(input); err != nil {
		return err
	}
	source, err := os.Open(input) // #nosec G304 -- known staged EXE path.
	if err != nil {
		return err
	}
	destination, err := os.OpenFile(output, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600) // #nosec G304 -- known new bin path in staging.
	if err != nil {
		return errors.Join(err, source.Close())
	}
	_, copyErr := io.Copy(destination, io.LimitReader(source, maximumArtifact+1))
	return errors.Join(copyErr, source.Close(), destination.Close())
}

func verifySBOM(path string) error {
	if _, err := hashRegularPath(path); err != nil {
		return err
	}
	file, err := os.Open(path) // #nosec G304 -- owned staging SBOM path.
	if err != nil {
		return err
	}
	data, readErr := io.ReadAll(io.LimitReader(file, 32*1024*1024+1))
	if err := errors.Join(readErr, file.Close()); err != nil {
		return err
	}
	var record struct {
		Version string `json:"spdxVersion"`
		ID      string `json:"SPDXID"`
		License string `json:"dataLicense"`
	}
	if len(data) > 32*1024*1024 || json.Unmarshal(data, &record) != nil || !strings.HasPrefix(record.Version, "SPDX-2.") || record.ID != "SPDXRef-DOCUMENT" || record.License != "CC0-1.0" {
		return errors.New("regenerated archive SBOM is not an SPDX document")
	}
	return nil
}

func execute(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...) // #nosec G204 -- fixed pwsh or explicitly configured Syft executable, separate argv, no shell.
	cmd.Env = append(os.Environ(), "SYFT_CHECK_FOR_APP_UPDATE=false", "SYFT_FILE_METADATA_CATALOGER_ENABLED=true")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
