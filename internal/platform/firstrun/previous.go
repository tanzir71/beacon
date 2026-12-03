package firstrun

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/platform/statepaths"
)

const maxPreviousConfigBytes = 256 << 10
const maxPreviousFolders = 128

// Existing installation input identifier only; never an owned output or label.
const previousProductDirectory = "Dropserve"

var errPrevious = i18n.Errorf("setup.importInvalid")
var errPreviousChanged = i18n.Errorf("setup.importChanged")
var errPreviousBoundary = i18n.Errorf("setup.importBoundary")

type previousFolder struct {
	Path       string
	Collection bool
	Available  bool
}

// The plan is invocation-owned, immutable and never serialized. Only an opaque
// token and checkbox indexes enter the form, never the PIN hash or config data.
type previousPlan struct {
	Token, Path, Digest string
	Configuration       config.Config
	Folders             []previousFolder
}

type previousSelection struct {
	Plan                                                   *previousPlan
	Folders                                                []int
	Appearance, Sites, Discovery, Access, Updates, Network bool
}

func (selection previousSelection) HasFolder(index int) bool {
	for _, selected := range selection.Folders {
		if selected == index {
			return true
		}
	}
	return false
}

func previousDefaultPath() string {
	root, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	path := filepath.Join(root, previousProductDirectory, "config.toml")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxPreviousConfigBytes {
		return ""
	}
	return path
}

// readPrevious opens only a regular, bounded file through its parent handle and
// checks that neither the selected entry nor the opened contents changed. It
// never loads state, follows a leaf symlink, scans a tree or writes a source.
func readPrevious(ctx context.Context, path string) ([]byte, string, error) {
	if ctx.Err() != nil {
		return nil, "", ctx.Err()
	}
	if len(path) == 0 || len(path) > 4096 || !filepath.IsAbs(path) {
		return nil, "", errPrevious
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, "", errPrevious
	}
	defer func() { _ = root.Close() }()
	name := filepath.Base(path)
	before, err := root.Lstat(name)
	if err != nil || !before.Mode().IsRegular() || before.Size() <= 0 || before.Size() > maxPreviousConfigBytes {
		return nil, "", errPrevious
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, "", errPrevious
	}
	defer func() { _ = file.Close() }()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(before, opened) || !opened.Mode().IsRegular() {
		return nil, "", errPreviousChanged
	}
	data, err := io.ReadAll(io.LimitReader(file, maxPreviousConfigBytes+1))
	if err != nil || len(data) > maxPreviousConfigBytes {
		return nil, "", errPrevious
	}
	after, err := file.Stat()
	entry, entryErr := root.Lstat(name)
	if err != nil || entryErr != nil || !os.SameFile(opened, after) || !os.SameFile(after, entry) || !entry.Mode().IsRegular() || after.Size() != int64(len(data)) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return nil, "", errPreviousChanged
	}
	if ctx.Err() != nil {
		return nil, "", ctx.Err()
	}
	hash := sha256.Sum256(data)
	return data, hex.EncodeToString(hash[:]), nil
}

func reviewPrevious(ctx context.Context, path string) (*previousPlan, error) {
	data, digest, err := readPrevious(ctx, path)
	if err != nil {
		return nil, err
	}
	// The earlier product's actual defaults matter when a key is omitted. These
	// values are import data only, never Beacon's new-install defaults or labels.
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return nil, errPrevious
	}
	configuration := config.Default()
	configuration.Server.AppsRoots = []string{filepath.Join(homeDir, previousProductDirectory, "Apps")}
	configuration.Updates.Check = true
	var wire struct {
		Server    config.Server    `toml:"server"`
		Dashboard config.Dashboard `toml:"dashboard"`
		Discovery config.Discovery `toml:"discovery"`
		Security  config.Security  `toml:"security"`
		Runtimes  config.Runtimes  `toml:"runtimes"`
		Updates   config.Updates   `toml:"updates"`
	}
	wire.Server, wire.Dashboard, wire.Discovery = configuration.Server, configuration.Dashboard, configuration.Discovery
	wire.Security, wire.Runtimes, wire.Updates = configuration.Security, configuration.Runtimes, configuration.Updates
	decoder := toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields()
	if decoder.Decode(&wire) != nil {
		return nil, errPrevious
	}
	configuration.Server, configuration.Dashboard, configuration.Discovery = wire.Server, wire.Dashboard, wire.Discovery
	configuration.Security, configuration.Runtimes, configuration.Updates = wire.Security, wire.Runtimes, wire.Updates
	if config.Validate(configuration) != nil {
		return nil, errPrevious
	}
	configuration.Dashboard.Theme = strings.ToLower(strings.TrimSpace(configuration.Dashboard.Theme))
	configuration.Runtimes.LazyStart = strings.ToLower(strings.TrimSpace(configuration.Runtimes.LazyStart))
	configuration.Runtimes.PHPVersion = strings.TrimSpace(configuration.Runtimes.PHPVersion)
	plan := &previousPlan{Token: rand.Text(), Path: filepath.Clean(path), Digest: digest, Configuration: configuration}
	seen := make(map[string]bool)
	for _, kind := range []struct {
		values     []string
		collection bool
	}{{configuration.Server.AppsRoots, true}, {configuration.Server.RegisteredApps, false}} {
		for _, value := range kind.values {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if len(plan.Folders) >= maxPreviousFolders || len(value) > 4096 {
				return nil, errPrevious
			}
			key := value
			if runtime.GOOS == "windows" {
				key = strings.ToLower(key)
			}
			if kind.collection {
				key = "collection:" + key
			} else {
				key = "site:" + key
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			folder := previousFolder{Path: value, Collection: kind.collection}
			if filepath.IsAbs(value) {
				info, err := os.Stat(value) // #nosec G703 -- Selected bounded local settings; metadata-only inspection, never source writes or execution.
				folder.Available = err == nil && info.IsDir()
			}
			plan.Folders = append(plan.Folders, folder)
		}
	}
	return plan, nil
}

