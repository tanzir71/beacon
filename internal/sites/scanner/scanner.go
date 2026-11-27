// Package scanner discovers apps from configured roots without modifying them.
package scanner

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/sites/app"
)

var reservedSlugs = map[string]struct{}{
	"_beacon":     {},
	"api":         {},
	"health":      {},
	".well-known": {},
}

var ignoredNames = map[string]struct{}{
	"node_modules": {},
	"venv":         {},
	".venv":        {},
	"__pycache__":  {},
	"vendor":       {},
	".git":         {},
	"dist":         {},
}

// Options controls one scan.
type Options struct {
	Roots             []string
	Registered        []string
	LazyStartCommands bool
}

// Warning describes an app that could not be mounted exactly as discovered.
type Warning struct {
	Code       string
	Path       string // Source entry, or the existing site directory for manifest warnings.
	Message    string
	Copy       i18n.Copy
	diagnostic error
}

// Result is an ordered, immutable snapshot of discovered apps and warnings.
type Result struct {
	Apps     []app.App
	Warnings []Warning
}

// Scan reads each root in order and discovers immediate child directories and
// loose HTML files. It never writes below a root.
func Scan(options Options) (Result, error) {
	collector := newCollector(options.LazyStartCommands)
	for _, configuredRoot := range options.Roots {
		root, err := filepath.Abs(configuredRoot)
		if err != nil {
			return Result{}, i18n.Errorf("inspection.errorResolveAppsFolder", configuredRoot, err)
		}
		if provider := syncProvider(root); provider != "" {
			collector.warn("sync_root", root, "notice.syncRoot", root, provider)
		}
		entries, err := readRoot(root)
		if errors.Is(err, os.ErrNotExist) {
			collector.warn("root_missing", root, "notice.rootMissing", root)
			continue
		}
		if err != nil {
			collector.unavailable("root_unavailable", root, err)
			continue
		}
		for _, entry := range entries {
			if err := collector.add(root, entry); err != nil {
				collector.unavailable("site_unavailable", filepath.Join(root, entry.Name()), err)
			}
		}
	}

	for _, registeredPath := range options.Registered {
		absolute, err := filepath.Abs(registeredPath)
		if err != nil {
			return Result{}, i18n.Errorf("inspection.errorResolveRegisteredApp", registeredPath, err)
		}
		info, err := os.Stat(absolute)
		if err != nil {
			collector.unavailable("registered_unavailable", absolute, err)
			continue
		}
		if err := collector.add(filepath.Dir(absolute), fs.FileInfoToDirEntry(info)); err != nil {
			collector.unavailable("site_unavailable", absolute, err)
		}
	}
	return collector.result, nil
}

func readRoot(root string) ([]os.DirEntry, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, i18n.Errorf("inspection.errorConfiguredAppsFolderIsNotADirectory")
	}
	return os.ReadDir(root)
}

type collector struct {
	result     Result
	slugUses   map[string]int
	slugOwners map[string]string
	seenPaths  map[string]struct{}
	lazyStart  bool
}

func newCollector(lazyStart bool) *collector {
	return &collector{
		slugUses:   make(map[string]int),
		slugOwners: make(map[string]string),
		seenPaths:  make(map[string]struct{}),
		lazyStart:  lazyStart,
	}
}

func (collector *collector) unavailable(code, path string, err error) {
	collector.result.Warnings = append(collector.result.Warnings, NewDiagnosticWarning(code, path, i18n.Errorf("inspection.errorCannotInspect", path, err)))
}

