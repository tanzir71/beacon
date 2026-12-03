// Command appbundle completes a built macOS application bundle without copying
// or changing its executable. GoReleaser archives the nested binary exactly once.
package main

import (
	"bytes"
	"debug/macho"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

func main() {
	binary := flag.String("binary", "", "built Beacon.app/Contents/MacOS/beacon")
	version := flag.String("version", "0.0.0-dev", "the same version injected into the executable")
	metadata := flag.String("metadata", "", "versioned Info.plist staging path used by the archive")
	icon := flag.String("icon", "packaging/icons/beacon.icns", "generated Beam ICNS")
	flag.Parse()
	if flag.NArg() != 0 || *binary == "" || *metadata == "" {
		fmt.Fprintln(os.Stderr, "appbundle: --binary and --metadata are required")
		os.Exit(2)
	}
	if err := complete(*binary, *version, *metadata, *icon); err != nil {
		fmt.Fprintln(os.Stderr, "appbundle:", err)
		os.Exit(1)
	}
}

func plist(version string) ([]byte, error) {
	if len(version) > 80 {
		return nil, errors.New("invalid app version")
	}
	match := regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`).FindStringSubmatch(version)
	if match == nil {
		return nil, errors.New("invalid app version")
	}
	base := match[1] + "." + match[2] + "." + match[3]
	var full bytes.Buffer
	if err := xml.EscapeText(&full, []byte("Beacon "+version)); err != nil {
		return nil, err
	}
	return fmt.Appendf(nil, `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>Beacon</string>
  <key>CFBundleDisplayName</key><string>Beacon</string>
  <key>CFBundleIdentifier</key><string>dev.beacon.Beacon</string>
  <key>CFBundleExecutable</key><string>beacon</string>
  <key>CFBundleIconFile</key><string>beacon.icns</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleInfoDictionaryVersion</key><string>6.0</string>
  <key>CFBundleShortVersionString</key><string>%s</string>
  <key>CFBundleVersion</key><string>%s</string>
  <key>CFBundleGetInfoString</key><string>%s</string>
  <key>LSUIElement</key><true/>
  <key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
`, base, base, full.String()), nil
}

func complete(binary, version, metadata, icon string) error {
	info, err := plist(version)
	if err != nil {
		return err
	}
	macos := filepath.Dir(filepath.Clean(binary))
	contents := filepath.Dir(macos)
	if filepath.Base(binary) != "beacon" || filepath.Base(macos) != "MacOS" || filepath.Base(contents) != "Contents" || filepath.Base(filepath.Dir(contents)) != "Beacon.app" {
		return errors.New("binary must be inside Beacon.app/Contents/MacOS")
	}
	stat, err := os.Lstat(binary)
	if err != nil || !stat.Mode().IsRegular() {
		return errors.New("built application executable is missing or not a regular file")
	}
	// #nosec G304 G703 -- explicit local build-tool input, never an HTTP path.
	executable, err := macho.Open(binary)
	if err != nil {
		return fmt.Errorf("read built Mach-O: %w", err)
	}
	defer executable.Close()
	if executable.Type != macho.TypeExec || executable.Cpu != macho.CpuAmd64 && executable.Cpu != macho.CpuArm64 {
		return errors.New("expected a built macOS amd64 or arm64 executable")
	}
	// #nosec G304 G703 -- explicit local artwork input to the build tool.
	file, err := os.Open(icon)
	if err != nil {
		return err
	}
	defer file.Close()
	artwork, err := io.ReadAll(io.LimitReader(file, (1<<20)+1))
	if err != nil || len(artwork) < 8 || len(artwork) > 1<<20 || string(artwork[:4]) != "icns" {
		return errors.New("missing or invalid bounded ICNS artwork")
	}
	root, err := os.OpenRoot(contents)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.Mkdir("Resources", 0755); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if err := root.WriteFile("Resources/beacon.icns", artwork, 0644); err != nil {
		return err
	}
	if err := root.WriteFile("Info.plist", info, 0644); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(metadata), 0755); err != nil {
		return err
	}
	// #nosec G304 G306 G703 -- explicit build staging output containing public metadata only.
	return os.WriteFile(metadata, info, 0644)
}