func (selection *previousSelection) validate(ctx context.Context, options Options) error {
	if selection == nil {
		return nil
	}
	plan := selection.Plan
	if plan == nil {
		return errPreviousChanged
	}
	_, digest, err := readPrevious(ctx, plan.Path)
	if err != nil {
		return err
	}
	if digest != plan.Digest {
		return errPreviousChanged
	}
	// Reject overlap before statelock/identity/config creates any Beacon output.
	// Source containment is intentionally stricter than ordinary collection scans:
	// an import must not create even hidden managed files inside an earlier tree.
	protected := []string{filepath.Dir(plan.Path)}
	for _, folder := range plan.Folders {
		if filepath.IsAbs(folder.Path) {
			protected = append(protected, folder.Path)
		}
	}
	for kind, output := range []string{filepath.Dir(options.StatePath), filepath.Dir(options.ConfigPath)} {
		destination, err := statepaths.Resolve(output)
		if err != nil {
			return errPreviousBoundary
		}
		for _, source := range protected {
			resolved, err := statepaths.Resolve(source)
			if err != nil {
				return errPreviousBoundary
			}
			// Managed state owns its whole subtree. Config Save owns one file and
			// sibling temporary entries, so sharing a higher parent remains safe.
			if statepaths.Contains(resolved, destination) || kind == 0 && statepaths.Contains(destination, resolved) {
				return errPreviousBoundary
			}
		}
	}
	seen := make(map[int]bool)
	for _, index := range selection.Folders {
		if index < 0 || index >= len(plan.Folders) || seen[index] || !plan.Folders[index].Available {
			return errPrevious
		}
		seen[index] = true
		info, err := os.Stat(plan.Folders[index].Path) // #nosec G703 -- Recheck only an explicitly selected existing folder; never create or write it.
		if err != nil || !info.IsDir() {
			return errPreviousChanged
		}
	}
	return nil
}

func (selection *previousSelection) apply(configuration *config.Config) {
	if selection == nil {
		return
	}
	old := selection.Plan.Configuration
	for _, index := range selection.Folders {
		folder := selection.Plan.Folders[index]
		paths := &configuration.Server.RegisteredApps
		if folder.Collection {
			paths = &configuration.Server.AppsRoots
		}
		found := false
		for _, value := range *paths {
			a, b := filepath.Clean(value), filepath.Clean(folder.Path)
			if a == b || runtime.GOOS == "windows" && strings.EqualFold(a, b) {
				found = true
			}
		}
		if !found {
			*paths = append(*paths, filepath.Clean(folder.Path))
		}
	}
	if selection.Appearance {
		configuration.Dashboard.Theme = old.Dashboard.Theme
	}
	if selection.Sites {
		configuration.Runtimes, configuration.Dashboard.PinToRoot = old.Runtimes, old.Dashboard.PinToRoot
	}
	if selection.Discovery {
		configuration.Discovery.MDNS, configuration.Discovery.Tailscale = old.Discovery.MDNS, old.Discovery.Tailscale
	}
	if selection.Access {
		configuration.Security = old.Security
	}
	if selection.Updates {
		configuration.Updates = old.Updates
	}
	if selection.Network {
		configuration.Server.Bind, configuration.Server.HTTPPort, configuration.Server.HTTPSPort = old.Server.Bind, old.Server.HTTPPort, old.Server.HTTPSPort
		configuration.Server.AppPortRange = append([]int(nil), old.Server.AppPortRange...)
	}
}