func (collector *collector) add(root string, entry fs.DirEntry) error {
	fullPath := filepath.Join(root, entry.Name())
	if _, seen := collector.seenPaths[filepath.Clean(fullPath)]; seen {
		return nil
	}
	collector.seenPaths[filepath.Clean(fullPath)] = struct{}{}

	if reservedName(entry.Name()) {
		collector.warn("reserved_slug", fullPath, "notice.reservedSlug", strconv.Quote(entry.Name()))
		return nil
	}
	if unsafeName(entry.Name()) {
		collector.warn("unsafe_name", fullPath, "notice.unsafeName", strconv.Quote(entry.Name()))
		return nil
	}
	if ignored(entry.Name()) {
		return nil
	}
	if !entry.IsDir() && !looseHTML(entry) {
		return nil
	}

	baseSlug := Slug(entry.Name())
	if baseSlug == "" {
		collector.warn("invalid_slug", fullPath, "notice.invalidSlug", strconv.Quote(entry.Name()))
		return nil
	}
	if _, reserved := reservedSlugs[baseSlug]; reserved {
		collector.warn("reserved_slug", fullPath, "notice.reservedSlug", strconv.Quote(baseSlug))
		return nil
	}

	application := app.App{
		Slug:       baseSlug,
		Name:       displayName(entry.Name()),
		Path:       fullPath,
		Kind:       app.KindStatic,
		LooseFile:  !entry.IsDir(),
		FileCount:  1,
		Autostart:  true,
		HealthPath: "/",
		PortEnv:    "PORT",
		Visibility: "lan",
		Status:     "ready",
	}
	var err error
	if entry.IsDir() {
		detection, detectionErr := app.Detect(fullPath)
		if detectionErr != nil {
			return detectionErr
		}
		application.Kind = detection.Kind
		application.Command = detection.Command
		application.Runtime = detection.Runtime
		application.Detection = detection.Reason
		application.DetectionCopy = detection.ReasonCopy.Clone()
		if detection.Name != "" {
			application.Name = detection.Name
		}
		application.Description = detection.Description
		application.Icon = detection.Icon
		application.Tags = append([]string(nil), detection.Tags...)
		application.Environment = detection.Environment
		if detection.HealthPath != "" {
			application.HealthPath = detection.HealthPath
		}
		if detection.PortEnv != "" {
			application.PortEnv = detection.PortEnv
		}
		application.BaseHref = detection.BaseHref
		application.Autostart = detection.Autostart
		if collector.lazyStart && application.Kind == app.KindCommand {
			application.Autostart = false
		}
		application.SPA = detection.SPA
		application.Visibility = detection.Visibility
		application.Pinned = detection.Pinned
		application.Hidden = detection.Hidden
		for _, warning := range detection.Warnings {
			collector.result.Warnings = append(collector.result.Warnings, Warning{
				Code:    warning.Code,
				Path:    fullPath,
				Message: warning.Message, Copy: warning.Copy.Clone(),
			})
		}
		if application.Kind == app.KindStatic {
			if detection.Index != nil {
				candidate := filepath.Join(fullPath, filepath.FromSlash(*detection.Index))
				if info, statErr := os.Stat(candidate); statErr == nil && info.Mode().IsRegular() {
					application.Index = *detection.Index
				} else {
					collector.warn("manifest_index_missing", fullPath, "notice.manifestIndexMissing", strconv.Quote(*detection.Index))
				}
			}
			if application.Index == "" {
				application.Index, err = findIndex(fullPath)
			}
		}
		if err != nil {
			return err
		}
		application.DirectoryListing = application.Kind == app.KindStatic && application.Index == ""
		if detection.DirectoryListing != nil {
			application.DirectoryListing = application.Kind == app.KindStatic && *detection.DirectoryListing
		}
		application.FileCount, err = countFiles(fullPath)
		if err != nil {
			return i18n.Errorf("inspection.errorWalkApp", fullPath, err)
		}
		application.Databases, err = findDatabases(fullPath)
		if err != nil {
			return i18n.Errorf("inspection.errorFindDatabasesInApp", fullPath, err)
		}
	}
	// Failed inspection never claims an address or displaces a healthy site.
	slugKey := strings.ToLower(baseSlug)
	collector.slugUses[slugKey]++
	if use := collector.slugUses[slugKey]; use > 1 {
		application.Slug = fmt.Sprintf("%s-%d", baseSlug, use)
		collector.warn("slug_collision", fullPath, "notice.slugCollision", collector.slugOwners[slugKey], fullPath, strconv.Quote(baseSlug), strconv.Quote(application.Slug))
	} else {
		collector.slugOwners[slugKey] = fullPath
	}
	collector.result.Apps = append(collector.result.Apps, application)
	return nil
}

func findDatabases(root string) ([]string, error) {
	var databases []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		switch strings.ToLower(filepath.Ext(entry.Name())) {
		case ".db", ".sqlite", ".sqlite3":
		default:
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		databases = append(databases, filepath.ToSlash(relative))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(databases)
	return databases, nil
}

// Slug returns a stable lowercase ASCII URL segment derived from a file name.
func Slug(name string) string {
	if unsafeName(name) {
		return ""
	}
	extension := filepath.Ext(name)
	if strings.EqualFold(extension, ".html") || strings.EqualFold(extension, ".htm") {
		name = strings.TrimSuffix(name, extension)
	}

	var builder strings.Builder
	separatorPending := false
	for _, character := range strings.ToLower(name) {
		switch {
		case character >= 'a' && character <= 'z', character >= '0' && character <= '9':
			if separatorPending && builder.Len() > 0 {
				builder.WriteByte('-')
			}
			builder.WriteRune(character)
			separatorPending = false
		case character == ' ', character == '_', character == '-', unicode.IsSpace(character):
			separatorPending = true
		default:
			// Non-ASCII and punctuation are deliberately omitted.
		}
	}
	return strings.Trim(builder.String(), "-")
}

func unsafeName(name string) bool {
	return strings.HasPrefix(name, "..")
}

func reservedName(name string) bool {
	extension := filepath.Ext(name)
	if strings.EqualFold(extension, ".html") || strings.EqualFold(extension, ".htm") {
		name = strings.TrimSuffix(name, extension)
	}
	_, reserved := reservedSlugs[strings.ToLower(name)]
	return reserved
}

func ignored(name string) bool {
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
		return true
	}
	_, ignoredName := ignoredNames[strings.ToLower(name)]
	return ignoredName
}

// ExcludedSourceName reports names the scanner will never mount as a source.
// Configuration guards use the same rules without scanning or creating a tree.
func ExcludedSourceName(name string) bool {
	return reservedName(name) || unsafeName(name) || ignored(name)
}

func syncProvider(path string) string {
	for _, segment := range strings.Split(filepath.ToSlash(filepath.Clean(path)), "/") {
		folded := strings.ToLower(segment)
		switch {
		case folded == "onedrive" || strings.HasPrefix(folded, "onedrive - "):
			return "OneDrive"
		case folded == "dropbox":
			return "Dropbox"
		case folded == "google drive":
			return "Google Drive"
		case folded == "icloud drive":
			return "iCloud Drive"
		}
	}
	return ""
}

func looseHTML(entry fs.DirEntry) bool {
	if entry.IsDir() {
		return false
	}
	extension := filepath.Ext(entry.Name())
	return strings.EqualFold(extension, ".html") || strings.EqualFold(extension, ".htm")
}

func findIndex(root string) (string, error) {
	for _, candidate := range []string{"index.html", "index.htm"} {
		_, err := os.Stat(filepath.Join(root, candidate))
		switch {
		case err == nil:
			return candidate, nil
		case errors.Is(err, os.ErrNotExist):
			continue
		default:
			return "", i18n.Errorf("inspection.errorInspectIndexIn", root, err)
		}
	}
	return "", nil
}

func displayName(name string) string {
	extension := filepath.Ext(name)
	if strings.EqualFold(extension, ".html") || strings.EqualFold(extension, ".htm") {
		name = strings.TrimSuffix(name, extension)
	}
	name = strings.ReplaceAll(name, "_", " ")
	name = strings.ReplaceAll(name, "-", " ")
	return strings.Join(strings.Fields(name), " ")
}

func countFiles(root string) (int64, error) {
	walkPath, err := pathForWalk(root)
	if err != nil {
		return 0, err
	}
	var count int64
	err = filepath.WalkDir(walkPath, func(_ string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() {
			count++
		}
		return nil
	})
	return count, err
}

// Notice retains the warning copy through UI publication and support reports.
func (warning Warning) Notice() i18n.Notice {
	if warning.diagnostic != nil {
		return i18n.ErrorNotice(warning.diagnostic)
	}
	return i18n.Notice{Message: warning.Message, Copy: warning.Copy.Clone()}
}

// NewDiagnosticWarning retains an inspection cause with its code/path/fallback.
func NewDiagnosticWarning(code, path string, diagnostic error) Warning {
	return Warning{Code: code, Path: path, Message: i18n.ErrorText("en", diagnostic), diagnostic: diagnostic}
}

func (warning Warning) Error() string { return warning.Message }

// Unwrap retains the inspection cause without treating a warning as a failure.
func (warning Warning) Unwrap() error { return warning.diagnostic }

// Localize resolves owned nested errors while legacy descriptors retain fallback.
func (warning Warning) Localize(locale string) string { return warning.Notice().Localize(locale) }

func (collector *collector) warn(code, path, key string, arguments ...string) {
	notice := i18n.NewNotice(key, arguments...)
	collector.result.Warnings = append(collector.result.Warnings, Warning{Code: code, Path: path, Message: notice.Message, Copy: notice.Copy})
}
